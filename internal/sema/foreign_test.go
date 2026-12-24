package sema

import (
	"errors"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
)

// tdlReader reads a foreign file whose content is TDL, by lowering it, so
// lowering's dispatch is tested without a reverse backend.
type tdlReader struct {
	diags []*plugin.Diagnostic
	err   error
	seen  []string // the target of every read
}

func (r *tdlReader) Read(target string, f *plugin.File) (*ir.Model, []*plugin.Diagnostic, error) {
	r.seen = append(r.seen, target)
	if r.err != nil {
		return nil, nil, r.err
	}
	file, err := parser.Parse(f.GetPath(), strings.NewReader(string(f.GetContent())))
	if err != nil {
		return nil, nil, err
	}
	m, diags := Lower(file)
	if len(diags) > 0 {
		return nil, nil, diags
	}
	return m, r.diags, nil
}

func lowerForeign(t *testing.T, r Reader, deps MapLoader, src string) (*ir.Model, Diagnostics) {
	t.Helper()
	file, err := parser.Parse("a.tdl", strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	return Lower(file, WithLoader(deps), WithReader(r))
}

const importsGo = "package a\n\nimport \"types.go\" as g\n\ntype V {\n  o: g.Order\n}\n"

// A foreign file is read by its extension's target and lowered as the
// package it declares, its exported names reachable through the alias.
func TestForeignImportLowersAsItsPackage(t *testing.T) {
	r := &tdlReader{}
	m, diags := lowerForeign(t, r, MapLoader{"types.go": "package shop\n\ntype Order {\n  id: string\n}\n"}, importsGo)
	if len(diags) > 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if len(r.seen) != 1 || r.seen[0] != "go" {
		t.Errorf("read by %v, want [go]", r.seen)
	}
	if got := m.GetImports()[0].GetPackage(); got != "shop" {
		t.Errorf("import package = %q, want shop", got)
	}
	if ext := m.GetExterns()[0]; ext.GetPackage()+"."+ext.GetName() != "shop.Order" {
		t.Errorf("extern = %s.%s, want shop.Order", ext.GetPackage(), ext.GetName())
	}
}

// Only an exported declaration is nameable; a private one is still lowered
// for the exported ones that need it.
func TestForeignImportNamesOnlyExported(t *testing.T) {
	deps := MapLoader{"types.go": "package shop\n\ntype Order {\n  id: id\n}\n\ntype id: string\n"}
	_, diags := lowerForeign(t, &tdlReader{}, deps, importsGo)
	if len(diags) > 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	_, diags = lowerForeign(t, &tdlReader{}, deps, "package a\n\nimport \"types.go\" as g\n\ntype V {\n  i: g.id\n}\n")
	if !strings.Contains(diags.Error(), "g.id is not exported") {
		t.Errorf("diagnostics = %v, want g.id not exported", diags)
	}
}

// Every problem the reader reports, or its failure, is a diagnostic at the
// import line carrying the reader's position.
func TestForeignImportReportsAtTheImport(t *testing.T) {
	deps := MapLoader{"types.go": "package shop\n\ntype Order {}\n"}
	for name, r := range map[string]*tdlReader{
		"diagnostic": {diags: []*plugin.Diagnostic{{
			Severity: plugin.Severity_SEVERITY_WARNING, Code: "lossy.collection", Message: "a slice of slices",
			Position: &ir.Position{Filename: "types.go", Line: 4, Column: 2},
		}}},
		"error": {err: errors.New("types.go:4:2: a slice of slices")},
	} {
		t.Run(name, func(t *testing.T) {
			_, diags := lowerForeign(t, r, deps, importsGo)
			if len(diags) == 0 {
				t.Fatal("expected a diagnostic")
			}
			d := diags[0]
			if d.Pos.Line != 3 || !strings.Contains(d.Msg, "types.go:4:2") || !strings.Contains(d.Msg, "a slice of slices") {
				t.Errorf("diagnostic = %v, want one on line 3 naming types.go:4:2", d)
			}
		})
	}
}

// A name the foreign file takes from another file is a diagnostic naming
// it, since lowering does not follow a foreign file's imports.
func TestForeignImportReportsAnotherFilesName(t *testing.T) {
	deps := MapLoader{"types.go": "package shop\n\ntype Order {\n  at: Time\n}\n\ntype Time {}\n\ntarget go for shop {\n  Time => foreign(\"time\", \"Time\")\n}\n"}
	_, diags := lowerForeign(t, &tdlReader{}, deps, importsGo)
	if !strings.Contains(diags.Error(), `"types.go" takes Time from another file`) {
		t.Errorf("diagnostics = %v, want one naming Time", diags)
	}
}

// An extension no reader claims fails naming it, and so does a foreign
// import with no reader to send it to.
func TestForeignImportNeedsAReader(t *testing.T) {
	deps := MapLoader{"types.go": "package shop\n", "notes.txt": ""}
	_, diags := lowerForeign(t, &tdlReader{}, deps, "package a\n\nimport \"notes.txt\" as n\n")
	if !strings.Contains(diags.Error(), `no backend reads .txt files: "notes.txt"`) {
		t.Errorf("diagnostics = %v, want one naming .txt", diags)
	}

	file, err := parser.Parse("a.tdl", strings.NewReader(importsGo))
	if err != nil {
		t.Fatal(err)
	}
	if _, diags := Lower(file, WithLoader(deps)); !strings.Contains(diags.Error(), `foreign imports need a reader: "types.go"`) {
		t.Errorf("diagnostics = %v, want one asking for a reader", diags)
	}
}
