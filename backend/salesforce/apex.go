package salesforce

import (
	"cmp"
	"encoding/xml"
	"fmt"
	"path"
	"strings"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// apexTypes maps a TDL primitive to its Apex type. A UUID and a duration
// are Strings.
var apexTypes = map[string]string{
	"string":   "String",
	"int":      "Long",
	"int32":    "Integer",
	"int64":    "Long",
	"uint32":   "Long",
	"uint64":   "Decimal",
	"float32":  "Double",
	"float64":  "Double",
	"bool":     "Boolean",
	"bytes":    "Blob",
	"decimal":  "Decimal",
	"uuid":     "String",
	"instant":  "Datetime",
	"date":     "Date",
	"duration": "String",
}

// reserved is the words Apex refuses as an identifier, lower case since
// Apex ignores case.
var reserved = map[string]bool{}

// standard is the org types a model is likely to name too, which an Apex
// class of the same name would shadow.
var standard = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`
		abstract activate and any array as asc autonomous begin bigdecimal blob
		boolean break bulk by byte case cast catch char class collect commit
		const continue currency date datetime decimal default delete desc do
		double else end enum exception exit export extends false final finally
		float for from global goto group having hint if implements import in
		inner insert instanceof int integer interface into join like limit list
		long loop map merge new not null nulls number object of on or outer
		override package parallel pragma private protected public retrieve
		return returning rollback savepoint search select set short sort stat
		static string super switch synchronized system testmethod then this
		throw time transaction trigger true try type undelete update upsert
		using virtual webservice when where while`) {
		reserved[w] = true
	}
	for _, w := range strings.Fields(`
		Account Asset Campaign Case Contact Contract Database Event Id JSON
		Lead Limits Math Opportunity Order Pricebook2 Product2 Quote Schema
		Task Test User`) {
		standard[strings.ToLower(w)] = true
	}
}

// ident says why n cannot be an Apex identifier, if it cannot.
func ident(pos *ir.Position, what, n string) error {
	if err := checkName(pos, what, n); err != nil {
		return err
	}
	if reserved[strings.ToLower(n)] {
		return emit.Unsupported(pos, "%s would be named %s in Apex, which is a reserved word", what, n)
	}
	return nil
}

// className is the Apex name of a value, a mixin, or an enum.
func (g *generator) className(d *ir.Decl) string {
	return g.prefix + g.DeclName(d, emit.Pascal)
}

// declare checks and claims the Apex name a declaration takes.
func (g *generator) declare(d *ir.Decl) (string, error) {
	pos := d.GetMeta().GetPosition()
	name := d.GetMeta().GetName()
	n := g.className(d)
	if err := ident(pos, name, n); err != nil {
		return "", err
	}
	if standard[strings.ToLower(n)] {
		return "", emit.Unsupported(pos,
			"%s would be named %s in Apex, which shadows the standard type; a name directive or a prefix renames it", name, n)
	}
	return n, claim(g.classes, pos, name, n)
}

// class renders a value or a mixin as an Apex class. Members keep their TDL
// names, so JSON.serialize matches the other wire backends.
func (g *generator) class(d *ir.Decl) ([]*plugin.File, error) {
	n, err := g.declare(d)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	emit.DocComment(&b, "", d.GetMeta())
	fmt.Fprintf(&b, "public class %s {\n", n)
	if err := g.members(&b, "    ", d, d.GetMeta().GetName(), d.Fields(), g.invocable(d)); err != nil {
		return nil, err
	}
	b.WriteString("}\n")
	return g.apex(n, b.String()), nil
}

// enum renders a fieldless enum. Values keep their TDL names, matching the
// picklist values of an object field holding the enum.
func (g *generator) enum(d *ir.Decl) ([]*plugin.File, error) {
	n, err := g.declare(d)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	emit.DocComment(&b, "", d.GetMeta())
	fmt.Fprintf(&b, "public enum %s {\n", n)
	if err := g.variants(&b, "    ", d); err != nil {
		return nil, err
	}
	b.WriteString("}\n")
	return g.apex(n, b.String()), nil
}

// sum renders an enum whose variants carry fields as a class holding a
// `kind` and a member per fielded variant, each an inner class, null unless
// chosen. A union's member is its alternative, with no inner class.
func (g *generator) sum(d *ir.Decl) ([]*plugin.File, error) {
	n, err := g.declare(d)
	if err != nil {
		return nil, err
	}
	name := d.GetMeta().GetName()

	var b strings.Builder
	emit.DocComment(&b, "", d.GetMeta())
	fmt.Fprintf(&b, "public class %s {\n", n)
	b.WriteString("    public enum Kind {\n")
	if err := g.variants(&b, "        ", d); err != nil {
		return nil, err
	}
	b.WriteString("    }\n\n    public Kind kind;\n")

	taken := map[string]string{"kind": "the discriminant", strings.ToLower(n): name}
	var inner strings.Builder
	for _, v := range d.GetEnumeration().GetVariants() {
		if len(v.GetFields()) == 0 {
			continue
		}
		pos := v.GetMeta().GetPosition()
		vn := v.GetMeta().GetName()
		cls := g.VariantName(v, emit.Pascal)
		member := emit.Camel(cls)
		if err := ident(pos, name+"."+vn, cls); err != nil {
			return nil, err
		}
		// A member may share its type's name (`Card card`), so one check
		// covers both.
		if other, ok := taken[strings.ToLower(cls)]; ok {
			return nil, emit.Unsupported(pos, "%s.%s would be named %s in Apex, which %s already is", name, vn, cls, other)
		}
		taken[strings.ToLower(cls)] = vn

		// An inner class named for a union's alternative would hide the
		// alternative, so the member holds it directly.
		if d.GetEnumeration().GetUnion() {
			ref, err := g.Resolve(v.GetFields()[0].GetType())
			if err != nil {
				return nil, err
			}
			typ, err := g.apexType(ref)
			if err != nil {
				return nil, err
			}
			fmt.Fprintf(&b, "    public %s %s;\n", typ, member)
			continue
		}
		emit.DocComment(&b, "    ", v.GetMeta())
		fmt.Fprintf(&b, "    public %s %s;\n", cls, member)
		fmt.Fprintf(&inner, "\n    public class %s {\n", cls)
		if err := g.members(&inner, "        ", d, name+"."+vn, v.GetFields(), false); err != nil {
			return nil, err
		}
		inner.WriteString("    }\n")
	}
	b.WriteString(inner.String())
	b.WriteString("}\n")
	return g.apex(n, b.String()), nil
}

// variants writes an enum's values, one per line.
func (g *generator) variants(b *strings.Builder, indent string, d *ir.Decl) error {
	seen := map[string]bool{}
	vs := d.GetEnumeration().GetVariants()
	for i, v := range vs {
		vn := v.GetMeta().GetName()
		if err := ident(v.GetMeta().GetPosition(), d.GetMeta().GetName()+"."+vn, vn); err != nil {
			return err
		}
		if seen[strings.ToLower(vn)] {
			return emit.Unsupported(v.GetMeta().GetPosition(), "%s has two values named %s in Apex", d.GetMeta().GetName(), vn)
		}
		seen[strings.ToLower(vn)] = true
		emit.DocComment(b, indent, v.GetMeta())
		sep := ","
		if i == len(vs)-1 {
			sep = ""
		}
		fmt.Fprintf(b, "%s%s%s\n", indent, vn, sep)
	}
	return nil
}

// members writes a public member per field of cls's class. A member of an
// invocable class carries @InvocableVariable, and a field Flow cannot pass
// is left out.
func (g *generator) members(b *strings.Builder, indent string, cls *ir.Decl, owner string, fields []*ir.Field, invocable bool) error {
	seen := map[string]bool{}
	for _, f := range fields {
		pos := f.GetMeta().GetPosition()
		what := owner + "." + f.GetMeta().GetName()
		n := g.FieldName(f, asWritten)
		if err := ident(pos, what, n); err != nil {
			return err
		}
		if seen[strings.ToLower(n)] {
			return emit.Unsupported(pos, "%s has two members named %s in Apex, which reads names without case", owner, n)
		}
		seen[strings.ToLower(n)] = true

		ref, err := g.Resolve(f.GetType())
		if err != nil {
			return err
		}
		// Import reads an invocable variable's absence back, and T? for a
		// member closing a cycle of classes.
		written := ref
		if e, _ := g.Expand(ref); e != nil && e.Form == emit.Option && (invocable || g.reaches(e.Elem, cls, map[*ir.Decl]bool{})) {
			written = e.Elem
		} else if e != nil && e.Form == emit.Nullable && invocable {
			written = e.Elem
		}
		typ, err := g.apexType(written)
		if err != nil {
			return err
		}
		var annotation string
		if invocable {
			if annotation = g.invocableVariable(pos, what, f, ref); annotation == "" {
				continue
			}
			annotation = indent + annotation + "\n"
		}
		if def := f.GetDefaultValue(); def != nil && f.GetIncludedFrom() == nil {
			g.Lossy(emit.LossDefault, cmp.Or(def.GetPosition(), pos), "%s's default %s is not written, since an Apex member is written without an initializer", what, def.Source())
		}
		emit.DocComment(b, indent, f.GetMeta())
		b.WriteString(annotation)
		fmt.Fprintf(b, "%spublic %s %s;\n", indent, typ, n)
	}
	return nil
}

// invocableVariable is the @InvocableVariable annotation for a member holding ref, or "" with a warning when Flow cannot
// pass it. Flow tells an absent value from a present one but has no null,
// so `T | null` reads as `T?`.
func (g *generator) invocableVariable(pos *ir.Position, what string, f *ir.Field, ref *emit.Ref) string {
	ref, _ = g.Expand(ref)
	required := true
	switch ref.Form {
	case emit.Nullable:
		g.Lossy(emit.LossOptional, pos, "%s is null or absent, and an invocable variable is only absent", what)
		fallthrough
	case emit.Option:
		required, ref = false, ref.Elem
	}
	if code, why := g.passable(ref, true); why != "" {
		g.Lossy(code, pos, "%s %s, which an invocable variable cannot hold, so it is left out", what, why)
		return ""
	}

	lbl := label(f.GetMeta().GetName())
	if s, ok := g.Text(f.GetDirectives(), "label"); ok {
		lbl = s
	}
	args := "label=" + apexString(lbl)
	if desc := description(f.GetMeta()); desc != "" {
		args += " description=" + apexString(desc)
	}
	if required {
		args += " required=true"
	}
	return "@InvocableVariable(" + args + ")"
}

// passable says why Flow cannot pass a value of ref, with the loss code,
// if it cannot: it passes primitives, sObjects, invocable classes, and a
// List of one of those.
func (g *generator) passable(ref *emit.Ref, top bool) (string, string) {
	ref, _ = g.Expand(ref)
	switch ref.Form {
	case emit.Prim:
		return "", ""
	case emit.Option, emit.Nullable:
		return g.passable(ref.Elem, top)
	case emit.List, emit.Set, emit.Map:
		switch {
		case !top:
			return emit.LossCollection, "is a List of collections"
		case ref.Form == emit.Set:
			return emit.LossCollection, "is a Set"
		case ref.Form == emit.Map:
			return emit.LossCollection, "is a Map"
		}
		return g.passable(ref.Elem, false)
	}
	if d := ref.Decl; d.GetStructure().GetKind() != ir.StructKind_STRUCT_KIND_ENTITY && !g.invocable(d) {
		return emit.LossUnsupported, "holds " + d.GetMeta().GetName() + ", which is not invocable"
	}
	return "", ""
}

// invocable reports whether d is a value or a mixin an `invocable`
// directive marks.
func (g *generator) invocable(d *ir.Decl) bool {
	k := d.GetStructure().GetKind()
	return (k == ir.StructKind_STRUCT_KIND_VALUE || k == ir.StructKind_STRUCT_KIND_MIXIN) && g.Tagged(d.GetDirectives(), "invocable")
}

// apexString quotes s as an Apex string literal.
func apexString(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", `\n`, "\r", `\r`).Replace(s) + "'"
}

// apexType is the Apex type for a reference. Every Apex variable is
// nullable, so an optional is the type it wraps.
func (g *generator) apexType(r *emit.Ref) (string, error) {
	r, err := g.Expand(r)
	if err != nil {
		return "", err
	}
	switch r.Form {
	case emit.Prim:
		typ, ok := apexTypes[r.Name]
		if !ok {
			return "", emit.Unsupported(r.Pos, "primitive %s has no Apex type", r.Name)
		}
		if back := primitives[strings.ToLower(typ)]; back != r.Name {
			g.LosePrimitive(r.Name, back, r.Pos, "%s is an Apex %s, which reads back as %s", r.Name, typ, back)
		}
		return typ, nil
	case emit.Option, emit.Nullable:
		g.Lose(emit.LossOptional, r.Pos, "%s reads back as T, since every Apex variable is nullable", r.ID.GetName())
		return g.apexType(r.Elem)
	case emit.List, emit.Set:
		elem, err := g.apexType(r.Elem)
		if err != nil {
			return "", err
		}
		if r.Form == emit.Set {
			return "Set<" + elem + ">", nil
		}
		return "List<" + elem + ">", nil
	case emit.Map:
		key, err := g.apexType(r.Key)
		if err != nil {
			return "", err
		}
		val, err := g.apexType(r.Elem)
		if err != nil {
			return "", err
		}
		return "Map<" + key + ", " + val + ">", nil
	}
	if isEntity(r.Decl) {
		return g.objectName(r.Decl), nil
	}
	return g.className(r.Decl), nil
}

// reaches reports whether ref names a class, alone rather than in a
// collection, from which members naming such classes lead back to to.
// Import reads a member closing such a cycle as T?, since a value holding
// itself has no finite value.
func (g *generator) reaches(ref *emit.Ref, to *ir.Decl, seen map[*ir.Decl]bool) bool {
	ref, _ = g.Expand(ref)
	for ref != nil && (ref.Form == emit.Option || ref.Form == emit.Nullable) {
		ref, _ = g.Expand(ref.Elem)
	}
	if ref == nil || ref.Form != emit.Named || isEntity(ref.Decl) || ref.Decl.GetStructure() == nil && !emit.Fielded(ref.Decl.GetEnumeration()) {
		return false
	}
	if ref.Decl == to {
		return true
	}
	if seen[ref.Decl] {
		return false
	}
	seen[ref.Decl] = true
	invocable := g.invocable(ref.Decl)
	for _, f := range ref.Decl.Fields() {
		next, err := g.Resolve(f.GetType())
		if err != nil || isKeyword(g.FieldName(f, asWritten)) {
			continue
		}
		// A member Flow cannot pass is left out, so it leads nowhere.
		if _, why := g.passable(next, true); invocable && why != "" {
			continue
		}
		if g.reaches(next, to, seen) {
			return true
		}
	}
	return false
}

// classMeta is a class's metadata file.
type classMeta struct {
	XMLName    xml.Name `xml:"ApexClass"`
	NS         string   `xml:"xmlns,attr"`
	APIVersion string   `xml:"apiVersion"`
	Status     string   `xml:"status"`
}

// apex is a class's source and the metadata file every class carries.
func (g *generator) apex(n, src string) []*plugin.File {
	meta := &classMeta{NS: metadataNS, APIVersion: g.apiVersion, Status: "Active"}

	p := path.Join("classes", n+".cls")
	return []*plugin.File{
		{Path: p, Content: []byte("// Code generated by tdl. DO NOT EDIT.\n\n" + src)},
		xmlFile(p+"-meta.xml", meta),
	}
}

func asWritten(name string) string { return name }
