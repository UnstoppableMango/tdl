package salesforce

import (
	"cmp"
	"encoding/xml"
	"errors"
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

// class is a parsed class file and the declaration it reads as.
type class struct {
	file *plugin.File
	src  *apex.File
	name string
	body *classBody // nil for an enum
}

// classBody is what a class body declares.
type classBody struct {
	fields  []field
	other   []apex.IClassBodyDeclarationContext
	classes map[string]apex.IClassDeclarationContext
	enums   map[string]apex.IEnumDeclarationContext
}

// field is one variable a field declaration declares.
type field struct {
	decl apex.IClassBodyDeclarationContext
	typ  apex.ITypeRefContext
	v    apex.IVariableDeclaratorContext
}

// parseClasses parses each class file and names the declaration it reads
// as, so a member naming it resolves whatever order the files come in. A
// class in a shape generating does not write warns and is not named, so a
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
		c := &class{file: f, src: src}
		var id apex.IIdContext
		switch cls := decl.ClassDeclaration(); {
		case decl.EnumDeclaration() != nil:
			id = decl.EnumDeclaration().Id()
			if vs := constants(decl.EnumDeclaration()); slices.ContainsFunc(vs, isKeyword) {
				r.Warn(emit.LossUnsupported, ctxPos(f, decl), "%s has a value, %s, that is a TDL keyword, so it is not read", f.GetPath(), vs[slices.IndexFunc(vs, isKeyword)])
				continue
			}
		case cls == nil:
			r.Warn(emit.LossUnsupported, ctxPos(f, decl), "%s is an interface, which is not read", f.GetPath())
			continue
		case cls.EXTENDS() != nil || cls.IMPLEMENTS() != nil:
			r.Warn(emit.LossUnsupported, ctxPos(f, decl), "%s extends or implements a type, so it is not read", f.GetPath())
			continue
		default:
			id, c.body = cls.Id(), body(cls.ClassBody())
			if len(c.body.classes)+len(c.body.enums) > 0 && !c.body.sum() {
				r.Warn(emit.LossUnsupported, ctxPos(f, decl), "%s holds inner types in a shape generating does not write, so it is not read", f.GetPath())
				continue
			}
		}
		api := id.GetText()
		c.name = emit.Pascal(api)
		if r.taken(c.name) {
			r.Directive(c.name+"Class", "name", reverse.StrLit(api))
			c.name += "Class"
		}
		if have, ok := r.enums[c.name]; ok && (c.body != nil || !slices.Equal(have, constants(decl.EnumDeclaration()))) {
			r.Warn(emit.LossUnsupported, ctxPos(f, decl), "%s reads as %s, which a picklist declares with other values, so it is not read", f.GetPath(), c.name)
			continue
		}
		if r.taken(c.name) || preludeNames()[c.name] || names[c.name] || r.classes[strings.ToLower(api)] != nil {
			r.Warn(emit.LossUnsupported, ctxPos(f, decl), "%s reads as %s, which another declaration has, so it is not read", f.GetPath(), c.name)
			continue
		}
		names[c.name] = true
		r.classes[strings.ToLower(api)] = c
		r.order = append(r.order, c)
	}
	return nil
}

// body sorts what a class body declares.
func body(b apex.IClassBodyContext) *classBody {
	out := &classBody{classes: map[string]apex.IClassDeclarationContext{}, enums: map[string]apex.IEnumDeclarationContext{}}
	for _, d := range b.AllClassBodyDeclaration() {
		m := d.MemberDeclaration()
		static := d.STATIC() != nil || slices.ContainsFunc(d.AllModifier(), func(m apex.IModifierContext) bool { return m.STATIC() != nil })
		switch {
		case m == nil || static:
			out.other = append(out.other, d)
		case m.FieldDeclaration() != nil:
			f := m.FieldDeclaration()
			for _, v := range f.VariableDeclarators().AllVariableDeclarator() {
				out.fields = append(out.fields, field{d, f.TypeRef(), v})
			}
		case m.ClassDeclaration() != nil:
			out.classes[strings.ToLower(m.ClassDeclaration().Id().GetText())] = m.ClassDeclaration()
		case m.EnumDeclaration() != nil:
			out.enums[strings.ToLower(m.EnumDeclaration().Id().GetText())] = m.EnumDeclaration()
		default:
			out.other = append(out.other, d)
		}
	}
	return out
}

// sum reports whether a class body has the shape generating writes for a
// fielded enum: a Kind enum, a kind member, and an inner class and member
// per variant with fields, and nothing else.
func (b *classBody) sum() bool {
	kind, ok := b.enums["kind"]
	if len(b.enums) != 1 || !ok || kind.EnumConstants() == nil || len(b.other) > 0 {
		return false
	}
	members := map[string]string{}
	for _, f := range b.fields {
		members[strings.ToLower(f.v.Id().GetText())] = strings.ToLower(f.typ.GetText())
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
		decl := c.src.Unit.TypeDeclaration()
		switch {
		case c.body == nil:
			r.enum(c, decl.EnumDeclaration(), decl)
		case len(c.body.enums) > 0:
			kind := c.body.enums["kind"]
			enum := &ast.EnumDecl{DeclHead: r.head(c, c.name, decl)}
			for _, id := range kind.EnumConstants().AllId() {
				v := &ast.Variant{DeclHead: r.head(c, id.GetText(), id)}
				if inner, ok := c.body.classes[strings.ToLower(emit.Pascal(v.N))]; ok {
					v.Fields = r.members(c, c.name+"."+v.N, body(inner.ClassBody()))
				}
				enum.Variants = append(enum.Variants, v)
			}
			r.decls = append(r.decls, enum)
		default:
			r.decls = append(r.decls, &ast.StructDecl{DeclHead: r.head(c, c.name, decl), Keyword: "type", Members: fieldMembers(r.members(c, c.name, c.body))})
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
func (r *reader) enum(c *class, e apex.IEnumDeclarationContext, decl antlr.ParserRuleContext) {
	enum := &ast.EnumDecl{DeclHead: r.head(c, c.name, decl)}
	if consts := e.EnumConstants(); consts != nil {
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
		r.Warn(emit.LossUnsupported, ctxPos(c.file, d), "%s has a member that is not a field, %q, which is not read", c.file.GetPath(), d.GetText())
	}
	var out []*ast.Field
	for _, f := range b.fields {
		name := f.v.Id().GetText()
		pos := ctxPos(c.file, f.v)
		if isKeyword(name) {
			r.Warn(emit.LossUnsupported, pos, "%s.%s is a TDL keyword, so it is not read", c.name, name)
			continue
		}
		if f.v.ASSIGN() != nil {
			r.Warn(emit.LossDefault, pos, "%s.%s has an initializer, which is not read", c.name, name)
		}
		typ := r.apexType(c, f.typ, pos)
		if typ == nil {
			continue
		}
		if to := r.valueClass(f.typ); to != nil && r.reaches(to, c, map[*class]bool{}) {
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

// valueClass is the class t names when t is that class alone, not held
// in a collection.
func (r *reader) valueClass(t apex.ITypeRefContext) *class {
	if names := t.AllTypeName(); len(names) == 1 && t.ArraySubscripts().GetText() == "" && names[0].Id() != nil && names[0].TypeArguments() == nil {
		if c := r.classes[strings.ToLower(names[0].Id().GetText())]; c != nil && c.body != nil {
			return c
		}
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
		if next := r.valueClass(f.typ); next != nil && !isKeyword(f.v.Id().GetText()) && r.reaches(next, to, seen) {
			return true
		}
	}
	return false
}

// apexType is the type an Apex type reads as, or nil, having warned, when
// it has none.
func (r *reader) apexType(c *class, t apex.ITypeRefContext, pos *ir.Position) *ast.TypeRef {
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
		if cls, ok := r.classes[id]; ok {
			return &ast.TypeRef{N: cls.name}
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
