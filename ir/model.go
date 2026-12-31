// Package ir is the resolved semantic model backends consume. The messages
// are generated from proto/tdl/ir/v1/ir.proto; the helpers are hand written.
package ir

import (
	"strconv"
	"strings"
)

// Unresolved is the index an [ID] carries when its name did not resolve.
// The ID keeps the name as written.
const Unresolved = -1

// Resolved reports whether id points at a table entry.
func (x *ID) Resolved() bool {
	return x != nil && x.GetIndex() >= 0
}

// Decl returns the declaration id references, or nil if it does not resolve
// to one.
func (x *Model) Decl(id *ID) *Decl {
	if !id.Resolved() || int(id.GetIndex()) >= len(x.GetDecls()) {
		return nil
	}
	return x.GetDecls()[id.GetIndex()]
}

// Type returns the type reference id points at, or nil if it does not
// resolve to one.
func (x *Model) Type(id *ID) *Type {
	if !id.Resolved() || int(id.GetIndex()) >= len(x.GetTypes()) {
		return nil
	}
	return x.GetTypes()[id.GetIndex()]
}

// FindDecl returns the declaration with the given fully qualified name and
// its ID, reporting false when there is none.
func (x *Model) FindDecl(name string) (*Decl, *ID, bool) {
	for i, d := range x.GetDecls() {
		if d.GetMeta().GetName() == name {
			return d, &ID{Index: int32(i), Name: name}, true
		}
	}
	return nil, nil, false
}

// Fields returns a struct declaration's fields, or nil. An enum's fields
// belong to its variants.
func (d *Decl) Fields() []*Field {
	if s := d.GetStructure(); s != nil {
		return s.GetFields()
	}
	return nil
}

// Params returns the type parameters of a declaration, or nil.
func (d *Decl) Params() []*Param {
	switch {
	case d.GetAlias() != nil:
		return d.GetAlias().GetParams()
	case d.GetNewtype() != nil:
		return d.GetNewtype().GetParams()
	case d.GetStructure() != nil:
		return d.GetStructure().GetParams()
	case d.GetEnumeration() != nil:
		return d.GetEnumeration().GetParams()
	case d.GetClass() != nil:
		return d.GetClass().GetParams()
	}
	return nil
}

// Constraints returns the `requires` clause on a declaration's type
// parameters, or nil.
func (d *Decl) Constraints() []*ClassRef {
	switch {
	case d.GetNewtype() != nil:
		return d.GetNewtype().GetConstraints()
	case d.GetStructure() != nil:
		return d.GetStructure().GetConstraints()
	case d.GetEnumeration() != nil:
		return d.GetEnumeration().GetConstraints()
	case d.GetClass() != nil:
		return d.GetClass().GetConstraints()
	}
	return nil
}

// IsDeprecated reports whether the node is marked deprecated.
func (m *Meta) IsDeprecated() bool { return m.GetDeprecated() != nil }

// Satisfying returns the declarations in this model satisfying a class,
// closed over the classes that class requires.
func (x *Model) Satisfying(class *ID) []*ID {
	return x.satisfaction(class).GetDecls()
}

// satisfaction is the index entry for a class, or nil.
func (x *Model) satisfaction(class *ID) *Satisfaction {
	for _, sat := range x.GetSatisfies() {
		if sat.GetClass().GetIndex() == class.GetIndex() {
			return sat
		}
	}
	return nil
}

// Unit returns the unit an [ID] indexes, or nil when the ID did not
// resolve.
func (x *Model) Unit(id *ID) *Unit {
	if !id.Resolved() || int(id.GetIndex()) >= len(x.GetUnits()) {
		return nil
	}
	return x.GetUnits()[id.GetIndex()]
}

// SatisfyingTypes returns the instantiated types that satisfy a class
// through a conditional instance, such as `Page<Order>` given
// `instance <T> Auditable<Page<T>> requires Auditable<T>`.
func (x *Model) SatisfyingTypes(class *ID) []*ID {
	return x.satisfaction(class).GetTypes()
}

// KindName is how a diagnostic names a literal kind: "a string", "an
// integer", and so on.
func KindName(k LiteralKind) string {
	switch k {
	case LiteralKind_LITERAL_KIND_STRING:
		return "a string"
	case LiteralKind_LITERAL_KIND_INT:
		return "an integer"
	case LiteralKind_LITERAL_KIND_FLOAT:
		return "a float"
	case LiteralKind_LITERAL_KIND_BOOL:
		return "a boolean"
	case LiteralKind_LITERAL_KIND_NAME:
		return "a name"
	case LiteralKind_LITERAL_KIND_REGEX:
		return "a regex"
	case LiteralKind_LITERAL_KIND_LIST:
		return "a list"
	case LiteralKind_LITERAL_KIND_RANGE:
		return "a range"
	case LiteralKind_LITERAL_KIND_UNSPECIFIED:
		return "an unspecified value"
	}
	// A kind from a newer schema.
	return "an unrecognized value"
}

// Call renders a directive as a target block writes it, without its
// target: `number(5)`, or the bare name when it takes no arguments.
func (d *Directive) Call() string {
	if len(d.GetArgs()) == 0 {
		return d.GetName()
	}
	args := make([]string, len(d.GetArgs()))
	for i, a := range d.GetArgs() {
		args[i] = a.Source()
	}
	return d.GetName() + "(" + strings.Join(args, ", ") + ")"
}

// Source renders a literal as TDL source spells it: a string quoted, a
// regex between slashes, a range as `lo..hi`, and anything else as written.
func (l *Literal) Source() string {
	switch l.GetKind() {
	case LiteralKind_LITERAL_KIND_STRING:
		return strconv.Quote(l.GetText())
	case LiteralKind_LITERAL_KIND_REGEX:
		return "/" + l.GetText() + "/"
	case LiteralKind_LITERAL_KIND_LIST:
		items := make([]string, len(l.GetItems()))
		for i, item := range l.GetItems() {
			items[i] = item.Source()
		}
		return "[" + strings.Join(items, ", ") + "]"
	case LiteralKind_LITERAL_KIND_RANGE:
		var s string
		if r := l.GetRange(); r != nil {
			if r.Low != nil {
				s = strconv.FormatInt(*r.Low, 10)
			}
			s += ".."
			if r.High != nil {
				s += strconv.FormatInt(*r.High, 10)
			}
		}
		return s
	}
	return l.GetText()
}

// FuncText renders a function type as TDL spells it, with text rendering
// each type: `(id: string) -> Widget`, and `-> ()` for no result.
func FuncText(f *Func, text func(*ID) string) string {
	params := make([]string, len(f.GetParams()))
	for i, p := range f.GetParams() {
		params[i] = text(p.GetType())
		if n := p.GetMeta().GetName(); n != "" {
			params[i] = n + ": " + params[i]
		}
	}
	result := "()"
	if f.GetResult() != nil {
		result = text(f.GetResult())
	}
	return "(" + strings.Join(params, ", ") + ") -> " + result
}
