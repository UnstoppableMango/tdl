package emit

import (
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// Form is which of the prelude's shapes a type reference resolved to.
type Form int

const (
	// Prim is a primitive that is not a collection: `string`, `int`, and so
	// on. [Ref.Name] says which.
	Prim Form = iota + 1
	List
	Set
	Map
	// Option is `T?`.
	Option
	// Nullable is `T | null`.
	Nullable
	// Named is a struct, an enum, or a newtype. [Ref.Decl] is it.
	Named
	// Extern is a declaration from another package; [Ref.Name] is its
	// qualified name. Only a [Session] with Externs set resolves one.
	Extern
	// Param is a type parameter; [Ref.Name] is its name. Only a [Session]
	// with Generics set resolves one.
	Param
	// Func is a function type: [Ref.Params] and [Ref.Result]. Only a
	// [Session] with Functions set resolves one.
	Func
)

// FuncParam is a function's parameter; Name is empty when the model
// leaves it unnamed.
type FuncParam struct {
	Name string
	Type *Ref
}

// Ref is a type reference with its aliases expanded and its prelude
// spellings recognized.
type Ref struct {
	Form Form

	// Name is the primitive's name when Form is [Prim].
	Name string
	// Unit is a primitive's unit, spelled as the analysis spells its
	// dimensions, or "" when it has none.
	Unit string

	// Elem is the element of a List or a Set, the value of a Map, and what
	// an Option or a Nullable wraps.
	Elem *Ref
	// Key is the key of a Map.
	Key *Ref

	// Decl is the declaration when Form is [Named].
	Decl *ir.Decl

	// Extern is the extern when Form is [Extern].
	Extern *ir.Extern

	// Params are a Func's parameters, and Result its result, nil when it
	// has none.
	Params []FuncParam
	Result *Ref

	// Args are the type arguments a Named, an Extern, or a Param is
	// applied to, when the [Session] has Generics set.
	Args []*Ref

	// ID is the type table entry, after alias expansion.
	ID *ir.ID
	// Alias is the alias the reference was written through, if any.
	Alias *ir.Decl
	Pos   *ir.Position
}

// Resolve walks a type reference into a [Ref], or returns an
// [UnsupportedError] saying why it cannot be generated.
//
// It reads the request's analysis, which matches the spellings lowering
// knows (List, Set, Map, Option, Nullable) by name, since the prelude is
// replaceable. A primitive of any name resolves; whether the target has a
// type for it is the backend's decision.
func (s *Session) Resolve(id *ir.ID) (*Ref, error) {
	if s.Model.Type(id) == nil {
		return nil, Unsupported(nil, "type %s did not resolve", id.GetName())
	}
	v := s.analysis().GetTypes()[id.GetIndex()]
	generic := s.Generics && (v.GetForm() == plugin.Form_FORM_PARAM || v.GetRefusal().GetReason() == plugin.Refusal_REASON_TYPE_ARGS)
	function := s.Functions && v.GetForm() == plugin.Form_FORM_FUNCTION
	if r := v.GetRefusal(); r != nil && r.GetReason() != plugin.Refusal_REASON_MISSING_ARG && !generic && !function {
		return nil, s.refuse(r)
	}

	ref := &Ref{ID: id, Alias: s.alias(id)}
	if v.GetId().GetIndex() != id.GetIndex() {
		ref.ID = v.GetId()
	}
	t := s.Model.Type(ref.ID)
	ref.Pos = t.GetPosition()

	// part resolves an element or a key, which a missing type argument
	// leaves unset.
	part := func(id *ir.ID) (*Ref, error) {
		if id == nil {
			return nil, s.refuse(v.GetRefusal())
		}
		return s.Resolve(id)
	}

	var err error
	switch v.GetForm() {
	case plugin.Form_FORM_EXTERN:
		ext := t.GetExtern()
		x := s.ExternOf(v.GetExtern())
		if !s.Externs || x == nil {
			return nil, Unsupported(ref.Pos, "%s is declared in another package, and foreign types are not generated yet", ext.GetName())
		}
		ref.Form, ref.Name, ref.Extern = Extern, ext.GetName(), x
	case plugin.Form_FORM_PARAM:
		ref.Form, ref.Name = Param, v.GetName()
	case plugin.Form_FORM_FUNCTION:
		ref.Form = Func
		for _, p := range t.GetFunc().GetParams() {
			pt, err := s.Resolve(p.GetType())
			if err != nil {
				return nil, err
			}
			ref.Params = append(ref.Params, FuncParam{Name: p.GetMeta().GetName(), Type: pt})
		}
		if res := t.GetFunc().GetResult(); res != nil {
			ref.Result, err = s.Resolve(res)
		}
	case plugin.Form_FORM_PRIMITIVE:
		ref.Form, ref.Name = Prim, v.GetName()
		if args := t.GetArgs(); len(args) == 1 {
			ref.Unit = s.analysis().GetTypes()[args[0].GetIndex()].GetDimensions()
		}
	case plugin.Form_FORM_LIST, plugin.Form_FORM_SET:
		ref.Form = List
		if v.GetForm() == plugin.Form_FORM_SET {
			ref.Form = Set
		}
		ref.Elem, err = part(v.GetElem())
	case plugin.Form_FORM_MAP:
		ref.Form = Map
		if ref.Key, err = part(v.GetKey()); err == nil {
			ref.Elem, err = part(v.GetElem())
		}
	case plugin.Form_FORM_OPTION, plugin.Form_FORM_NULLABLE:
		ref.Form = Option
		if v.GetForm() == plugin.Form_FORM_NULLABLE {
			ref.Form = Nullable
		}
		ref.Elem, err = part(v.GetElem())
	default:
		ref.Form, ref.Decl = Named, s.Model.Decl(v.GetDecl())
	}
	if err != nil {
		return nil, err
	}
	if s.Generics && (ref.Form == Named || ref.Form == Extern || ref.Form == Param) {
		for _, a := range t.GetArgs() {
			r, err := s.Resolve(a)
			if err != nil {
				return nil, err
			}
			ref.Args = append(ref.Args, r)
		}
	}
	// The analysis expands an element's alias, which the type as written
	// still names.
	if args := t.GetArgs(); ref.Key != nil && len(args) == 2 {
		ref.Key.Alias, ref.Elem.Alias = s.alias(args[0]), s.alias(args[1])
	} else if ref.Elem != nil && len(args) == 1 {
		ref.Elem.Alias = s.alias(args[0])
	}
	return ref, nil
}

// alias is the alias a type reference names, or nil.
func (s *Session) alias(id *ir.ID) *ir.Decl {
	if d := s.Model.Decl(s.Model.Type(id).GetCtor()); d.GetAlias() != nil {
		return d
	}
	return nil
}

// refuse words a refusal from the analysis as this target's warning.
func (s *Session) refuse(r *plugin.Refusal) error {
	pos, subject := r.GetPosition(), r.GetSubject()
	switch r.GetReason() {
	case plugin.Refusal_REASON_PARAM:
		return Unsupported(pos, "type parameter %s: generics are not generated yet", subject)
	case plugin.Refusal_REASON_UNIT:
		return Unsupported(pos, "a unit-typed field has no %s type yet", s.Lang)
	case plugin.Refusal_REASON_CLASS:
		return Unsupported(pos, "%s is a class, and a class is not a %s type", subject, s.Lang)
	case plugin.Refusal_REASON_UNIT_DECL:
		return Unsupported(pos, "%s is a unit, and units are not generated yet", subject)
	case plugin.Refusal_REASON_TYPE_ARGS:
		return Unsupported(pos, "%s is applied to type arguments, and generics are not generated yet", subject)
	case plugin.Refusal_REASON_MISSING_ARG:
		return Unsupported(pos, "%s is missing a type argument", subject)
	case plugin.Refusal_REASON_FUNCTION:
		return Lost(LossUnsupported, pos, "a function type has no %s type yet", s.Lang)
	default:
		return Unsupported(pos, "type %s did not resolve", subject)
	}
}

// Expand follows a newtype to what it wraps, for a target with no distinct
// type to give it. Any other reference is returned as it is.
func (s *Session) Expand(r *Ref) (*Ref, error) {
	seen := map[*ir.Decl]bool{}
	for r.Form == Named && r.Decl.GetNewtype() != nil {
		if seen[r.Decl] {
			return nil, Unsupported(r.Pos, "%s wraps itself", r.Decl.GetMeta().GetName())
		}
		seen[r.Decl] = true

		next, err := s.Resolve(r.Decl.GetNewtype().GetBase())
		if err != nil {
			return nil, err
		}
		r = next
	}
	return r, nil
}

// ExternOf is the extern id names, or nil when id is nil or out of range.
func (s *Session) ExternOf(id *ir.ID) *ir.Extern {
	if i := int(id.GetIndex()); id != nil && i >= 0 && i < len(s.Model.GetExterns()) {
		return s.Model.GetExterns()[i]
	}
	return nil
}
