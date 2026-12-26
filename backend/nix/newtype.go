package nix

import (
	"fmt"
	"strings"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/ir"
)

// newtype renders a newtype as its base under its own name and
// description, since Nix types are structural.
func (g *generator) newtype(b *strings.Builder, d *ir.Decl, attr string) error {
	r, err := g.Resolve(d.GetNewtype().GetBase())
	if err != nil {
		return err
	}
	g.current = nil
	t, err := g.typ(r)
	if err != nil {
		return err
	}
	t = g.constrain(d.GetMeta().GetName(), r, t, d.GetNewtype().GetValueConstraints())
	g.Lossy(emit.LossNewtype, d.GetMeta().GetPosition(), "%s is a newtype, and Nix has no nominal types, so it is its base", d.GetMeta().GetName())
	desc := description(d.GetMeta())
	if desc == "" {
		desc = attr
	}
	if strings.Contains(t, "\n") {
		fmt.Fprintf(b, "  %s =\n    %s\n    // {\n      name = %s;\n      description = %s;\n    };\n", attr, strings.ReplaceAll(t, "\n", "\n    "), str(attr), str(desc))
		return nil
	}
	fmt.Fprintf(b, "  %s = %s // {\n    name = %s;\n    description = %s;\n  };\n", attr, t, str(attr), str(desc))
	return nil
}

// alias renders an alias as a let binding, which the file exports too.
func (g *generator) alias(b *strings.Builder, d *ir.Decl, attr string) error {
	r, err := g.Resolve(d.GetAlias().GetTarget())
	if err != nil {
		return err
	}
	g.current = nil
	t, err := g.typ(r)
	if err != nil {
		return err
	}
	fmt.Fprintf(b, "  %s = %s;\n", attr, t)
	return nil
}

// aliased is the binding a reference names when it is written through an
// alias the file binds. A struct reaching itself through one expands it,
// so the reference to itself is opaque.
func (g *generator) aliased(r *emit.Ref) (string, bool) {
	name, ok := g.aliases[r.Alias]
	if !ok || r.Alias == nil || g.current == nil {
		return name, ok
	}
	for _, d := range g.TypeReferences(r.Alias.GetAlias().GetTarget()) {
		if g.reaches(d, g.current, map[*ir.Decl]bool{}) {
			return "", false
		}
	}
	return name, true
}
