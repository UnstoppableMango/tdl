package analysis

import (
	"slices"

	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// DropFunctions removes from m every field whose type holds a function
// type, except in a declaration keep reports, and warns at each one that
// it holds a function type, followed by why. When a is not nil, the
// views of the removed fields leave it too, so it still matches m.
func DropFunctions(m *ir.Model, a *plugin.Analysis, keep func(*ir.Decl) bool, why string) []*plugin.Diagnostic {
	var diags []*plugin.Diagnostic
	drop := func(owner string, fields []*ir.Field, views []*plugin.MemberView) ([]*ir.Field, []*plugin.MemberView) {
		var kept []*ir.Field
		var keptViews []*plugin.MemberView
		for i, f := range fields {
			if holdsFunction(m, f.GetType(), map[int32]bool{}) {
				diags = append(diags, &plugin.Diagnostic{
					Severity: plugin.Severity_SEVERITY_WARNING,
					Message:  owner + "." + f.GetMeta().GetName() + " holds a function type, " + why,
					Position: f.GetMeta().GetPosition(),
					Code:     host.LossUnsupported,
				})
				continue
			}
			kept = append(kept, f)
			if i < len(views) {
				keptViews = append(keptViews, views[i])
			}
		}
		return kept, keptViews
	}
	for i, d := range m.GetDecls() {
		if keep(d) {
			continue
		}
		view := &plugin.DeclView{}
		if i < len(a.GetDecls()) {
			view = a.GetDecls()[i]
		}
		name := d.GetMeta().GetName()
		switch {
		case d.GetStructure() != nil:
			d.GetStructure().Fields, view.Fields = drop(name, d.GetStructure().GetFields(), view.GetFields())
		case d.GetClass() != nil:
			d.GetClass().Fields, _ = drop(name, d.GetClass().GetFields(), nil)
		case d.GetEnumeration() != nil && !d.GetEnumeration().GetUnion():
			// A union's variant keeps its one field; the field holding
			// the union is the one left out.
			for j, v := range d.GetEnumeration().GetVariants() {
				vv := &plugin.MemberView{}
				if j < len(view.GetVariants()) {
					vv = view.GetVariants()[j]
				}
				v.Fields, vv.Fields = drop(name+"."+v.GetMeta().GetName(), v.GetFields(), vv.GetFields())
			}
		}
	}
	return diags
}

// holdsFunction reports whether a type is a function type or names one
// through its arguments, an alias, a newtype, or a union's alternatives.
func holdsFunction(m *ir.Model, id *ir.ID, seen map[int32]bool) bool {
	t := m.Type(id)
	if t == nil || seen[id.GetIndex()] {
		return false
	}
	seen[id.GetIndex()] = true
	if t.GetFunc() != nil {
		return true
	}
	decl := m.Decl(t.GetCtor())
	if a := decl.GetAlias(); a != nil && holdsFunction(m, a.GetTarget(), seen) {
		return true
	}
	if n := decl.GetNewtype(); n != nil && holdsFunction(m, n.GetBase(), seen) {
		return true
	}
	if e := decl.GetEnumeration(); e.GetUnion() && slices.ContainsFunc(e.GetVariants(), func(v *ir.Variant) bool {
		return holdsFunction(m, v.GetFields()[0].GetType(), seen)
	}) {
		return true
	}
	return slices.ContainsFunc(t.GetArgs(), func(arg *ir.ID) bool { return holdsFunction(m, arg, seen) })
}
