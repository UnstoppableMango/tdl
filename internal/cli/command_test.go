package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/unstoppablemango/tdl/internal/gen/echo"
	"github.com/unstoppablemango/tdl/internal/output"
	"github.com/unstoppablemango/tdl/plugin"
)

// twoFiles writes a canonical model and a broken one.
func twoFiles(t *testing.T) (good, bad string) {
	t.Helper()
	dir := t.TempDir()
	good, bad = filepath.Join(dir, "good.tdl"), filepath.Join(dir, "bad.tdl")
	if err := os.WriteFile(good, []byte("primitive string\n"), 0o644); err != nil {
		t.Fatalf("writing the fixture: %v", err)
	}
	if err := os.WriteFile(bad, []byte("type E: Entity { id string }\n"), 0o644); err != nil {
		t.Fatalf("writing the fixture: %v", err)
	}
	return good, bad
}

// run executes cmd with its streams captured and usage silenced, as the
// root command runs it.
func run(t *testing.T, cmd *cobra.Command, args ...string) (out, errOut string, err error) {
	t.Helper()
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	o, e := captureCmd(cmd)
	cmd.SetArgs(args)
	err = cmd.Execute()
	return o.String(), e.String(), err
}

// A banner is printed only when there is more than one file.
func TestCommandsTakeSeveralFiles(t *testing.T) {
	good, _ := twoFiles(t)

	cases := []struct {
		name string
		cmd  func() *cobra.Command
		want string // a fragment the single-file output must contain
	}{
		{"ast", newAstCmd, "File "},
		{"fmt", newFmtCmd, "primitive string"},
		{"ir", newIrCmd, "primitive string"},
		{"tokens", newTokensCmd, "IDENT"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			one, _, err := run(t, tc.cmd(), good)
			if err != nil {
				t.Fatalf("one file: %v", err)
			}
			if !strings.Contains(one, tc.want) {
				t.Errorf("output does not contain %q:\n%s", tc.want, one)
			}
			if strings.Contains(one, "==>") {
				t.Errorf("a single file should print no banner:\n%s", one)
			}

			two, _, err := run(t, tc.cmd(), good, good)
			if err != nil {
				t.Fatalf("two files: %v", err)
			}
			if got := strings.Count(two, "==> "+filepath.ToSlash(good)+" <=="); got != 2 {
				t.Errorf("banner appeared %d times, want 2:\n%s", got, two)
			}

			// A file that fails before printing leaves no gap.
			after, _, _ := run(t, tc.cmd(), filepath.Join(t.TempDir(), "missing.tdl"), good)
			if !strings.HasPrefix(after, "==> ") {
				t.Errorf("output after a failed file should start with a banner:\n%q", after)
			}
		})
	}
}

func TestCheckIsSilentOnSuccess(t *testing.T) {
	good, _ := twoFiles(t)

	out, errOut, err := run(t, newCheckCmd(), good, good)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "" || errOut != "" {
		t.Errorf("expected no output, got stdout %q stderr %q", out, errOut)
	}
}

// check lowers what parses, so a file whose names do not resolve fails
// even though its syntax is fine.
func TestCheckReportsLoweringDiagnostics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dup.tdl")
	if err := os.WriteFile(path, []byte("package t\n\nprimitive foo\nunit foo\n"), 0o644); err != nil {
		t.Fatalf("writing the fixture: %v", err)
	}

	_, errOut, err := run(t, newCheckCmd(), path)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(errOut, "foo is declared twice") {
		t.Errorf("stderr does not name the duplicate:\n%s", errOut)
	}
}

// A broken file does not stop the rest, and the error only counts failures.
func TestCommandsReportEveryBadFile(t *testing.T) {
	good, bad := twoFiles(t)

	_, errOut, err := run(t, newCheckCmd(), bad, good, bad)
	if err == nil {
		t.Fatal("expected an error")
	}
	if got, want := err.Error(), "2 files failed"; got != want {
		t.Errorf("error = %q, want %q", got, want)
	}
	if got := strings.Count(errOut, filepath.ToSlash(bad)+":"); got != 2 {
		t.Errorf("the bad file was reported %d times, want 2:\n%s", got, errOut)
	}
}

func TestCommandsRejectNoArguments(t *testing.T) {
	for name, newCmd := range map[string]func() *cobra.Command{
		"ast":    newAstCmd,
		"check":  newCheckCmd,
		"fmt":    newFmtCmd,
		"gen":    newGenCmd,
		"ir":     newIrCmd,
		"tokens": newTokensCmd,
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := run(t, newCmd()); err == nil {
				t.Error("expected an error when given no file")
			}
		})
	}
}

func TestGenWatchTakesOneFile(t *testing.T) {
	good, _ := twoFiles(t)

	_, _, err := run(t, newGenCmd(), "--watch", good, good)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "single file") {
		t.Errorf("error = %q, want it to mention a single file", err)
	}
}

func TestFmtWriteRewritesEveryFile(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for _, name := range []string{"a.tdl", "b.tdl"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("primitive    string"), 0o644); err != nil {
			t.Fatalf("writing the fixture: %v", err)
		}
		paths = append(paths, path)
	}

	out, _, err := run(t, newFmtCmd(), append([]string{"-w"}, paths...)...)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "" {
		t.Errorf("-w should print nothing, got %q", out)
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading back: %v", err)
		}
		if got, want := string(data), "primitive string\n"; got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}

func TestGenWritesAndVerifies(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "m.tdl")
	src := "package p\n\nprimitive string\n\ntype E: Entity {\n  id: string\n}\n\ntarget debug for p {\n  out(\"./out\")\n}\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("writing the fixture: %v", err)
	}

	// The block's out directive is relative to the working directory.
	out := filepath.Join(dir, "out")
	if _, _, err := run(t, newGenCmd(), "-o", out, path); err != nil {
		t.Fatalf("gen: %v", err)
	}
	written := filepath.Join(out, "model.txt")
	if _, err := os.Stat(written); err != nil {
		t.Fatalf("gen wrote nothing: %v", err)
	}

	if _, _, err := run(t, newGenCmd(), "-o", out, "--verify", path); err != nil {
		t.Errorf("--verify over fresh output: %v", err)
	}

	if err := os.WriteFile(written, []byte("stale\n"), 0o644); err != nil {
		t.Fatalf("staling the output: %v", err)
	}
	if _, _, err := run(t, newGenCmd(), "-o", out, "--verify", path); err == nil {
		t.Error("--verify accepted stale output")
	}
}

// --clean empties a shared output directory once per run, not once per file.
func TestGenCleansASharedOutputDirectoryOnce(t *testing.T) {
	dir := t.TempDir()
	src := "package p\n\nprimitive string\n\ntarget debug for p {\n  out(\"./out\")\n}\n"
	var paths []string
	for _, name := range []string{"a.tdl", "b.tdl"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatalf("writing the fixture: %v", err)
		}
		paths = append(paths, path)
	}

	out := filepath.Join(dir, "out")
	if _, _, err := run(t, newGenCmd(), "-o", out, paths[0]); err != nil {
		t.Fatalf("gen: %v", err)
	}
	orphan := filepath.Join(out, "orphan.txt")
	if err := os.WriteFile(orphan, []byte("old\n"), 0o644); err != nil {
		t.Fatalf("writing the orphan: %v", err)
	}
	marker, err := os.OpenFile(filepath.Join(out, output.MarkerName), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := marker.WriteString("orphan.txt\n"); err != nil {
		t.Fatalf("listing the orphan: %v", err)
	}
	marker.Close()

	stdout, _, err := run(t, newGenCmd(), append([]string{"-o", out, "--clean"}, paths...)...)
	if err != nil {
		t.Fatalf("gen --clean: %v", err)
	}
	if !strings.Contains(stdout, "removed "+orphan) {
		t.Errorf("--clean did not remove the orphan:\n%s", stdout)
	}
	// The orphan and the earlier model.txt; a second clean would make three.
	if got := strings.Count(stdout, "removed "); got != 2 {
		t.Errorf("%d removals, want 2 (one clean pass):\n%s", got, stdout)
	}
	if _, err := os.Stat(orphan); err == nil {
		t.Error("the orphan is still on disk")
	}
	if _, err := os.Stat(filepath.Join(out, "model.txt")); err != nil {
		t.Errorf("model.txt missing after the run: %v", err)
	}
}

// Two files writing into one directory each own part of it, so verifying
// both checks the directory against everything the two generate.
func TestGenVerifiesASharedOutputDirectoryAsAWhole(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for _, name := range []string{"a", "b"} {
		path := filepath.Join(dir, name+".tdl")
		src := "package p\n\ntype " + strings.ToUpper(name) + " {\n  x: string\n}\n\ntarget go for p {\n  out(\"./out\")\n}\n"
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatalf("writing the fixture: %v", err)
		}
		paths = append(paths, path)
	}

	if _, _, err := run(t, newGenCmd(), paths...); err != nil {
		t.Fatalf("gen: %v", err)
	}
	if _, errOut, err := run(t, newGenCmd(), append([]string{"--verify"}, paths...)...); err != nil {
		t.Fatalf("gen --verify: %v\n%s", err, errOut)
	}
}

func TestGenRejectsAFileWithNoTarget(t *testing.T) {
	good, _ := twoFiles(t)

	if _, _, err := run(t, newGenCmd(), good); err == nil {
		t.Error("expected an error for a file declaring no target block")
	}
}

func TestGenVerifyAndCleanAreExclusive(t *testing.T) {
	good, _ := twoFiles(t)

	if _, _, err := run(t, newGenCmd(), "--verify", "--clean", good); err == nil {
		t.Error("expected an error when --verify is combined with --clean")
	}
}

func TestGenWatchAndVerifyAreExclusive(t *testing.T) {
	good, _ := twoFiles(t)

	if _, _, err := run(t, newGenCmd(), "--watch", "--verify", good); err == nil {
		t.Error("expected an error when --watch is combined with --verify")
	}
}

// directiveBackend declares one directive read only on the target block
// and one taking two values, so the host's checks are tested apart from
// any real backend's directives. It is never asked to generate.
type directiveBackend struct{ echo.Backend }

func (directiveBackend) Describe() plugin.Description {
	return plugin.Description{
		Name: "checked",
		Directives: []*plugin.DirectiveSpec{
			{Name: "module", MinArgs: 1, MaxArgs: 1, Placements: []plugin.Placement{plugin.Placement_PLACEMENT_BLOCK}},
			{Name: "draft", MinArgs: 1, MaxArgs: 1, Values: []string{"new", "old"}},
		},
	}
}

func directiveResolver(string) (plugin.Backend, error) { return directiveBackend{}, nil }

// A directive written where its backend does not read it, or given a value
// it does not take, is reported at its position before anything is written.
func TestGenReportsMisplacedDirectives(t *testing.T) {
	cases := []struct {
		name, block, want string
	}{
		{
			"placement",
			"target checked for p {\n  E => module(\"P.Orders\")\n}\n",
			`m.tdl:10:8: error: module is written on a declaration, and checked reads it only on the target block`,
		},
		{
			"value",
			"target checked for p {\n  draft(\"2019\")\n}\n",
			`m.tdl:10:9: error: draft does not take "2019"; use "new" or "old"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "m.tdl")
			src := "package p\n\nprimitive string\n\ntype E {\n  id: string\n}\n\n" + tc.block
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatalf("writing the fixture: %v", err)
			}
			out := filepath.Join(dir, "out")
			_, errOut, err := run(t, genCmd(directiveResolver), "-o", out, path)
			if err == nil {
				t.Fatal("gen accepted the directive")
			}
			if !strings.Contains(errOut, tc.want) {
				t.Errorf("stderr = %q, want it to contain %q", errOut, tc.want)
			}
			if _, err := os.Stat(out); err == nil {
				t.Error("gen wrote output")
			}
		})
	}
}

// tdl refuses a pin on a reserved number, and a length that can never
// hold, once each with its position, before any backend runs.
func TestGenReportsModelProblems(t *testing.T) {
	cases := []struct {
		name, decl, block, want string
	}{
		{
			"reserved number",
			"type E {\n  id: string\n  at: string\n}\n",
			"target protobuf for p {\n  E {\n    reserved(2)\n    at => number(2)\n  }\n}\n",
			`m.tdl:13:11: error: E.at is numbered 2, which E reserves`,
		},
		{
			"length",
			"type E {\n  id: string where { length(8..2) }\n  at: string\n}\n",
			"target go for p {}\n",
			`m.tdl:6:22: error: length 8..2 can never hold`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "m.tdl")
			src := "package p\n\nprimitive string\n\n" + tc.decl + "\n" + tc.block
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatalf("writing the fixture: %v", err)
			}
			out := filepath.Join(dir, "out")
			_, errOut, err := run(t, newGenCmd(), "-o", out, path)
			if err == nil {
				t.Fatal("gen accepted the model")
			}
			if !strings.Contains(errOut, tc.want) {
				t.Errorf("stderr = %q, want it to contain %q", errOut, tc.want)
			}
			if n := strings.Count(errOut, "error:"); n != 1 {
				t.Errorf("stderr has %d errors, want one:\n%s", n, errOut)
			}
			if _, err := os.Stat(out); err == nil {
				t.Error("gen wrote output")
			}
		})
	}
}

// writeTwoBlocks writes a model with two checked blocks, the first into a
// and the second into b, and returns its path.
func writeTwoBlocks(t *testing.T, first, second string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "m.tdl")
	src := "package p\n\nprimitive string\n\ntype E {\n  id: string\n}\n\n" +
		"target checked for p {\n  out(\"a\")\n" + first + "}\n\n" +
		"target checked for p {\n  out(\"b\")\n" + second + "}\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("writing the fixture: %v", err)
	}
	return path
}

// A fatal problem in a target's second block stops the target before its
// first block writes.
func TestGenWritesNoBlockOfAFailingTarget(t *testing.T) {
	// post names a command no tdl.toml declares.
	path := writeTwoBlocks(t, "", "  post(\"nope\")\n")
	if _, _, err := run(t, genCmd(directiveResolver), path); err == nil {
		t.Fatal("gen accepted a post naming no command")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "a")); err == nil {
		t.Error("gen wrote the first block's output")
	}
}

// A directive problem is reported once, however many blocks its target has.
func TestGenReportsADirectiveOnceAcrossBlocks(t *testing.T) {
	path := writeTwoBlocks(t, "  bogus\n", "")
	_, errOut, err := run(t, genCmd(directiveResolver), path)
	if err != nil {
		t.Fatalf("gen: %v\n%s", err, errOut)
	}
	if n := strings.Count(errOut, "does not declare the directive bogus"); n != 1 {
		t.Errorf("bogus is reported %d times, want once:\n%s", n, errOut)
	}
}

// A block with no out directive is refused when -o is not given.
func TestGenRefusesABlockWithNoOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.tdl")
	if err := os.WriteFile(path, []byte("package p\n\ntarget debug for p {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, errOut, err := run(t, newGenCmd(), path)
	if err == nil || !strings.Contains(errOut, "no out directive") {
		t.Errorf("err = %v, stderr = %q, want a missing out", err, errOut)
	}
}
