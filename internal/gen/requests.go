package gen

import (
	"github.com/unstoppablemango/tdl/internal/analysis"
	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/internal/output"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// Job is one target block's request, ready for its backend.
type Job struct {
	// Block is nil when the model has no block for the target.
	Block   *ir.TargetBlock
	Request *plugin.Request
	// Read is every dependency file Depend read, for `--make`.
	Read []string
}

// Requests builds a request per block of model for target: it checks the
// directives once, then analyzes the model for each block, and, for a
// nondeterministic backend given a loader, adds what Depend does, reading
// dependency output through dirs. A non-empty out overrides each block's
// own. A model with no block for the target gets one request with no
// block.
//
// The diagnostics come back unsilenced. A fatal directive problem yields
// no job; a fatal analysis problem, or a Depend failure, drops its block.
func Requests(model *ir.Model, desc plugin.Description, target, out string, loader sema.Loader, dirs *output.Dirs) ([]Job, []*plugin.Diagnostic) {
	diags := host.CheckDirectives(target, model, desc)
	if host.Fatal(diags) {
		return nil, diags
	}
	var blocks []*ir.TargetBlock
	for _, b := range model.GetTargets() {
		if b.GetMeta().GetName() == target {
			blocks = append(blocks, b)
		}
	}
	if len(blocks) == 0 {
		blocks = []*ir.TargetBlock{nil}
	}

	var jobs []Job
	for _, block := range blocks {
		dir := out
		if dir == "" {
			dir = Out(block)
		}
		req, problems := analysis.Request(model, desc, target, dir)
		diags = append(diags, problems...)
		if host.Fatal(problems) {
			continue
		}
		job := Job{Block: block, Request: req}
		if desc.Nondeterministic && loader != nil {
			read, err := Depend(req, loader, dirs)
			if err != nil {
				diags = append(diags, &plugin.Diagnostic{
					Severity: plugin.Severity_SEVERITY_ERROR,
					Message:  err.Error(),
					Position: block.GetMeta().GetPosition(),
				})
				continue
			}
			job.Read = read
		}
		jobs = append(jobs, job)
	}
	return jobs, diags
}
