package nix

import (
	"cmp"
	"slices"
	"strings"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/ir"
)

// lambda is the head of a parameterized declaration's binding, a function
// from a type per parameter: "K: V: ". Nix does not check a requires
// clause, so one warns.
func (g *generator) lambda(d *ir.Decl) (string, error) {
	var b strings.Builder
	name := d.GetMeta().GetName()
	for _, p := range d.Params() {
		pos := cmp.Or(p.GetPosition(), d.GetMeta().GetPosition())
		v := p.GetName()
		switch {
		case !identifier(v) || reserved(v):
			return "", emit.Lost(emit.LossGeneric, pos, "type parameter %s of %s cannot be a Nix function's argument", v, name)
		case slices.ContainsFunc(g.Own(), func(o *ir.Decl) bool { return g.attr(o) == v }):
			return "", emit.Lost(emit.LossGeneric, pos, "type parameter %s of %s would hide the declaration bound as %s", v, name, v)
		}
		b.WriteString(v + ": ")
	}
	if len(d.Constraints()) > 0 {
		g.Lossy(emit.LossClass, d.GetMeta().GetPosition(), "%s requires classes of its parameters, which Nix does not check", name)
	}
	return b.String(), nil
}

// param is a type parameter, applied to args when it takes some, which
// warns, since Nix checks no argument's kind.
func (g *generator) param(r *emit.Ref) (string, error) {
	// A parameter another declaration owns is a parameterized alias's,
	// reached unsubstituted through its expansion.
	if owner := g.Model.Decl(g.Model.Type(r.ID).GetParam().GetOwner()); owner != g.rendering {
		return "", emit.Lost(emit.LossGeneric, r.Pos, "%s is a parameterized alias, which is not generated yet", owner.GetMeta().GetName())
	}
	if len(r.Args) > 0 {
		g.Lossy(emit.LossGeneric, r.Pos, "type parameter %s is applied to type arguments, and Nix checks no argument's kind", r.Name)
	}
	return g.apply(r.Name, r.Args)
}

// constructor reports whether r names a parameterized declaration with
// arguments still to apply, which only a parameter applied to them can use.
func (g *generator) constructor(r *emit.Ref) bool {
	return r.Form == emit.Named && len(r.Decl.Params()) > len(r.Args)
}

// recursive reports whether d is a struct reaching the declaration being
// rendered, whose option docs would never end.
func (g *generator) recursive(d *ir.Decl) bool {
	return d.GetStructure() != nil && g.reaches(d, g.current, map[*ir.Decl]bool{})
}

// apply is a function applied to the option types of args.
func (g *generator) apply(fn string, args []*emit.Ref) (string, error) {
	out := []string{fn}
	for _, a := range args {
		var t string
		var err error
		switch {
		case g.constructor(a) && g.recursive(a.Decl):
			err = emit.Lost(emit.LossGeneric, a.Pos, "%s is passed unapplied inside its own declaration, which Nix cannot hide from option docs", a.Decl.GetMeta().GetName())
		case g.constructor(a):
			t, err = g.apply(g.attr(a.Decl), a.Args)
		default:
			t, err = g.typ(a)
		}
		if err != nil {
			return "", err
		}
		out = append(out, arg(t))
	}
	return strings.Join(out, " "), nil
}
