package cli

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/unstoppablemango/tdl/backend/golang"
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

// Follow resolves a go reader's foreign(importPath, Type) through the go
// command, from the module of the file at from, to the file of that
// package declaring Type.
func (r foreignReader) Follow(target, from string, d *ir.Directive) (string, string, error) {
	args := d.GetArgs()
	if target != golang.Name || len(args) != 2 {
		return "", "", nil
	}
	pkg, typ := args[0].GetText(), args[1].GetText()
	dir, err := filepath.Abs(filepath.Dir(from))
	if err != nil {
		return "", "", err
	}
	cmd := exec.CommandContext(r.ctx, "go", "list", "-find", "-f", "{{.Dir}}{{range .GoFiles}}\n{{.}}{{end}}{{range .CgoFiles}}\n{{.}}{{end}}", pkg)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("go list %s: %w\n%s", pkg, err, strings.TrimSpace(stderr.String()))
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for _, name := range lines[1:] {
		file := filepath.Join(lines[0], name)
		found, err := declares(file, typ)
		if err != nil {
			return "", "", err
		}
		if found {
			rel, err := filepath.Rel(dir, file)
			return filepath.ToSlash(rel), typ, err
		}
	}
	return "", "", fmt.Errorf("package %s declares no type %s", pkg, typ)
}

// declares reports whether the Go file declares the type name.
func declares(file, name string) (bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	for _, decl := range f.Decls {
		if g, ok := decl.(*ast.GenDecl); ok && g.Tok == token.TYPE {
			for _, spec := range g.Specs {
				if spec.(*ast.TypeSpec).Name.Name == name {
					return true, nil
				}
			}
		}
	}
	return false, nil
}
