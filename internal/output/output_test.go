package output_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/internal/output"
)

func open(t *testing.T, out string) (*output.Dirs, *output.Dir) {
	t.Helper()
	dirs := &output.Dirs{}
	t.Cleanup(dirs.Close)
	d, err := dirs.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	return dirs, d
}

func handwrite(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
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

func assertLeaves(t *testing.T, err error, path string) {
	t.Helper()
	switch {
	case err == nil:
		t.Fatalf("%s was followed out of the output directory", path)
	case !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "outside the output directory"):
		t.Errorf("error = %q, want it to name %s and say it leaves the output directory", err, path)
	}
}

// escapingLink makes out/link a symlink to a directory beside out, and
// returns out and that directory.
func escapingLink(t *testing.T) (out, outside string) {
	t.Helper()
	dir := t.TempDir()
	out, outside = filepath.Join(dir, "out"), filepath.Join(dir, "outside")
	for _, d := range []string{out, outside} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join("..", "outside"), filepath.Join(out, "link")); err != nil {
		t.Skipf("cannot make a symlink: %v", err)
	}
	return out, outside
}

// A record written by an earlier release ends its request line in a count.
func TestARecordWithACountReads(t *testing.T) {
	out := t.TempDir()
	marker := "out.txt\n#@ yolo request abc 1\n#@ yolo file 0000 out.txt\n"
	if err := os.WriteFile(filepath.Join(out, output.MarkerName), []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}
	_, d := open(t, out)
	if r, ok := d.Reused("yolo"); !ok || r.Request != "abc" || r.Files["out.txt"] != "0000" {
		t.Errorf("reused %+v, %v", r, ok)
	}
}

func TestStale(t *testing.T) {
	out := t.TempDir()
	want := map[string]string{"a.txt": output.Digest([]byte("mine"))}
	stale := func() []output.Stale {
		_, d := open(t, out)
		s, err := d.Stale(want)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	if s := stale(); len(s) != 1 || s[0].Reason != "missing" || s[0].Path != filepath.Join(out, "a.txt") {
		t.Errorf("before writing: %+v", s)
	}
	handwrite(t, filepath.Join(out, "a.txt"))
	if s := stale(); len(s) != 0 {
		t.Errorf("after writing: %+v", s)
	}
	if err := os.WriteFile(filepath.Join(out, "a.txt"), []byte("edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := stale(); len(s) != 1 || s[0].Reason != "differs" {
		t.Errorf("after editing: %+v", s)
	}
}

func TestStaleRefusesASymlinkLeavingTheTree(t *testing.T) {
	out, outside := escapingLink(t)
	handwrite(t, filepath.Join(outside, "x.txt"))
	_, d := open(t, out)
	_, err := d.Stale(map[string]string{"link/x.txt": output.Digest([]byte("mine"))})
	assertLeaves(t, err, "link/x.txt")
}

func TestReadRefusesASymlinkLeavingTheTree(t *testing.T) {
	out, outside := escapingLink(t)
	handwrite(t, filepath.Join(outside, "x.txt"))
	_, d := open(t, out)
	_, err := d.Read("link/x.txt")
	assertLeaves(t, err, "link/x.txt")
}
