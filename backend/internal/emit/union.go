package emit

import (
	"github.com/unstoppablemango/tdl/internal/wire"
	"github.com/unstoppablemango/tdl/ir"
)

// Alternative is one alternative of a union: a variant of the enum the
// union lowers to.
type Alternative struct {
	Variant *ir.Variant
	// Type is the alternative as written, the variant's one field.
	Type *ir.ID
	// Shape is the JSON type the alternative is written as. It is
	// [wire.Unknown] for a declaration in another package.
	Shape wire.Shape
	// Struct is the struct a tagged alternative is, whose properties sit
	// beside the discriminant. It is nil for a fielded enum, whose value
	// sits under `value`, and for a bare alternative.
	Struct *ir.Decl
}

// Tagged reports whether the alternative carries the union's discriminant
// on the wire, as a struct and a fielded enum do. Any other alternative is
// written bare.
func (a Alternative) Tagged() bool {
	return a.Shape == wire.Tagged
}

// Union is the alternatives of the enum a union lowers to, in variant
// order, or nil for any other declaration. [Session.Resolve] returns a
// union as [Named], so a backend with no union of its own writes the enum.
func (s *Session) Union(enum *ir.Decl) []Alternative {
	if !enum.GetEnumeration().GetUnion() {
		return nil
	}
	var alts []Alternative
	for _, v := range enum.GetEnumeration().GetVariants() {
		t := v.GetFields()[0].GetType()
		a := Alternative{Variant: v, Type: t, Shape: wire.Of(s.Model, t)}
		if ref, err := s.Resolve(t); err == nil && a.Tagged() {
			if ref, err = s.Expand(ref); err == nil {
				a.Struct = ref.Decl
			}
			if a.Struct.GetStructure() == nil {
				a.Struct = nil
			}
		}
		alts = append(alts, a)
	}
	return alts
}

// CheckUnion returns an [UnsupportedError] at the first alternative a JSON
// target cannot write: one declared in another package, whose shape the
// request does not carry, or a struct with a property named as the
// union's discriminant, which it carries beside its properties.
func (s *Session) CheckUnion(enum *ir.Decl) error {
	disc := s.Discriminant(enum)
	for _, a := range s.Union(enum) {
		if t := s.Model.Type(a.Type); t.GetExtern() != nil {
			return Unsupported(t.GetPosition(),
				"%s is declared in another package, and whether it carries a discriminant in a union is unknown", t.GetExtern().GetName())
		}
		for _, f := range a.Struct.Fields() {
			if s.Property(f) == disc {
				return Unsupported(f.GetMeta().GetPosition(),
					"%s.%s takes the name of the discriminant %s carries in a union, and a discriminant directive can rename it",
					a.Struct.GetMeta().GetName(), disc, a.Struct.GetMeta().GetName())
			}
		}
	}
	return nil
}
