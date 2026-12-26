// Package wire holds the JSON wire convention's shape table: the JSON type
// a value of each TDL type is written as. Lowering reads it to refuse a
// union whose alternatives a reader could not tell apart.
package wire

import "github.com/unstoppablemango/tdl/ir"

// Shape is the JSON type a value is written as.
type Shape int

const (
	Unknown Shape = iota // a type parameter, or a declaration in another package
	String
	Number
	Boolean
	Array
	Object // a map: an object with no discriminant
	Tagged // a struct or a fielded enum: an object carrying a discriminant
)

func (s Shape) String() string {
	return [...]string{"an unknown value", "a string", "a number", "a boolean", "an array", "an object", "a tagged object"}[s]
}

var primitives = map[string]Shape{
	"string": String, "bytes": String, "decimal": String, "uuid": String,
	"instant": String, "date": String, "duration": String,
	"int": Number, "int32": Number, "int64": Number, "uint32": Number,
	"uint64": Number, "float32": Number, "float64": Number,
	"bool": Boolean,
	"List": Array, "Set": Array,
	"Map": Object,
}

// Of is the shape of a type in m. An alias has its target's shape and a
// newtype its base's.
func Of(m *ir.Model, id *ir.ID) Shape {
	return OfDecl(m, m.Decl(m.Type(id).GetCtor()))
}

// OfDecl is the shape of a value of a declaration in m.
func OfDecl(m *ir.Model, decl *ir.Decl) Shape {
	// Bounded, since a model with diagnostics may hold an alias cycle.
	for range 64 {
		var next *ir.ID
		switch {
		case decl.GetAlias() != nil:
			next = decl.GetAlias().GetTarget()
		case decl.GetNewtype() != nil:
			next = decl.GetNewtype().GetBase()
		case decl.GetStructure() != nil:
			return Tagged
		case decl.GetEnumeration() != nil:
			for _, v := range decl.GetEnumeration().GetVariants() {
				if len(v.GetFields()) > 0 {
					return Tagged
				}
			}
			return String
		default:
			if decl.GetPrimitive() == nil {
				return Unknown
			}
			return primitives[decl.GetMeta().GetName()]
		}
		decl = m.Decl(m.Type(next).GetCtor())
	}
	return Unknown
}
