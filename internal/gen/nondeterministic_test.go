package gen_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/internal/gen"
	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/internal/output"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
)

// fickle answers every request with different content, as a backend that
// hands the mapping to a language model does.
type fickle struct {
	calls int
	warn  string // a warning to report with every response, if set
	empty bool   // answer with no files
}

func (f *fickle) Describe() plugin.Description {
	return plugin.Description{Name: "fickle", Nondeterministic: true}
}

func (f *fickle) Generate(_ context.Context, req *plugin.Request) (*plugin.Response, error) {
	f.calls++
	if f.empty {
		return &plugin.Response{}, nil
	}
	resp := &plugin.Response{Files: []*plugin.File{{
		Path:    "out.txt",
		Content: fmt.Appendf(nil, "call %d over %d declarations\n", f.calls, len(req.GetModel().GetDecls())),
	}}}
	if f.warn != "" {
		resp.Diagnostics = []*plugin.Diagnostic{{
			Severity: plugin.Severity_SEVERITY_WARNING,
			Message:  f.warn,
			Code:     "lossy.constraint",
		}}
	}
	return resp, nil
}

func lowerSource(t *testing.T, name, src string) *ir.Model {
	t.Helper()
	file, err := parser.Parse(name, strings.NewReader(src))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	model, diags := sema.Lower(file)
	if len(diags) > 0 {
		t.Fatalf("lowering: %v", diags)
	}
	return model
}

const reuseSource = `package shop

type Money {
  cents: int64
}
`

// fickleJob is src's blockless request for b, writing into out.
func fickleJob(t *testing.T, b *fickle, out, src string) gen.Job {
	t.Helper()
	jobs, diags := gen.Requests(lowerSource(t, "shop.tdl", src), b.Describe(), "fickle", out, nil, dirs(t))
	if len(jobs) != 1 {
		t.Fatalf("requests: %v", diags)
	}
	return jobs[0]
}

func runFickle(t *testing.T, b *fickle, out, src string, mode gen.Mode) gen.Result {
	t.Helper()
	result, err := gen.Run(context.Background(), b, gen.Target{Job: fickleJob(t, b, out, src)}, mode, dirs(t))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return result
}

// dirs is a fresh invocation's output directories.
func dirs(t *testing.T) *output.Dirs {
	t.Helper()
	d := &output.Dirs{}
	t.Cleanup(d.Close)
	return d
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The same request reuses the files a nondeterministic backend wrote, and
// does not ask it again; --verify passes without asking it at all.
func TestUnchangedRequestReusesOutput(t *testing.T) {
	out, b := t.TempDir(), &fickle{}
	first := runFickle(t, b, out, reuseSource, gen.ModeWrite)
	if len(first.Written) != 1 || b.calls != 1 {
		t.Fatalf("first run wrote %v after %d calls", first.Written, b.calls)
	}
	want := read(t, filepath.Join(out, "out.txt"))

	again := runFickle(t, b, out, reuseSource, gen.ModeWrite)
	if b.calls != 1 || len(again.Written) != 0 || len(again.Reused) != 1 {
		t.Errorf("second run: %d calls, wrote %v, reused %v", b.calls, again.Written, again.Reused)
	}
	if got := read(t, filepath.Join(out, "out.txt")); got != want {
		t.Errorf("reused file changed: %q, want %q", got, want)
	}

	verify := runFickle(t, b, out, reuseSource, gen.ModeVerify)
	if b.calls != 1 || len(verify.Stale) != 0 || len(verify.Expected) != 1 {
		t.Errorf("verify: %d calls, stale %v, expected %v", b.calls, verify.Stale, verify.Expected)
	}
}

// Where the model is written, and so every position in the request, does
// not change the hash: moving a declaration down a line reuses the output.
func TestPositionsDoNotChangeTheRequest(t *testing.T) {
	out, b := t.TempDir(), &fickle{}
	runFickle(t, b, out, reuseSource, gen.ModeWrite)
	runFickle(t, b, out, "// a comment\n\n"+reuseSource, gen.ModeWrite)
	if b.calls != 1 {
		t.Errorf("moving the model asked the backend again: %d calls", b.calls)
	}
}

// A changed request is stale under --verify without asking the backend, and
// a write regenerates and records the new request.
func TestChangedRequestRegenerates(t *testing.T) {
	out, b := t.TempDir(), &fickle{}
	runFickle(t, b, out, reuseSource, gen.ModeWrite)
	changed := reuseSource + "\ntype Sku {\n  code: string\n}\n"

	verify := runFickle(t, b, out, changed, gen.ModeVerify)
	if b.calls != 1 || len(verify.Stale) != 1 || !strings.Contains(verify.Stale[0].Reason, "request changed") {
		t.Errorf("verify: %d calls, stale %v", b.calls, verify.Stale)
	}
	if len(verify.Expected) != 1 {
		t.Errorf("verify expected %v, want the reused file so it is not an orphan", verify.Expected)
	}

	written := runFickle(t, b, out, changed, gen.ModeWrite)
	if b.calls != 2 || len(written.Written) != 1 {
		t.Errorf("write: %d calls, wrote %v", b.calls, written.Written)
	}
	if verify := runFickle(t, b, out, changed, gen.ModeVerify); len(verify.Stale) != 0 {
		t.Errorf("verify after regenerating: %v", verify.Stale)
	}
}

// A reused file edited by hand fails --verify, and a write replaces it.
func TestEditedReusedFile(t *testing.T) {
	out, b := t.TempDir(), &fickle{}
	runFickle(t, b, out, reuseSource, gen.ModeWrite)
	path := filepath.Join(out, "out.txt")
	if err := os.WriteFile(path, []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	verify := runFickle(t, b, out, reuseSource, gen.ModeVerify)
	if b.calls != 1 || len(verify.Stale) != 1 || verify.Stale[0].Reason != "differs" {
		t.Errorf("verify: %d calls, stale %v", b.calls, verify.Stale)
	}
	runFickle(t, b, out, reuseSource, gen.ModeWrite)
	if b.calls != 2 || read(t, path) == "edited\n" {
		t.Errorf("write: %d calls, file %q", b.calls, read(t, path))
	}
}

// A target never generated is stale under --verify, without asking.
func TestNeverGeneratedIsStale(t *testing.T) {
	b := &fickle{}
	verify := runFickle(t, b, t.TempDir(), reuseSource, gen.ModeVerify)
	if b.calls != 0 || len(verify.Stale) != 1 {
		t.Errorf("verify: %d calls, stale %v", b.calls, verify.Stale)
	}
}

// --clean always asks the backend again.
func TestCleanRegenerates(t *testing.T) {
	out, b := t.TempDir(), &fickle{}
	runFickle(t, b, out, reuseSource, gen.ModeWrite)
	runFickle(t, b, out, reuseSource, gen.ModeClean)
	if b.calls != 2 {
		t.Errorf("clean made %d calls, want 2", b.calls)
	}
	if verify := runFickle(t, b, out, reuseSource, gen.ModeVerify); len(verify.Stale) != 0 {
		t.Errorf("verify after clean: %v", verify.Stale)
	}
}

// Reused files are reported with the warnings the backend gave when it
// wrote them, so a lossy generation stays visible on every later run.
func TestReusedOutputReportsItsWarnings(t *testing.T) {
	out, b := t.TempDir(), &fickle{warn: "dropped a constraint"}
	runFickle(t, b, out, reuseSource, gen.ModeWrite)
	b.warn = ""

	for _, mode := range []gen.Mode{gen.ModeWrite, gen.ModeVerify} {
		result := runFickle(t, b, out, reuseSource, mode)
		if b.calls != 1 || len(result.Diagnostics) != 1 || result.Diagnostics[0].GetMessage() != "dropped a constraint" || result.Diagnostics[0].GetCode() != "lossy.constraint" {
			t.Errorf("mode %v: %d calls, diagnostics %v", mode, b.calls, result.Diagnostics)
		}
	}
}

// A generation that wrote no files is reused like any other.
func TestEmptyOutputIsReused(t *testing.T) {
	out, b := t.TempDir(), &fickle{empty: true}
	runFickle(t, b, out, reuseSource, gen.ModeWrite)
	if b.calls != 1 {
		t.Fatalf("first run made %d calls", b.calls)
	}
	if again := runFickle(t, b, out, reuseSource, gen.ModeWrite); b.calls != 1 || len(again.Written) != 0 {
		t.Errorf("second run: %d calls, wrote %v", b.calls, again.Written)
	}
	if verify := runFickle(t, b, out, reuseSource, gen.ModeVerify); b.calls != 1 || len(verify.Stale) != 0 {
		t.Errorf("verify: %d calls, stale %v", b.calls, verify.Stale)
	}
}

// Reused output was checked when it was written, so reusing it runs no
// check: a check that would now fail does not fail the run.
func TestReusedOutputRunsNoCheck(t *testing.T) {
	out, b := t.TempDir(), &fickle{}
	runFickle(t, b, out, reuseSource, gen.ModeWrite)

	ran := filepath.ToSlash(filepath.Join(t.TempDir(), "ran"))
	checks := &host.Checks{Commands: []host.Command{{Name: "fail", Args: []string{"sh", "-c", "touch " + ran + "; exit 1"}}}}
	target := gen.Target{Job: fickleJob(t, b, out, reuseSource), Checks: checks}
	result, err := gen.Run(context.Background(), b, target, gen.ModeWrite, dirs(t))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if b.calls != 1 || len(result.Reused) != 1 {
		t.Errorf("%d calls, reused %v", b.calls, result.Reused)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("reusing output ran the check")
	}
}
