package cli

import (
	"context"
	"fmt"
	"slices"

	"github.com/unstoppablemango/tdl/internal/analysis"
	"github.com/unstoppablemango/tdl/internal/config"
	"github.com/unstoppablemango/tdl/internal/gen"
	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// foreignReader reads a foreign import through its target's reverse
// backend, as `tdl import` does, dropping the warnings cfg allows.
type foreignReader struct {
	ctx   context.Context
	cfg   *config.Config
	allow []string
}

func (r foreignReader) Read(target string, file *plugin.File) (*ir.Model, []*plugin.Diagnostic, error) {
	backend, err := gen.Resolve(target)
	if err != nil {
		return nil, nil, err
	}
	importer, ok := backend.(plugin.Importer)
	if !ok || !backend.Describe().Reverse {
		return nil, nil, fmt.Errorf("%s does not import", target)
	}
	allowed := slices.Concat(r.cfg.Allowed(target), r.allow)
	resp, err := importer.Import(r.ctx, &plugin.ImportRequest{Target: target, Files: []*plugin.File{file}, AllowLossy: allowed})
	if err != nil {
		return nil, nil, err
	}
	kept := host.Silence(resp.GetDiagnostics(), allowed)
	if host.Fatal(kept) {
		return nil, kept, nil
	}
	m, err := analysis.Imported(resp)
	return m, kept, err
}
