package gen_test

import (
	"path/filepath"
	"testing"

	"github.com/unstoppablemango/tdl/internal/gen"
	"github.com/unstoppablemango/tdl/ir"
)

func block(name, out string) *ir.TargetBlock {
	b := &ir.TargetBlock{Meta: &ir.Meta{Name: name}}
	if out != "" {
		b.Directives = []*ir.Directive{{
			Name:   "out",
			Target: name,
			Args:   []*ir.Literal{{Kind: ir.LiteralKind_LITERAL_KIND_STRING, Text: out}},
		}}
	}
	return b
}

// An out directive is relative to the file declaring its target block, the
// way an import or an include is, so where output goes does not depend on
// where tdl runs. An absolute path is taken as given, and no directive is "".
func TestOutIsRelativeToTheDeclaringFile(t *testing.T) {
	at := func(b *ir.TargetBlock, file string) *ir.TargetBlock {
		b.Meta.Position = &ir.Position{Filename: file}
		return b
	}
	file := filepath.Join("model", "cluster.tdl")
	if got, want := gen.Out(at(block("go", "../api/model"), file)), filepath.FromSlash("api/model"); got != want {
		t.Errorf("relative out = %q, want %q", got, want)
	}
	if got := gen.Out(at(block("sql", "/abs/sql"), file)); got != "/abs/sql" {
		t.Errorf("absolute out = %q, want it as given", got)
	}
	if got := gen.Out(block("go", "")); got != "" {
		t.Errorf("no out = %q", got)
	}
}

func TestBuiltinRegistry(t *testing.T) {
	if _, ok := gen.Builtin("debug"); !ok {
		t.Error("debug is not registered")
	}
	if _, ok := gen.Builtin("nonesuch"); ok {
		t.Error("an unknown name resolved to a backend")
	}
	if names := gen.BuiltinNames(); len(names) == 0 {
		t.Error("no backends are compiled in")
	}
}
