package sema

import (
	"slices"
	"strings"
	"unicode"

	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/internal/wire"
	"github.com/unstoppablemango/tdl/ir"
)

// alternative is one member of a union, after aliases expand.
type alternative struct {
	id   *ir.ID       // its type, naming no alias itself
	at   *ast.TypeRef // where it was written
	key  string       // what the type names, see [lowerer.typeKey]
	name string       // the variant it becomes
}

// union lowers `A | B` to a reference to an enum synthesized for its set of
// alternatives: one variant per alternative, sorted by name, each holding
// the alternative in a field named value. A union is a set, so nested
// unions and aliases of unions flatten, duplicates collapse, and every
// spelling of one set shares the enum and its entry in the type table.
func (l *lowerer) union(t *ast.TypeRef) *ir.ID {
	var refs []*ast.TypeRef
	flatten(t.Union, &refs)
	// Lowered in the order of their spelling, so the type table does not
	// record the order a source wrote them in.
	slices.SortStableFunc(refs, func(a, b *ast.TypeRef) int {
		return strings.Compare(ast.PrintTypeRef(a), ast.PrintTypeRef(b))
	})

	var alts []alternative
	ok := true
	for _, ref := range refs {
		id := l.aliasTarget(ref)
		if id == nil {
			id = l.typeRef(ref)
		}
		ok = l.alternative(id, ref, &alts) && ok
	}
	if !ok {
		return &ir.ID{Index: ir.Unresolved}
	}
	if len(alts) < 2 {
		l.diags.add(t, "a union needs two alternatives, and every one here is %s", alts[0].id.GetName())
		return &ir.ID{Index: ir.Unresolved}
	}
	slices.SortFunc(alts, func(a, b alternative) int { return strings.Compare(a.name, b.name) })

	shapes := map[wire.Shape]alternative{}
	names, keys := make([]string, len(alts)), make([]string, len(alts))
	for i, a := range alts {
		names[i], keys[i] = a.name, a.key
		if i > 0 && a.name == alts[i-1].name {
			l.diags.add(a.at, "%s and %s would both be the variant %s", alts[i-1].id.GetName(), a.id.GetName(), a.name)
			ok = false
		}

		// A reader tells bare alternatives apart by JSON type alone. Tagged
		// ones carry a discriminant, so any number of them share a union,
		// but a map is an object as they are.
		shape := l.shape(a.id)
		class := shape
		if class == wire.Tagged {
			class = wire.Object
		}
		prev, dup := shapes[class]
		switch {
		case shape == wire.Unknown:
			continue
		case dup && (shape != wire.Tagged || l.shape(prev.id) != wire.Tagged):
			l.diags.add(a.at, "%s and %s are both %s in JSON, so a reader cannot tell them apart", prev.id.GetName(), a.id.GetName(), class)
			ok = false
		}
		shapes[class] = a
	}
	if !ok {
		return &ir.ID{Index: ir.Unresolved}
	}

	slices.Sort(keys)
	set, name := strings.Join(keys, "|"), strings.Join(names, "Or")
	id, seen := l.unions[set]
	if !seen {
		if b, declared := l.file.lookup(name); declared {
			l.diags.add(t, "this union would be named %s, which is declared at %s", name, b.pos)
			return &ir.ID{Index: ir.Unresolved}
		}
		if prev, taken := l.unionNames[name]; taken {
			l.diags.add(t, "this union would be named %s, as the union of other alternatives at %s is", name, prev)
			return &ir.ID{Index: ir.Unresolved}
		}
		id = l.synthesize(name, alts, t)
		l.unions[set], l.unionNames[name] = id, t.P
	}
	if l.cfg.unions != nil {
		*l.cfg.unions = append(*l.cfg.unions, UnionReference{Pos: t.P, End: t.E, Decl: id})
	}
	return l.intern(&ir.Type{Ctor: id, Wrote: ir.SyntacticForm_SYNTACTIC_FORM_UNION, Position: position(t)})
}

// synthesize appends the enum of a union first spelled at t, ordered after
// every declaration the file wrote.
func (l *lowerer) synthesize(name string, alts []alternative, t *ast.TypeRef) *ir.ID {
	enum := &ir.Enum{Union: true}
	for i, a := range alts {
		enum.Variants = append(enum.Variants, &ir.Variant{
			Meta: &ir.Meta{Name: a.name, Position: position(a.at), Order: int32(i)},
			Fields: []*ir.Field{{
				Meta: &ir.Meta{Name: "value", Position: position(a.at)},
				Type: a.id,
			}},
		})
	}

	id := &ir.ID{Index: int32(len(l.model.Decls)), Name: name}
	l.model.Decls = append(l.model.Decls, &ir.Decl{
		Meta: &ir.Meta{Name: name, Position: position(t), Order: int32(l.fileDecls + len(l.unions))},
		Node: &ir.Decl_Enumeration{Enumeration: enum},
	})
	return id
}

// flatten collects the alternatives of a union as written, through any
// parenthesized union among them.
func flatten(union []*ast.TypeRef, out *[]*ast.TypeRef) {
	for _, ref := range union {
		switch {
		case ref.Union != nil && !ref.Nullable:
			flatten(ref.Union, out)
		case ref.Paren != nil && !ref.Optional && !ref.Nullable:
			flatten([]*ast.TypeRef{ref.Paren}, out)
		default:
			*out = append(*out, ref)
		}
	}
}

// aliasTarget is the target of the parameterless alias ref names, or nil.
// An alternative naming an alias is the alias's target, so the reference
// to the alias never enters the type table.
func (l *lowerer) aliasTarget(ref *ast.TypeRef) *ir.ID {
	if ref.N == "" || ref.Qualifier != "" || len(ref.Args) > 0 || ref.Optional || ref.Nullable {
		return nil
	}
	b, ok := l.scope.lookup(ref.N)
	if !ok || b.kind != bindDecl {
		return nil
	}
	src, ok := l.sources[b.id.GetIndex()].(*ast.AliasDecl)
	if !ok || len(src.Params) > 0 {
		return nil
	}
	l.lowerDecl(b.id, src)
	target := l.model.Decl(b.id).GetAlias().GetTarget()
	if target != nil {
		l.record(ref.P, ref.N, b, true)
	}
	return target
}

func (l *lowerer) alternative(id *ir.ID, at *ast.TypeRef, alts *[]alternative) bool {
	l.lowerAliases(id)
	id = l.expanded(id)
	t := l.model.Type(id)
	decl := l.model.Decl(t.GetCtor())

	switch {
	case decl.GetEnumeration().GetUnion():
		for _, v := range decl.GetEnumeration().GetVariants() {
			l.alternative(v.GetFields()[0].GetType(), at, alts)
		}
		return true
	case t.GetFunc() != nil:
		l.diags.add(at, "a function type is not a union alternative")
		return false
	case decl.GetClass() != nil:
		return false // checkTypePositions reports it
	case decl.GetUnit() != nil:
		l.diags.add(at, "%s is a unit, not a type", decl.GetMeta().GetName())
		return false
	case l.mentionsParam(id):
		l.diags.add(at, "a union takes no type parameter as an alternative")
		return false
	case l.isPrelude(t.GetCtor(), preludeOption) || l.isPrelude(t.GetCtor(), preludeNullable):
		l.diags.add(at, "an alternative is neither optional nor nullable; wrap the whole union, as in (A | B)?")
		return false
	}

	key, ok := l.typeKey(id)
	if !ok {
		return false // a name that did not resolve, already reported
	}
	if !slices.ContainsFunc(*alts, func(a alternative) bool { return a.key == key }) {
		*alts = append(*alts, alternative{id: id, at: at, key: key, name: l.variantName(id)})
	}
	return true
}

// isPrelude reports whether id is the prelude's declaration of name.
func (l *lowerer) isPrelude(id *ir.ID, name string) bool {
	return id.Resolved() && int(id.GetIndex()) < l.preludeDecls && id.GetName() == name
}

// isUnion reports whether a type is a union, directly or through aliases.
func (l *lowerer) isUnion(id *ir.ID) bool {
	l.lowerAliases(id)
	return l.model.Decl(l.model.Type(l.expanded(id)).GetCtor()).GetEnumeration().GetUnion()
}

// lowerAliases lowers every alias a type mentions that the file declares
// further down, so the type can be compared by what it names.
func (l *lowerer) lowerAliases(id *ir.ID) {
	t := l.model.Type(id)
	if ctor := t.GetCtor(); ctor.Resolved() {
		if src, ok := l.sources[ctor.GetIndex()].(*ast.AliasDecl); ok {
			l.lowerDecl(ctor, src)
			l.lowerAliases(l.model.Decl(ctor).GetAlias().GetTarget())
		}
	}
	for _, arg := range t.GetArgs() {
		l.lowerAliases(arg)
	}
}

// expanded follows aliases without parameters to the type they name, as
// [lowerer.expandAlias] does, keeping the ID.
func (l *lowerer) expanded(id *ir.ID) *ir.ID {
	for range searchDepth {
		t := l.model.Type(id)
		alias := l.model.Decl(t.GetCtor()).GetAlias()
		if alias == nil || len(alias.GetParams()) > 0 || len(t.GetArgs()) > 0 {
			break
		}
		id = alias.GetTarget()
	}
	return id
}

// variantName names a variant for its alternative: a declaration or a
// primitive by its name, capitalized, and an applied type by its arguments'
// names before its own, so `[Item]` is ItemList and `{string -> int}` is
// StringIntMap.
func (l *lowerer) variantName(id *ir.ID) string {
	t := l.model.Type(l.expanded(id))
	var b strings.Builder
	for _, arg := range t.GetArgs() {
		b.WriteString(l.variantName(arg))
	}

	name := t.GetCtor().GetName()
	switch {
	case t.GetExtern() != nil:
		name = l.model.GetExterns()[t.GetExtern().GetIndex()].GetName()
	case t.GetUnit() != nil:
		name = t.GetUnit().GetName()
	}
	upper := true
	for _, r := range name {
		// A unit is spelled with operators, which no name holds.
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			continue
		}
		if upper {
			r, upper = unicode.ToUpper(r), false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// shape is the JSON shape of an alternative. A declaration in another
// package is read from its dependency, lowered on demand.
func (l *lowerer) shape(id *ir.ID) wire.Shape {
	t := l.model.Type(id)
	if t.GetExtern() == nil {
		return wire.Of(l.model, id)
	}
	if !l.cfg.checkDeps {
		return wire.Unknown
	}
	ext := l.model.GetExterns()[t.GetExtern().GetIndex()]
	dep := l.dependency(ext.GetPackage())
	if dep == nil {
		return wire.Unknown
	}
	b, ok := dep.file.names[ext.GetName()]
	if !ok || b.kind != bindDecl {
		return wire.Unknown
	}
	return wire.OfDecl(dep.model, dep.model.Decl(b.id))
}
