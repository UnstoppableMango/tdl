package analysis

import (
	"slices"

	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// DropFunctions removes from m every field whose type holds a function
// type, for a backend that writes none, and warns at each one.
func DropFunctions(m *ir.Model, backend string) []*plugin.Diagnostic {
	var diags []*plugin.Diagnostic
	drop := func(owner string, fields []*ir.Field) []*ir.Field {
		return slices.DeleteFunc(fields, func(f *ir.Field) bool {
			if !holdsFunction(m, f.GetType(), map[int32]bool{}) {
				return false
			}
			diags = append(diags, &plugin.Diagnostic{
				Severity: plugin.Severity_SEVERITY_WARNING,
				Message:  owner + "." + f.GetMeta().GetName() + " holds a function type, which the " + backend + " backend does not write yet",
				Position: f.GetMeta().GetPosition(),
				Code:     host.LossUnsupported,
			})
			return true
		})
	}
	for _, d := range m.GetDecls() {
		name := d.GetMeta().GetName()
		switch {
		case d.GetStructure() != nil:
			d.GetStructure().Fields = drop(name, d.GetStructure().GetFields())
		case d.GetClass() != nil:
			d.GetClass().Fields = drop(name, d.GetClass().GetFields())
		case d.GetEnumeration() != nil && !d.GetEnumeration().GetUnion():
			// A union's variant keeps its one field; the field holding
			// the union is the one left out.
			for _, v := range d.GetEnumeration().GetVariants() {
				v.Fields = drop(name+"."+v.GetMeta().GetName(), v.GetFields())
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
