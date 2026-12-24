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

// Requests builds a request per block of model for target, checking the
// directives once and adding what Depend does for a nondeterministic
// backend given a loader. A non-empty out overrides each block's, and a
// model with no block for the target gets one request with no block.
// The diagnostics come back unsilenced. A fatal directive or analysis
// problem yields no requests, and a failed Depend drops its block.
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
	for i, block := range blocks {
		dir := out
		if dir == "" {
			dir = Out(block)
		}
		// The analysis reads the model, not the block, so every block
		// finds the same problems.
		req, problems := analysis.Request(model, desc, target, dir)
		if i == 0 {
			diags = append(diags, problems...)
		}
		if host.Fatal(problems) {
			return nil, diags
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
