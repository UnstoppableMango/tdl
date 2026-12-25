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
		alts = append(alts, Alternative{Variant: v, Type: t, Shape: wire.Of(s.Model, t)})
	}
	return alts
}
