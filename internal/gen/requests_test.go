package gen_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/internal/gen"
	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/internal/output"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/plugin"
)

const twoBlocks = `package shop

type Money {
  cents: int64
}

target fickle for shop {
  out("a")
  bogus
}

target fickle for shop {
  out("b")
}
`

// Each directive problem is reported once, however many blocks the
// target has, and each block gets a request for its own out.
func TestRequestsChecksDirectivesOnce(t *testing.T) {
	model := lowerSource(t, "requests.tdl", twoBlocks)
	jobs, diags := gen.Requests(model, (&fickle{}).Describe(), "fickle", "", nil, dirs(t))
	if len(diags) != 1 || !strings.Contains(diags[0].GetMessage(), "bogus") {
		t.Errorf("diagnostics = %v, want one about bogus", diags)
	}
	var outs []string
	for _, j := range jobs {
		outs = append(outs, j.Request.GetOut())
	}
	if !slices.Equal(outs, []string{"a", "b"}) {
		t.Errorf("outs = %v", outs)
	}
}

// A non-empty out overrides every block's.
func TestRequestsOutOverrides(t *testing.T) {
	model := lowerSource(t, "requests.tdl", twoBlocks)
	jobs, _ := gen.Requests(model, (&fickle{}).Describe(), "fickle", "o", nil, dirs(t))
	if len(jobs) != 2 || jobs[0].Request.GetOut() != "o" || jobs[1].Request.GetOut() != "o" {
		t.Errorf("jobs = %v", jobs)
	}
}

// A model with no block for the target gets one request with no block.
func TestRequestsWithoutABlock(t *testing.T) {
	model := lowerSource(t, "requests.tdl", reuseSource)
	jobs, diags := gen.Requests(model, (&fickle{}).Describe(), "fickle", "", nil, dirs(t))
	if len(diags) != 0 || len(jobs) != 1 || jobs[0].Block != nil || jobs[0].Request.GetTarget() != "fickle" {
		t.Errorf("jobs = %v, diagnostics = %v", jobs, diags)
	}
}

// A fatal directive problem, here post with no command, yields no request.
func TestRequestsFatalDirective(t *testing.T) {
	model := lowerSource(t, "requests.tdl", strings.Replace(twoBlocks, "bogus", "post()", 1))
	jobs, diags := gen.Requests(model, (&fickle{}).Describe(), "fickle", "", nil, dirs(t))
	if len(jobs) != 0 || !host.Fatal(diags) {
		t.Errorf("jobs = %v, diagnostics = %v", jobs, diags)
	}
}

// A fatal analysis problem yields no request, and is reported once
// however many blocks the target has.
func TestRequestsFatalAnalysis(t *testing.T) {
	src := strings.Replace(strings.Replace(twoBlocks, "cents: int64", "code: string where { length(8..2) }", 1), "bogus", "", 1)
	jobs, diags := gen.Requests(lowerSource(t, "requests.tdl", src), (&fickle{}).Describe(), "fickle", "", nil, dirs(t))
	if len(jobs) != 0 || len(diags) != 1 || !host.Fatal(diags) {
		t.Errorf("jobs = %v, diagnostics = %v", jobs, diags)
	}
}

// For a nondeterministic backend, Depend runs, and what it read comes back.
func TestRequestsDepend(t *testing.T) {
	dir := depProject(t)
	runFile(t, &fickle{}, filepath.Join(dir, "billing.tdl"), gen.ModeWrite)
	jobs, diags := gen.Requests(dependentModel(t, dir), (&fickle{}).Describe(), "fickle", "", sema.FSLoader{}, dirs(t))
	if len(diags) != 0 || len(jobs) != 1 {
		t.Fatalf("jobs = %v, diagnostics = %v", jobs, diags)
	}
	want := []string{filepath.Join(dir, "gen/billing", output.MarkerName), filepath.Join(dir, "gen/billing/out.txt")}
	if !slices.Equal(jobs[0].Read, want) {
		t.Errorf("read %v, want %v", jobs[0].Read, want)
	}
	if len(jobs[0].Request.GetDependencies()) != 1 {
		t.Errorf("dependencies = %v", jobs[0].Request.GetDependencies())
	}
}

// A Depend failure is an error at the block, and drops it.
func TestRequestsDependFailure(t *testing.T) {
	dir := depProject(t)
	// A marker that cannot be read.
	if err := os.MkdirAll(filepath.Join(dir, "gen/billing", output.MarkerName), 0o755); err != nil {
		t.Fatal(err)
	}
	model := dependentModel(t, dir)
	jobs, diags := gen.Requests(model, (&fickle{}).Describe(), "fickle", "", sema.FSLoader{}, dirs(t))
	if len(jobs) != 0 || len(diags) != 1 || diags[0].GetSeverity() != plugin.Severity_SEVERITY_ERROR {
		t.Fatalf("jobs = %v, diagnostics = %v", jobs, diags)
	}
	if pos := diags[0].GetPosition(); pos.GetLine() != model.GetTargets()[0].GetMeta().GetPosition().GetLine() {
		t.Errorf("position = %v, want the block's", pos)
	}
}
