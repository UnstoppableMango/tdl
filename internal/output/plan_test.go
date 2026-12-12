package output_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/internal/output"
	"github.com/unstoppablemango/tdl/plugin"
)

// commit plans and commits files in a fresh invocation, as a run does.
func commit(t *testing.T, out string, clean bool, reuse *output.Reuse, files ...*plugin.File) (written, removed []string) {
	t.Helper()
	d := open(t, out)
	plan, err := d.Plan(files, clean)
	if err != nil {
		t.Fatal(err)
	}
	written, removed, err = d.Commit(plan, reuse)
	if err != nil {
		t.Fatal(err)
	}
	return written, removed
}

func write(t *testing.T, out string, files ...*plugin.File) []string {
	t.Helper()
	written, _ := commit(t, out, false, nil, files...)
	return written
}

func TestWrite(t *testing.T) {
	out := t.TempDir()
	// A path that only looks like it climbs is fine.
	written := write(t, out, &plugin.File{Path: "a.txt", Content: []byte("a")}, &plugin.File{Path: "nested/b.txt", Content: []byte("b")},
		&plugin.File{Path: "sub/../c.txt", Content: []byte("c")}, &plugin.File{Path: "..d.txt", Content: []byte("d")})
	if len(written) != 4 {
		t.Fatalf("wrote %v, want 4 files", written)
	}
	for path, want := range map[string]string{"a.txt": "a", "nested/b.txt": "b", "c.txt": "c", "..d.txt": "d"} {
		if got := read(t, filepath.Join(out, path)); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}

// Each refused path writes nothing, not even the good file before it.
func TestPlanRefusesEscapingPaths(t *testing.T) {
	paths := []string{"/etc/passwd", "../escaped.txt", "sub/../../escaped.txt", "", `\escaped.txt`}
	if runtime.GOOS == "windows" {
		paths = append(paths, `C:\escaped.txt`, "C:escaped.txt")
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			out := t.TempDir()
			d := open(t, out)
			if _, err := d.Plan([]*plugin.File{{Path: "good.txt"}, {Path: path}}, false); err == nil {
				t.Fatal("the path was accepted")
			}
			assertEmpty(t, out)
		})
	}
}

// A file already there that tdl did not write is not overwritten, and
// nothing in that response is written.
func TestPlanRefusesAFileItDidNotWrite(t *testing.T) {
	out := t.TempDir()
	handwrite(t, filepath.Join(out, "health.go"))
	d := open(t, out)
	if _, err := d.Plan([]*plugin.File{{Path: "node.go"}, {Path: "health.go"}}, true); err == nil {
		t.Fatal("planned to overwrite a file tdl did not write")
	}
	if got := read(t, filepath.Join(out, "health.go")); got != "mine" {
		t.Errorf("health.go = %q", got)
	}
}

// Cleaning removes only the files the marker lists, and the directories
// that leaves empty, once per invocation.
func TestCleanRemovesOnlyWhatItWrote(t *testing.T) {
	out := t.TempDir()
	handwrite(t, filepath.Join(out, "mine.go"))
	write(t, out, &plugin.File{Path: "a.txt"}, &plugin.File{Path: "nested/b.txt"})

	d := open(t, out)
	plan, err := d.Plan(nil, true)
	if err != nil || len(plan.Removes()) != 2 {
		t.Fatalf("plan removes %v, %v", plan.Removes(), err)
	}
	_, removed, err := d.Commit(plan, nil)
	if err != nil || len(removed) != 2 {
		t.Fatalf("removed %v, %v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(out, "mine.go")); err != nil {
		t.Error("a file tdl did not write was removed")
	}
	if _, err := os.Stat(filepath.Join(out, "nested")); err == nil {
		t.Error("a directory cleaning emptied was left behind")
	}

	if plan, _ = d.Plan([]*plugin.File{{Path: "c.txt"}}, true); plan.Removes() != nil {
		t.Errorf("a second clean in one invocation removes %v", plan.Removes())
	}
}

func TestCleanOnAMissingDirectory(t *testing.T) {
	if _, removed := commit(t, filepath.Join(t.TempDir(), "absent"), true, nil); len(removed) != 0 {
		t.Errorf("removed %v", removed)
	}
}

// A marker written before markers listed files claimed the whole
// directory, so every file in it is still tdl's, and the next commit lists
// them.
func TestALegacyMarkerOwnsEverything(t *testing.T) {
	out := t.TempDir()
	handwrite(t, filepath.Join(out, "a.go"))
	legacy := "This directory is written by `tdl gen`.\n`tdl gen --clean` will delete its contents.\n"
	if err := os.WriteFile(filepath.Join(out, output.MarkerName), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	write(t, out, &plugin.File{Path: "a.go", Content: []byte("generated")})
	if marker := read(t, filepath.Join(out, output.MarkerName)); !strings.Contains(marker, "\na.go\n") {
		t.Errorf("marker = %q, want it to list a.go", marker)
	}
}

func TestReuse(t *testing.T) {
	out := t.TempDir()
	diag := &plugin.Diagnostic{Severity: plugin.Severity_SEVERITY_WARNING, Message: "dropped", Code: "lossy.constraint"}
	commit(t, out, false, &output.Reuse{Target: "yolo", Request: "abc", Diagnostics: []*plugin.Diagnostic{diag}},
		&plugin.File{Path: "lib/order.ex", Content: []byte("x")})
	write(t, out, &plugin.File{Path: "other.txt"})

	d := open(t, out)
	r, ok := d.Reused("yolo")
	if !ok || r.Request != "abc" || r.Files["lib/order.ex"] != output.Digest([]byte("x")) || len(r.Files) != 1 {
		t.Fatalf("reused %+v, %v", r, ok)
	}
	if len(r.Diagnostics) != 1 || r.Diagnostics[0].GetMessage() != "dropped" {
		t.Errorf("diagnostics %v", r.Diagnostics)
	}
	if _, ok := d.Reused("other"); ok {
		t.Error("a target never recorded is reused")
	}

	plan, _ := d.Plan(nil, true)
	if _, _, err := d.Commit(plan, nil); err != nil {
		t.Fatal(err)
	}
	if d := open(t, out); func() bool { _, ok := d.Reused("yolo"); return ok }() {
		t.Error("clean left the record behind")
	}
}

// One commit writes the marker once, by replacing it: a link to the old
// marker still reads the old content.
func TestCommitWritesTheMarkerOnceByRename(t *testing.T) {
	out := t.TempDir()
	write(t, out, &plugin.File{Path: "old.txt"})
	marker, old := filepath.Join(out, output.MarkerName), filepath.Join(t.TempDir(), "old")
	before := read(t, marker)
	if err := os.Link(marker, old); err != nil {
		t.Skipf("cannot link: %v", err)
	}

	d := open(t, out)
	plan, err := d.Plan([]*plugin.File{{Path: "new.txt"}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.Commit(plan, &output.Reuse{Target: "yolo", Request: "abc"}); err != nil {
		t.Fatal(err)
	}
	if n := d.MarkerWrites(); n != 1 {
		t.Errorf("the marker was written %d times", n)
	}
	if got := read(t, old); got != before {
		t.Errorf("the marker was written in place: %q", got)
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 2 {
		t.Errorf("%s holds %v, want new.txt and the marker", out, entries)
	}
}

// A write failing part way lists what landed and records no reuse, so the
// next run overwrites those files.
func TestAFailedWriteListsWhatLanded(t *testing.T) {
	out := t.TempDir()
	d := open(t, out)
	plan, err := d.Plan([]*plugin.File{{Path: "a.txt"}, {Path: "a.txt/b.txt"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	written, _, err := d.Commit(plan, &output.Reuse{Target: "yolo", Request: "abc"})
	if err == nil || len(written) != 1 {
		t.Fatalf("wrote %v, %v; want a.txt and an error", written, err)
	}
	d = open(t, out)
	if _, ok := d.Reused("yolo"); ok {
		t.Error("a failed write recorded reused output")
	}
	write(t, out, &plugin.File{Path: "a.txt", Content: []byte("again")})
}

func TestPlanRefusesASymlinkLeavingTheTree(t *testing.T) {
	out, outside := escapingLink(t)
	d := open(t, out)
	_, err := d.Plan([]*plugin.File{{Path: "a.txt"}, {Path: "link/escaped.txt"}}, false)
	assertLeaves(t, err, "link/escaped.txt")
	assertEmpty(t, outside)
}

// The entry stays listed, so the next clean reports it again, and the
// rest are still removed.
func TestCleanRefusesASymlinkLeavingTheTree(t *testing.T) {
	out, outside := escapingLink(t)
	victim := filepath.Join(outside, "victim.txt")
	handwrite(t, victim)
	handwrite(t, filepath.Join(out, "mine.txt"))
	marker(t, out, "mine.txt\nlink/victim.txt\n")

	for range 2 {
		d := open(t, out)
		plan, err := d.Plan(nil, true)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = d.Commit(plan, nil)
		assertLeaves(t, err, "link/victim.txt")
	}
	if _, err := os.Stat(victim); err != nil {
		t.Errorf("the file outside was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "mine.txt")); !os.IsNotExist(err) {
		t.Errorf("mine.txt survived: %v", err)
	}
}

// An output directory that is itself a symlink is opened at its target,
// and a symlink inside it that points within it is followed.
func TestSymlinksWithinTheTree(t *testing.T) {
	dir := t.TempDir()
	real, out := filepath.Join(dir, "real"), filepath.Join(dir, "out")
	if err := os.MkdirAll(filepath.Join(real, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", out); err != nil {
		t.Skipf("cannot make a symlink: %v", err)
	}
	if err := os.Symlink("inner", filepath.Join(real, "link")); err != nil {
		t.Fatal(err)
	}

	files := []*plugin.File{{Path: "nested/a.txt", Content: []byte("a")}, {Path: "link/b.txt", Content: []byte("b")}}
	write(t, out, files...)
	for _, path := range []string{"nested/a.txt", "inner/b.txt"} {
		if _, err := os.Stat(filepath.Join(real, path)); err != nil {
			t.Fatalf("not written through the link: %v", err)
		}
	}
	_, d := open(t, out)
	want := map[string]string{"nested/a.txt": output.Digest([]byte("a")), "link/b.txt": output.Digest([]byte("b"))}
	if stale, err := d.Stale(want); err != nil || len(stale) != 0 {
		t.Errorf("stale: %v, %v", stale, err)
	}
	if _, removed := commit(t, out, true, nil); len(removed) != 2 {
		t.Errorf("removed %v", removed)
	}
	if _, err := os.Stat(filepath.Join(real, "nested")); !os.IsNotExist(err) {
		t.Errorf("the emptied directory survived: %v", err)
	}
}

func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("%s holds %v, want nothing", dir, entries)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// marker writes a marker by hand.
func marker(t *testing.T, out, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(out, output.MarkerName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
