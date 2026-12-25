package salesforce

import (
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/backend/internal/reverse"
	"github.com/unstoppablemango/tdl/backend/salesforce/internal/apex"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/lex"
	"github.com/unstoppablemango/tdl/plugin"
)

// primitives maps an Apex type, lower-cased since Apex ignores case, to
// the TDL primitive it reads as.
var primitives = map[string]string{
	"string":   "string",
	"integer":  "int32",
	"long":     "int64",
	"double":   "float64",
	"decimal":  "decimal",
	"boolean":  "bool",
	"blob":     "bytes",
	"datetime": "instant",
	"date":     "date",
}

// class is a class or enum of a parsed class file and the declaration it
// reads as. An inner type's scope is its outer class's, so a type it
// names resolves among the outer class's inner types first.
type class struct {
	file  *plugin.File
	src   *apex.File
	name  string
	scope string
	at    antlr.ParserRuleContext
	enum  apex.IEnumDeclarationContext
	body  *classBody // nil for an enum
	sum   bool
}

// classBody is what a class body declares.
type classBody struct {
	fields  []field
	other   []apex.IClassBodyDeclarationContext
	inner   []apex.IClassBodyDeclarationContext
	classes map[string]apex.IClassDeclarationContext
	enums   map[string]apex.IEnumDeclarationContext
}

// field is one variable a field declaration declares, or an auto
// property.
type field struct {
	decl apex.IClassBodyDeclarationContext
	typ  apex.ITypeRefContext
	id   apex.IIdContext
	init bool
	// accessors is set on an auto property whose accessors are not a
	// plain get and set, which regenerates as a field without them.
	accessors bool
}

// parseClasses parses each class file and names the declarations it reads
// as, so a member naming one resolves whatever order the files come in. A
// type in a shape generating does not write warns and is not named, so a
// member naming it is skipped.
func (r *reader) parseClasses() error {
	names := map[string]bool{}
	for _, f := range r.classFiles {
		src, err := apex.Parse(string(f.GetContent()))
		if e, ok := errors.AsType[*apex.SyntaxError](err); ok {
			return reverse.Failf(&ir.Position{Filename: f.GetPath(), Line: int32(e.Line), Column: int32(e.Column)},
				"%s is not an Apex class: %s", f.GetPath(), e.Msg)
		} else if err != nil {
			return err
		}
		decl := src.Unit.TypeDeclaration()
		c := r.parseType(names, &class{file: f, src: src, at: decl}, f.GetPath(), decl.AllModifier(), decl.ClassDeclaration(), decl.EnumDeclaration())
		if c == nil || c.body == nil || c.sum {
			continue
		}
		for _, d := range c.body.inner {
			m := d.MemberDeclaration()
			var id string
			if m.ClassDeclaration() != nil {
				id = m.ClassDeclaration().Id().GetText()
			} else {
				id = m.EnumDeclaration().Id().GetText()
			}
			inner := &class{file: f, src: src, at: d, scope: c.scope}
			if inner = r.parseType(names, inner, c.name+"."+id, d.AllModifier(), m.ClassDeclaration(), m.EnumDeclaration()); inner != nil {
				r.Respell(emit.LossName, ctxPos(f, d), "%s.%s regenerates as a class of its own, %s", c.name, id, inner.name)
			} else if key := c.scope + strings.ToLower(id); r.classes[key] == nil {
				// A bare name in the outer class still names the inner
				// type skipped, not a top-level one.
				r.classes[key] = nil
			}
		}
	}
	return nil
}

// parseType names the declaration a class or an enum reads as, or warns
// and returns nil when it reads as none. what names it in a warning.
func (r *reader) parseType(names map[string]bool, c *class, what string, mods []apex.IModifierContext, cls apex.IClassDeclarationContext, enum apex.IEnumDeclarationContext) *class {
	pos := ctxPos(c.file, c.at)
	var id apex.IIdContext
	switch {
	case enum != nil:
		id, c.enum = enum.Id(), enum
		if vs := constants(enum); slices.ContainsFunc(vs, isKeyword) {
			r.Warn(emit.LossUnsupported, pos, "%s has a value, %s, that is a TDL keyword, so it is not read", what, vs[slices.IndexFunc(vs, isKeyword)])
			return nil
		}
	case cls == nil:
		r.Warn(emit.LossUnsupported, pos, "%s is an interface, which is not read", what)
		return nil
	case cls.EXTENDS() != nil || cls.IMPLEMENTS() != nil:
		r.Warn(emit.LossUnsupported, pos, "%s extends or implements a type, so it is not read", what)
		return nil
	case slices.ContainsFunc(mods, func(m apex.IModifierContext) bool { return m.ABSTRACT() != nil || m.VIRTUAL() != nil }):
		r.Warn(emit.LossUnsupported, pos, "%s is abstract or virtual, so it is not read", what)
		return nil
	default:
		id, c.body = cls.Id(), body(cls.ClassBody())
		c.sum = c.scope == "" && c.body.sum()
	}
	api := id.GetText()
	key := c.scope + strings.ToLower(api)
	if c.scope == "" {
		c.scope = key + "."
	}
	c.name = emit.Pascal(api)
	if r.taken(c.name) {
		r.Directive(c.name+"Class", "name", reverse.StrLit(api))
		c.name += "Class"
	}
	if have, ok := r.enums[c.name]; ok && (c.body != nil || !slices.Equal(have, constants(enum))) {
		r.Warn(emit.LossUnsupported, pos, "%s reads as %s, which a picklist declares with other values, so it is not read", what, c.name)
		return nil
	}
	if r.taken(c.name) || preludeNames()[c.name] || names[c.name] || r.classes[key] != nil {
		r.Warn(emit.LossUnsupported, pos, "%s reads as %s, which another declaration has, so it is not read", what, c.name)
		return nil
	}
	names[c.name] = true
	r.classes[key] = c
	r.order = append(r.order, c)
	return c
}

// body sorts what a class body declares.
func body(b apex.IClassBodyContext) *classBody {
	out := &classBody{classes: map[string]apex.IClassDeclarationContext{}, enums: map[string]apex.IEnumDeclarationContext{}}
	for _, d := range b.AllClassBodyDeclaration() {
		m := d.MemberDeclaration()
		switch {
		case d.SEMI() != nil:
		case m == nil || static(d):
			out.other = append(out.other, d)
		case m.FieldDeclaration() != nil:
			f := m.FieldDeclaration()
			for _, v := range f.VariableDeclarators().AllVariableDeclarator() {
				out.fields = append(out.fields, field{decl: d, typ: f.TypeRef(), id: v.Id(), init: v.ASSIGN() != nil})
			}
		case m.PropertyDeclaration() != nil:
			p := m.PropertyDeclaration()
			if auto, plain := accessors(p); auto {
				out.fields = append(out.fields, field{decl: d, typ: p.TypeRef(), id: p.Id(), accessors: !plain})
			} else {
				out.other = append(out.other, d)
			}
		case m.ClassDeclaration() != nil:
			out.inner = append(out.inner, d)
			out.classes[strings.ToLower(m.ClassDeclaration().Id().GetText())] = m.ClassDeclaration()
		case m.EnumDeclaration() != nil:
			out.inner = append(out.inner, d)
			out.enums[strings.ToLower(m.EnumDeclaration().Id().GetText())] = m.EnumDeclaration()
		default:
			out.other = append(out.other, d)
		}
	}
	return out
}

func static(d apex.IClassBodyDeclarationContext) bool {
	return d.STATIC() != nil || slices.ContainsFunc(d.AllModifier(), func(m apex.IModifierContext) bool { return m.STATIC() != nil })
}

// accessors reports whether a property's accessors have no bodies, and
// whether they are a plain get and set.
func accessors(p apex.IPropertyDeclarationContext) (auto, plain bool) {
	var got []string
	for _, b := range p.AllPropertyBlock() {
		switch g, s := b.Getter(), b.Setter(); {
		case g != nil && g.Block() == nil:
			got = append(got, "get")
		case s != nil && s.Block() == nil:
			got = append(got, "set")
		default:
			return false, false
		}
		if len(b.AllModifier()) > 0 {
			got = append(got, "modifier")
		}
	}
	slices.Sort(got)
	return true, slices.Equal(got, []string{"get", "set"})
}

// member describes a member that is not read.
func member(d apex.IClassBodyDeclarationContext) string {
	m := d.MemberDeclaration()
	kind := "a "
	if static(d) {
		kind = "a static "
	}
	switch {
	case m == nil && static(d):
		return "a static initializer"
	case m == nil:
		return "an initializer"
	case m.MethodDeclaration() != nil:
		return kind + "method " + m.MethodDeclaration().Id().GetText()
	case m.ConstructorDeclaration() != nil:
		return "a constructor"
	case m.PropertyDeclaration() != nil:
		return kind + "property " + m.PropertyDeclaration().Id().GetText()
	case m.FieldDeclaration() != nil:
		var ids []string
		for _, v := range m.FieldDeclaration().VariableDeclarators().AllVariableDeclarator() {
			ids = append(ids, v.Id().GetText())
		}
		return kind + "field " + strings.Join(ids, ", ")
	case m.InterfaceDeclaration() != nil:
		return "an interface, " + m.InterfaceDeclaration().Id().GetText()
	}
	return fmt.Sprintf("%q", d.GetText())
}

func (b *classBody) sum() bool {
	kind, ok := b.enums["kind"]
	if len(b.enums) != 1 || !ok || kind.EnumConstants() == nil || len(b.other) > 0 {
		return false
	}
	members := map[string]string{}
	for _, f := range b.fields {
		members[strings.ToLower(f.id.GetText())] = strings.ToLower(f.typ.GetText())
	}
	if members["kind"] != "kind" {
		return false
	}
	used := 1
	for _, id := range kind.EnumConstants().AllId() {
		cls := emit.Pascal(id.GetText())
		if inner, ok := b.classes[strings.ToLower(cls)]; ok {
			nested := body(inner.ClassBody())
			if members[strings.ToLower(emit.Camel(cls))] != strings.ToLower(cls) || len(nested.classes)+len(nested.enums) > 0 {
				return false
			}
			used++
		}
	}
	return used == len(b.fields) && used-1 == len(b.classes)
}

// constants are an enum's values.
func constants(e apex.IEnumDeclarationContext) []string {
	var out []string
	if c := e.EnumConstants(); c != nil {
		for _, id := range c.AllId() {
			out = append(out, id.GetText())
		}
	}
	return out
}

// readClasses reads each class named into a value or an enum.
func (r *reader) readClasses() {
	for _, c := range r.order {
		switch {
		case c.body == nil:
			r.enum(c)
		case c.sum:
			kind := c.body.enums["kind"]
			enum := &ast.EnumDecl{DeclHead: r.head(c, c.name, c.at)}
			for _, id := range kind.EnumConstants().AllId() {
				v := &ast.Variant{DeclHead: r.head(c, id.GetText(), id)}
				if inner, ok := c.body.classes[strings.ToLower(emit.Pascal(v.N))]; ok {
					v.Fields = r.members(c, c.name+"."+v.N, body(inner.ClassBody()))
				}
				enum.Variants = append(enum.Variants, v)
			}
			r.decls = append(r.decls, enum)
		default:
			r.decls = append(r.decls, &ast.StructDecl{DeclHead: r.head(c, c.name, c.at), Keyword: "type", Members: fieldMembers(r.members(c, c.name, c.body))})
			if c.body.invocable() {
				r.Directive(c.name, "invocable")
			}
		}
	}
}

func fieldMembers(fields []*ast.Field) []ast.Member {
	out := make([]ast.Member, len(fields))
	for i, f := range fields {
		out[i] = f
	}
	return out
}

// enum reads an Apex enum. One a picklist has read with the same values
// is the same enum, and only takes the class's docs.
func (r *reader) enum(c *class) {
	enum := &ast.EnumDecl{DeclHead: r.head(c, c.name, c.at)}
	if consts := c.enum.EnumConstants(); consts != nil {
		for _, id := range consts.AllId() {
			enum.Variants = append(enum.Variants, &ast.Variant{DeclHead: r.head(c, id.GetText(), id)})
		}
	}
	for _, d := range r.decls {
		if have, ok := d.(*ast.EnumDecl); ok && have.N == c.name && r.enums[c.name] != nil {
			have.Doc, have.DocP, have.Dep = enum.Doc, enum.DocP, enum.Dep
			for i, v := range have.Variants {
				v.Doc, v.DocP, v.Dep = enum.Variants[i].Doc, enum.Variants[i].DocP, enum.Variants[i].Dep
			}
			return
		}
	}
	r.decls = append(r.decls, enum)
}

// members reads a body's fields, each as T, warning about every other
// member. An @InvocableVariable member is T only when it is required, and
// its label and description stand for a label directive and a doc comment.
// owner is the path a directive on a member starts with.
func (r *reader) members(c *class, owner string, b *classBody) []*ast.Field {
	for _, d := range b.other {
		r.Warn(emit.LossUnsupported, ctxPos(c.file, d), "%s has %s, which is not read", c.name, member(d))
	}
	var out []*ast.Field
	for _, f := range b.fields {
		name := f.id.GetText()
		pos := ctxPos(c.file, f.id)
		if isKeyword(name) {
			r.Warn(emit.LossUnsupported, pos, "%s.%s is a TDL keyword, so it is not read", c.name, name)
			continue
		}
		if f.init {
			r.Warn(emit.LossDefault, pos, "%s.%s has an initializer, which is not read", c.name, name)
		}
		if f.accessors {
			r.Warn(emit.LossUnsupported, pos, "%s.%s's accessors are not read, and it regenerates as a public field", c.name, name)
		}
		typ := r.apexType(c, f.typ, pos)
		if typ == nil {
			continue
		}
		if to := r.valueClass(c, f.typ); to != nil && r.reaches(to, c, map[*class]bool{}) {
			typ.Optional = true
		}
		head := r.head(c, name, f.decl)
		head.P = astPos(pos)
		switch params := invocableVariable(f.decl); {
		case params != nil:
			typ.Optional = typ.Optional || params["required"] != "true"
			if lbl, ok := params["label"]; ok && lbl != label(name) {
				r.Directive(owner+"."+name, "label", reverse.StrLit(lbl))
			}
			if desc := params["description"]; desc != "" && c.src.Doc(f.decl) == "" {
				head.Doc = strings.Split(desc, "\n")
				head.DocP = make([]ast.Position, len(head.Doc))
			}
		case b.invocable():
			r.Respell(emit.LossUnsupported, pos, "%s.%s has no @InvocableVariable, and regenerates with one", c.name, name)
		}
		out = append(out, &ast.Field{DeclHead: head, Type: typ})
	}
	return out
}

// invocableVariable is the parameters of the @InvocableVariable on d, by
// lower-cased name, each a string's text or a literal as written, or nil
// when d has none.
func invocableVariable(d apex.IClassBodyDeclarationContext) map[string]string {
	for _, m := range d.AllModifier() {
		a := m.Annotation()
		if a == nil || !strings.EqualFold(a.Id().GetText(), "InvocableVariable") {
			continue
		}
		params := map[string]string{}
		if pairs := a.ElementValuePairs(); pairs != nil {
			for _, p := range pairs.AllElementValuePair() {
				lit := p.ElementValue().Literal()
				v := lit.GetText()
				if lit.BooleanLiteral() != nil {
					v = strings.ToLower(v)
				} else if lit.StringLiteral() != nil {
					v = apexUnquote(lit.GetText())
				}
				params[strings.ToLower(p.Id().GetText())] = v
			}
		}
		return params
	}
	return nil
}

// invocable reports whether a body has an @InvocableVariable member.
func (b *classBody) invocable() bool {
	return slices.ContainsFunc(b.fields, func(f field) bool { return invocableVariable(f.decl) != nil })
}

// escapes are the characters Apex's one-letter escapes stand for.
var escapes = map[byte]rune{'n': '\n', 'r': '\r', 't': '\t', 'b': '\b', 'f': '\f'}

// apexUnquote is the text of an Apex string literal.
func apexUnquote(s string) string {
	var b strings.Builder
	for i := 1; i < len(s)-1; i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		i++
		if r, ok := escapes[s[i]]; ok {
			b.WriteRune(r)
		} else if n, err := strconv.ParseUint(s[i+1:min(i+5, len(s)-1)], 16, 16); s[i] == 'u' && err == nil && i+5 <= len(s)-1 {
			b.WriteRune(rune(n))
			i += 4
		} else {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func isKeyword(name string) bool {
	_, keyword := lex.Lookup(name)
	return keyword
}

// lookup is the class or enum t names from within c, or nil when t names
// none read: Outer.Inner, or a bare name, which names one of the outer
// class's inner types first.
func (r *reader) lookup(c *class, t apex.ITypeRefContext) *class {
	if t.ArraySubscripts().GetText() != "" {
		return nil
	}
	var parts []string
	for _, n := range t.AllTypeName() {
		if n.Id() == nil || n.TypeArguments() != nil {
			return nil
		}
		parts = append(parts, strings.ToLower(n.Id().GetText()))
	}
	key := strings.Join(parts, ".")
	if inner, ok := r.classes[c.scope+key]; len(parts) == 1 && ok {
		return inner
	}
	return r.classes[key]
}

// valueClass is the class t names when t is that class alone, not held
// in a collection.
func (r *reader) valueClass(c *class, t apex.ITypeRefContext) *class {
	if to := r.lookup(c, t); to != nil && to.body != nil {
		return to
	}
	return nil
}

// reaches is whether from holds to through fields naming a class alone,
// leaving out those members skips. A field closing such a cycle reads as
// T?, since a value holding itself has no finite value.
func (r *reader) reaches(from, to *class, seen map[*class]bool) bool {
	if from == to {
		return true
	}
	if seen[from] {
		return false
	}
	seen[from] = true
	for _, f := range from.body.fields {
		if next := r.valueClass(from, f.typ); next != nil && !isKeyword(f.id.GetText()) && r.reaches(next, to, seen) {
			return true
		}
	}
	return false
}

// apexType is the type an Apex type reads as, or nil, having warned, when
// it has none.
func (r *reader) apexType(c *class, t apex.ITypeRefContext, pos *ir.Position) *ast.TypeRef {
	if to := r.lookup(c, t); to != nil {
		return &ast.TypeRef{N: to.name}
	}
	names := t.AllTypeName()
	if len(names) != 1 || t.ArraySubscripts().GetText() != "" {
		r.Warn(emit.LossUnsupported, pos, "%s's type %s is not one generating writes, so the member is not read", c.name, t.GetText())
		return nil
	}
	n := names[0]
	var args []apex.ITypeRefContext
	if a := n.TypeArguments(); a != nil {
		args = a.TypeList().AllTypeRef()
	}
	elems := make([]*ast.TypeRef, len(args))
	for i, a := range args {
		if elems[i] = r.apexType(c, a, pos); elems[i] == nil {
			return nil
		}
	}
	switch {
	case n.LIST() != nil && len(elems) == 1:
		return &ast.TypeRef{List: elems[0]}
	case n.SET() != nil && len(elems) == 1:
		return &ast.TypeRef{Set: elems[0]}
	case n.MAP() != nil && len(elems) == 2:
		return &ast.TypeRef{MapKey: elems[0], MapValue: elems[1]}
	case n.Id() != nil && len(elems) == 0:
		id := strings.ToLower(n.Id().GetText())
		if p, ok := primitives[id]; ok {
			return &ast.TypeRef{N: p}
		}
		if e, ok := r.entities[id]; ok {
			return &ast.TypeRef{N: e}
		}
	}
	r.Warn(emit.LossUnsupported, pos, "%s's type %s is a standard type or one not imported, so the member is not read", c.name, t.GetText())
	return nil
}

// head is a declaration's head from the ApexDoc before ctx, whose
// @deprecated tag is its deprecation.
func (r *reader) head(c *class, name string, ctx antlr.ParserRuleContext) ast.DeclHead {
	h := ast.DeclHead{N: name, P: astPos(ctxPos(c.file, ctx))}
	doc := c.src.Doc(ctx)
	if doc == "" {
		return h
	}
	lines := apex.DocLines(doc)
	if i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, tagPrefix) }); i >= 0 && r.Annotated {
		r.note(name, strings.TrimPrefix(lines[i], tagPrefix))
		lines = slices.Delete(lines, i, i+1)
	}
	if i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "@deprecated") }); i >= 0 {
		reason := strings.Join(append([]string{strings.TrimPrefix(lines[i], "@deprecated")}, lines[i+1:]...), "\n")
		h.Dep = &ast.Deprecation{Reason: strings.TrimSpace(reason)}
		for lines = lines[:i]; len(lines) > 0 && lines[len(lines)-1] == ""; {
			lines = lines[:len(lines)-1]
		}
	}
	if len(lines) > 0 {
		h.Doc, h.DocP = lines, make([]ast.Position, len(lines))
	}
	return h
}

// apiVersion writes the apiVersion directive the class metadata agrees on,
// or the highest when it does not, with one warning.
func (r *reader) apiVersion() {
	var versions []string
	nums := map[string]float64{}
	for _, f := range r.classMeta {
		var meta classMeta
		if xml.Unmarshal(f.GetContent(), &meta) != nil {
			continue
		}
		n, err := strconv.ParseFloat(meta.APIVersion, 64)
		if err != nil {
			r.Warn(emit.LossUnsupported, filePos(f), "%s names no API version, so it is not read", f.GetPath())
			continue
		}
		versions, nums[meta.APIVersion] = append(versions, meta.APIVersion), n
	}
	if len(versions) == 0 {
		return
	}
	highest := slices.MaxFunc(versions, func(a, b string) int { return cmp.Compare(nums[a], nums[b]) })
	if slices.ContainsFunc(versions, func(v string) bool { return nums[v] != nums[highest] }) {
		r.Warn(emit.LossUnsupported, filePos(r.classMeta[0]), "the classes name API versions %s, and read as the highest, %s",
			strings.Join(slices.Compact(slices.Sorted(slices.Values(versions))), ", "), highest)
	}
	if highest != defaultAPIVersion {
		r.Directive("", "apiVersion", reverse.StrLit(highest))
	}
}

// ctxPos is where ctx starts in f.
func ctxPos(f *plugin.File, ctx antlr.ParserRuleContext) *ir.Position {
	t := ctx.GetStart()
	return &ir.Position{Filename: f.GetPath(), Line: int32(t.GetLine()), Column: int32(t.GetColumn() + 1)}
}
