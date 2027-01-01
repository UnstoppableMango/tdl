// Package typescript generates TypeScript declarations of JSON wire types
// from a resolved model: interfaces and type aliases, with no runtime code
// but a newtype's constructor under a construct or brand directive.
package typescript

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/backend/internal/ts"
	"github.com/unstoppablemango/tdl/internal/unlower"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// Name names this backend in a target block and as tdl-gen-typescript.
const Name = "typescript"

// Backend implements [plugin.Backend].
type Backend struct{}

func (Backend) Describe() plugin.Description {
	str := []ir.LiteralKind{ir.LiteralKind_LITERAL_KIND_STRING}
	return plugin.Description{
		Name:    Name,
		Version: "0.1.0",
		// Each request stands alone.
		Reuse: true,
		Directives: []*plugin.DirectiveSpec{
			// A field's property name, its JSON key, and a variant's wire
			// value: the discriminant's value, or the string literal a
			// fieldless variant is written as.
			{Name: "wire", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnField, plugin.OnVariant)},
			// The TypeScript name for a type, property, or variant interface.
			// It never changes a variant's wire value, the discriminant's
			// value or a fieldless variant's string literal, and on a
			// fieldless variant it warns, since that writes no name. On a field
			// it renames the property and warns, since wire renames a JSON key.
			{Name: "name", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.OnMembers()},
			// The property a discriminated union switches on: the default on
			// the target block, an override on an enum.
			{Name: "discriminant", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnBlock, plugin.OnDecl)},
			// Brands a newtype by its qualified name, so tsc refuses another
			// newtype over the same base in its place: every newtype from the
			// target block, one from a declaration. A declaration other than
			// a newtype warns, since placement cannot say newtype only.
			{Name: "brand", Placements: plugin.On(plugin.OnBlock, plugin.OnDecl)},
			// Writes a constructor for a newtype, a function with its name
			// checking what its type cannot state: every newtype from the
			// target block, one from a declaration. brand turns it on.
			{Name: "construct", Placements: plugin.On(plugin.OnBlock, plugin.OnDecl)},
			// Checks a matches constraint in a constructor, running the
			// author's pattern on JavaScript's backtracking engine.
			{Name: "patterns", Placements: plugin.On(plugin.OnBlock)},
			// A module and the type it exports, for a declaration another
			// package owns.
			{Name: "foreign", MinArgs: 2, MaxArgs: 2, ArgKinds: []ir.LiteralKind{str[0], str[0]}, Placements: plugin.On(plugin.OnDecl)},
			// Writes, as JSDoc @tdl tags, every fact the declarations alone
			// would lose, so import rebuilds the model.
			{Name: "annotate", Placements: plugin.On(plugin.OnBlock)},
			{Name: "readback", Placements: plugin.On(plugin.OnBlock)},
		},
		Reverse:   true,
		Functions: true,
		// The files a directory argument to `tdl import` yields.
		ImportPatterns: []string{"*.ts", "!*.d.ts"},
	}
}

type generator struct {
	*emit.Session

	// names maps each declared type name to the declaration declaring it.
	names map[string]string

	// lost is whether the declaration being rendered loses a fact, and
	// tags the @tdl tags its JSDoc carries.
	lost bool
	tags []string

	// declares holds the type names each rendered declaration declares;
	// uses holds the imports the declaration being rendered refers to.
	declares map[*ir.Decl][]string
	uses     ts.Uses

	// mapped is whether the file is a content mapper's module rather than
	// one tdl gen writes: an extern is imported from its .tdl file.
	mapped bool

	// brand is whether the target block brands every newtype, construct
	// whether it writes every newtype's constructor, and patterns whether
	// a constructor checks a pattern.
	brand, construct, patterns bool

	// checked holds each constraint a constructor checks, and unchecked
	// each one it warned it cannot.
	checked, unchecked map[*ir.Constraint]bool
}

// Generate returns one .ts file holding the model's declarations.
func (Backend) Generate(_ context.Context, req *plugin.Request) (*plugin.Response, error) {
	return generate(req, false), nil
}

// generate is [Backend.Generate], for tdl gen or, when mapped is set, for
// the content mapper.
func generate(req *plugin.Request, mapped bool) *plugin.Response {
	g := &generator{
		Session:  emit.NewSession(req, "TypeScript"),
		names:    map[string]string{},
		declares: map[*ir.Decl][]string{},
		mapped:   mapped,

		checked:   map[*ir.Constraint]bool{},
		unchecked: map[*ir.Constraint]bool{},
	}
	g.Externs, g.Functions = true, true

	// A mapped module is read by tsc, never imported back, and a
	// round trip would hide what it skips.
	g.Annotate = !mapped && g.Bare("annotate")
	g.Readback = g.Bare("readback")
	g.brand = g.Bare("brand")
	if g.brand {
		g.Lose(emit.LossName, nil, "the target block's brand directive reads back as a brand directive on each newtype")
	}
	g.construct = g.Bare("construct")
	if g.construct {
		g.Lose(emit.LossName, nil, "the target block's construct directive reads back as a construct directive on each newtype")
	}
	g.patterns = g.Bare("patterns")
	if g.patterns {
		g.Lose(emit.LossName, nil, "the target block's patterns directive does not read back")
	}

	pkg := req.GetModel().GetPackage()
	path := ts.File(pkg) + ".ts"
	if back := packageBack(path); back != pkg {
		g.Lose(emit.LossName, nil, "package %s is written %s, which reads back as package %q", pkg, path, back)
	}
	if len(req.GetModel().GetDoc()) > 0 {
		g.Lose(emit.LossDoc, nil, "TypeScript has no place for the package's doc comment")
	}

	own := g.Own()
	texts := map[*ir.Decl]string{}
	skipped := map[*ir.Decl]bool{}
	// Each declaration's warnings are held until the cascade decides
	// whether it is emitted, since a skipped one loses everything at once.
	held := map[*ir.Decl][]*plugin.Diagnostic{}
	uses := map[*ir.Decl]ts.Uses{}
	for _, d := range own {
		mark := len(g.Diags)
		g.uses = ts.Uses{}
		text, err := g.decl(d)
		uses[d] = g.uses
		if err != nil {
			g.Diags = g.Diags[:mark]
			g.Skip(err)
			skipped[d] = true
			continue
		}
		held[d] = slices.Clone(g.Diags[mark:])
		g.Diags = g.Diags[:mark]
		texts[d] = text
	}
	for {
		g.Cascade(own, skipped)
		if !ts.Conflicts(own, skipped, g.declares, uses, g.Skip) {
			break
		}
	}
	for _, d := range own {
		if !skipped[d] {
			g.Diags = append(g.Diags, held[d]...)
		}
	}

	var blocks []string
	emitted := map[string]bool{}
	imports := ts.Uses{}
	for _, d := range own {
		if text := texts[d]; text != "" && !skipped[d] {
			blocks = append(blocks, text)
			emitted[d.GetMeta().GetName()] = true
			maps.Copy(imports, uses[d])
		}
	}
	if lines := ts.Lines(imports, "import type"); lines != "" {
		blocks = append([]string{lines}, blocks...)
	}
	if footer := g.footer(path, emitted); footer != "" {
		blocks = append(blocks, footer)
	}
	if len(blocks) == 0 {
		return g.Response(nil)
	}

	var b strings.Builder
	b.WriteString("// Code generated by tdl. DO NOT EDIT.\n")
	for _, block := range blocks {
		b.WriteString("\n")
		b.WriteString(block)
	}
	return g.Response([]*plugin.File{{Path: path, Content: []byte(b.String())}})
}

// decl renders one declaration, or "" for one that declares nothing.
func (g *generator) decl(d *ir.Decl) (string, error) {
	pos := d.GetMeta().GetPosition()
	name := d.GetMeta().GetName()

	// A union is written where it is used.
	if d.GetEnumeration().GetUnion() {
		return "", g.CheckUnion(d)
	}
	if ok, err := g.DeclaresLossy(d, func(id *ir.ID) { g.typeLosses(id, nil, modeProperty) }); !ok {
		return "", err
	}
	if err := g.CheckTags(d); err != nil {
		return "", err
	}

	g.lost, g.tags = false, nil
	text, declared, err := g.render(d)
	if err != nil {
		return "", err
	}
	g.losses(d)
	if tags := g.source(d); tags != nil {
		g.tags = tags
		if text, declared, err = g.render(d); err != nil {
			return "", err
		}
		g.tags = nil
	}

	local := map[string]bool{}
	for _, n := range declared {
		if !ts.CanName(n) {
			return "", emit.Unsupported(pos, "%s would be named %s in TypeScript, which cannot name a type", name, n)
		}
		if local[n] {
			return "", emit.Unsupported(pos, "%s would declare %s in TypeScript twice", name, n)
		}
		local[n] = true
		if other, ok := g.names[n]; ok {
			return "", emit.Unsupported(pos, "%s would declare %s in TypeScript, and %s already does", name, n, other)
		}
	}
	for _, n := range declared {
		g.names[n] = name
	}
	g.declares[d] = declared
	g.WarnConstraints(d)
	return text, nil
}

// render writes a declaration, returning the type names it declares.
func (g *generator) render(d *ir.Decl) (string, []string, error) {
	var b strings.Builder
	var declared []string
	var err error
	switch e := d.GetEnumeration(); {
	case d.GetNewtype() != nil:
		declared, err = g.newtype(&b, d)
	case d.GetStructure() != nil:
		declared, err = g.iface(&b, g.DeclName(d, emit.Pascal), d.GetMeta(), g.tags, "", "", d.Fields())
	case emit.Fielded(e):
		declared, err = g.union(&b, d)
	default:
		declared = g.literals(&b, d)
	}
	return b.String(), declared, err
}

// losses warns about each fact a declaration loses, and records whether
// it loses any.
func (g *generator) losses(d *ir.Decl) {
	name := d.GetMeta().GetName()
	written := g.DeclName(d, emit.Pascal)
	g.declLosses(d, written)
	g.stray(d, "brand")
	g.stray(d, "construct")
	g.constructLosses(d)

	fields := d.Fields()
	switch e := d.GetEnumeration(); {
	case d.GetNewtype() != nil:
		if ref, err := g.Resolve(d.GetNewtype().GetBase()); err == nil {
			g.newtypeLosses(d, ref)
		}
	case d.GetStructure() != nil:
		if g.LoseIncludes(name, fields, unlower.Includes(g.Model, fields), "fields") {
			g.lost = true
		}
		g.fieldsLosses(name, fields)
	case emit.Fielded(e):
		disc := g.Discriminant(d)
		dir, own := g.Find(d.GetDirectives(), "discriminant")
		switch {
		case own && disc == emit.DefaultDiscriminant:
			g.lose(emit.LossName, dir.GetPosition(), "%s's discriminant directive restates the default, and does not read back", name)
		case !own && disc != emit.DefaultDiscriminant:
			g.lose(emit.LossName, d.GetMeta().GetPosition(), "%s's discriminant %s reads back as a directive on the enum", name, disc)
		}
		for _, v := range e.GetVariants() {
			vname := v.GetMeta().GetName()
			member := g.VariantName(v, func(s string) string { return written + emit.Pascal(s) })
			g.renamed(v.GetDirectives(), member != written+emit.Pascal(vname), "%s.%s", name, vname)
			g.lost = g.LoseTag(name, v) || g.lost
			g.docLoss(v.GetMeta())
			g.fieldsLosses(name+"."+vname, v.GetFields())
			fields = append(fields, v.GetFields()...)
		}
	default:
		for _, v := range e.GetVariants() {
			vname, pos := v.GetMeta().GetName(), v.GetMeta().GetPosition()
			g.lost = g.LoseTag(name, v) || g.lost
			if len(v.GetMeta().GetDoc()) > 0 || v.GetMeta().GetDeprecated() != nil {
				g.lose(emit.LossDoc, pos, "%s.%s's doc comment has no place in a union of string literals", name, vname)
			}
			if dir, ok := g.Find(v.GetDirectives(), "name"); ok {
				// Not output loss: the directive has nothing to rename, so
				// the warning carries no loss code. Import still misses the
				// directive, which is the read-back loss below. A mapped
				// module leaves it out, since tsc would show it as an error
				// and the module still says what the model says.
				if !g.mapped {
					g.Warn(emit.Unsupported(dir.GetPosition(),
						"%s.%s writes no TypeScript name, only its wire value %q, so its name directive has no effect", name, vname, g.Tag(v)))
				}
				g.lose(emit.LossName, dir.GetPosition(), "%s.%s is written by its name, and its name directive does not read back", name, vname)
			}
		}
	}

	cs := slices.Clone(d.GetNewtype().GetValueConstraints())
	for _, f := range fields {
		cs = append(cs, f.GetConstraints()...)
	}
	for _, c := range cs {
		if !g.Enforced(c) || g.unchecked[c] {
			// WarnConstraints warns about each.
			g.lost = true
		}
	}
}

// stray warns about a brand or construct directive on a declaration that
// is not a newtype, which has no effect. Like a fieldless variant's name,
// it is not output loss and carries no loss code, and a mapped module
// leaves it out; import misses the directive, which is read-back loss.
func (g *generator) stray(d *ir.Decl, directive string) {
	if d.GetNewtype() != nil {
		return
	}
	for _, dir := range plugin.Directives(g.Target, d.GetDirectives()) {
		if dir.GetName() != directive {
			continue
		}
		name := d.GetMeta().GetName()
		if !g.mapped {
			g.Warn(emit.Unsupported(dir.GetPosition(), "%s is not a newtype, so its %s directive has no effect", name, directive))
		}
		g.lose(emit.LossName, dir.GetPosition(), "%s's %s directive does nothing, and does not read back", name, directive)
	}
}

// constructLosses warns about what a newtype's constructor does not read
// back: a construct directive brand already implies, and each constraint
// it checks, since import reads no check.
func (g *generator) constructLosses(d *ir.Decl) {
	if d.GetNewtype() == nil {
		return
	}
	name := d.GetMeta().GetName()
	if dir, ok := g.Find(d.GetDirectives(), "construct"); ok && g.branded(d) {
		g.lose(emit.LossName, dir.GetPosition(), "%s's construct directive is implied by its brand, and does not read back", name)
	}
	for _, c := range d.GetNewtype().GetValueConstraints() {
		if g.checked[c] {
			g.lose(emit.LossConstraint, c.GetPosition(), "%s's %s is checked by its constructor, and does not read back", name, emit.ConstraintText(c))
		}
	}
}

// fieldsLosses runs [generator.fieldLosses] over each field.
func (g *generator) fieldsLosses(owner string, fields []*ir.Field) {
	for _, f := range fields {
		ref, err := g.Resolve(f.GetType())
		if err != nil {
			continue
		}
		if f.GetIncludedFrom() != nil {
			// The mixin warns about its own fields; the include is lost.
			g.lost = true
			continue
		}
		g.fieldLosses(owner, f, ref)
	}
}

// newtype renders a newtype as an alias for its base, or for the literal
// union its constraints spell. It is a plain alias unless branded, since a
// branded type makes every value parsed from JSON need a cast.
func (g *generator) newtype(b *strings.Builder, d *ir.Decl) ([]string, error) {
	ref, err := g.Resolve(d.GetNewtype().GetBase())
	if err != nil {
		return nil, err
	}
	base, err := g.typ(ref)
	if err != nil {
		return nil, err
	}
	if n := g.Narrow(ref, d.GetNewtype().GetValueConstraints(), nil); n != nil {
		if base, err = g.narrowed(n); err != nil {
			return nil, err
		}
	}
	param := base
	if g.branded(d) {
		base = brandType(base, ts.Qualified(g.Model.GetPackage(), d.GetMeta().GetName()))
	}
	name := g.DeclName(d, emit.Pascal)
	docComment(b, d.GetMeta(), g.tags...)
	fmt.Fprintf(b, "export type %s = %s;\n", name, base)
	if g.constructed(d) {
		if err := g.constructor(b, d, name, param); err != nil {
			return nil, err
		}
	}
	return []string{name}, nil
}

// branded reports whether a newtype is branded: by its own brand
// directive, or the target block's.
func (g *generator) branded(d *ir.Decl) bool {
	return g.brand || g.Tagged(d.GetDirectives(), "brand")
}

// brandKey is the property a brand's object holds, beneath which each
// brand is a property keyed by a qualified name, so a newtype over a
// branded newtype intersects both brands rather than two literal values.
const brandKey = "__brand"

// brandType intersects base with the brand for name. A base that may be
// null is branded without the null, which no brand can hold.
func brandType(base, name string) string {
	nullable := strings.HasSuffix(base, " | null")
	base = strings.TrimSuffix(base, " | null")
	if strings.Contains(base, " | ") {
		base = "(" + base + ")"
	}
	out := fmt.Sprintf("%s & { readonly %s: { readonly %s: true } }", base, brandKey, strconv.Quote(name))
	if nullable {
		out += " | null"
	}
	return out
}

// iface renders an entity, a value, or a mixin as an interface. A variant
// passes the discriminant and its value, which come first.
func (g *generator) iface(b *strings.Builder, name string, meta *ir.Meta, tags []string, disc, tag string, fields []*ir.Field) ([]string, error) {
	var body strings.Builder
	seen := map[string]bool{}
	if disc != "" {
		seen[disc] = true
		fmt.Fprintf(&body, "  %s: %s;\n", ts.Property(disc), strconv.Quote(tag))
	}

	for _, f := range fields {
		ref, err := g.Resolve(f.GetType())
		if err != nil {
			return nil, err
		}
		prop := g.Property(f)
		if seen[prop] {
			if prop == disc {
				return nil, emit.Unsupported(f.GetMeta().GetPosition(),
					"%s.%s takes the name of the discriminant, and a discriminant directive can rename it", name, prop)
			}
			return nil, emit.Unsupported(f.GetMeta().GetPosition(), "%s has two properties named %s in TypeScript", name, prop)
		}
		seen[prop] = true

		line, err := g.property(prop, ref, f.GetConstraints())
		if err != nil {
			return nil, err
		}
		emit.DocComment(&body, "  ", f.GetMeta())
		fmt.Fprintf(&body, "  %s\n", line)
	}

	docComment(b, meta, tags...)
	fmt.Fprintf(b, "export interface %s {\n%s}\n", name, body.String())
	return []string{name}, nil
}

// literals renders a fieldless enum as a union of its variants' wire
// values.
func (g *generator) literals(b *strings.Builder, d *ir.Decl) []string {
	name := g.DeclName(d, emit.Pascal)
	variants := d.GetEnumeration().GetVariants()

	values := make([]string, len(variants))
	for i, v := range variants {
		values[i] = strconv.Quote(g.Tag(v))
	}
	typ := strings.Join(values, " | ")
	if typ == "" {
		typ = "never"
	}

	docComment(b, d.GetMeta(), g.tags...)
	fmt.Fprintf(b, "export type %s = %s;\n", name, typ)
	return []string{name}
}

// union renders an enum where any variant carries fields: a union of one
// interface per variant, each with the discriminant set to its name.
func (g *generator) union(b *strings.Builder, d *ir.Decl) ([]string, error) {
	name := g.DeclName(d, emit.Pascal)
	disc := g.Discriminant(d)

	declared := []string{name}
	var members []string
	var ifaces strings.Builder
	for _, v := range d.GetEnumeration().GetVariants() {
		member := g.VariantName(v, func(s string) string { return name + emit.Pascal(s) })
		ifaces.WriteString("\n")
		if _, err := g.iface(&ifaces, member, v.GetMeta(), nil, disc, g.Tag(v), v.GetFields()); err != nil {
			return nil, err
		}
		members = append(members, member)
		declared = append(declared, member)
	}

	docComment(b, d.GetMeta(), g.tags...)
	fmt.Fprintf(b, "export type %s = %s;\n", name, strings.Join(members, " | "))
	b.WriteString(ifaces.String())
	return declared, nil
}

// property renders a property: `?` when the key may be absent, and
// `| null` when the value may be null. A constraint spelling a literal
// union narrows the value.
func (g *generator) property(name string, r *emit.Ref, cs []*ir.Constraint) (string, error) {
	optional, nullable := false, false
	for r.Form == emit.Option || r.Form == emit.Nullable {
		if r.Form == emit.Option {
			optional = true
		} else {
			nullable = true
		}
		r = r.Elem
	}

	typ, err := g.typ(r)
	if err != nil {
		return "", err
	}
	if n := g.Narrow(r, cs, r.Decl.GetNewtype().GetValueConstraints()); n != nil {
		if typ, err = g.narrowed(n); err != nil {
			return "", err
		}
	}
	if nullable {
		typ = grouped(typ, false) + " | null"
	}
	q := ""
	if optional {
		q = "?"
	}
	return fmt.Sprintf("%s%s: %s;", ts.Property(name), q, typ), nil
}

// typ is the TypeScript type for a reference. An optional collection
// element may be null, since JSON has no absent element.
func (g *generator) typ(r *emit.Ref) (string, error) {
	switch r.Form {
	case emit.Prim:
		typ, ok := ts.Scalars[r.Name]
		if !ok {
			return "", emit.Unsupported(r.Pos, "primitive %s has no TypeScript type", r.Name)
		}
		return typ, nil
	case emit.List, emit.Set:
		elem, err := g.typ(r.Elem)
		if err != nil {
			return "", err
		}
		return grouped(elem, true) + "[]", nil
	case emit.Map:
		return g.record(r)
	case emit.Option, emit.Nullable:
		inner, err := g.typ(r.Elem)
		if err != nil {
			return "", err
		}
		if g := grouped(inner, false); g != inner || !strings.HasSuffix(inner, " | null") {
			return g + " | null", nil
		}
		return inner, nil
	case emit.Extern:
		return g.externType(r)
	case emit.Func:
		return g.function(r)
	}
	if alts := g.Union(r.Decl); alts != nil {
		return g.alternatives(r, alts)
	}
	return g.DeclName(r.Decl, emit.Pascal), nil
}

// function is a function type, naming an unnamed parameter by its
// position, and a keyword or a name another parameter takes with trailing
// underscores.
func (g *generator) function(r *emit.Ref) (string, error) {
	g.Lose(emit.LossUnsupported, r.Pos, "a function type does not read back yet")
	params := make([]string, len(r.Params))
	taken := map[string]bool{}
	for _, p := range r.Params {
		taken[p.Name] = true
	}
	for i, p := range r.Params {
		typ, err := g.typ(p.Type)
		if err != nil {
			return "", err
		}
		name := p.Name
		if name == "" {
			name = "arg" + strconv.Itoa(i)
		}
		for ts.Keyword(name) || name != p.Name && taken[name] {
			name += "_"
		}
		taken[name] = true
		params[i] = name + ": " + typ
	}
	result := "void"
	if r.Result != nil {
		var err error
		if result, err = g.typ(r.Result); err != nil {
			return "", err
		}
	}
	return "(" + strings.Join(params, ", ") + ") => " + result, nil
}

// grouped parenthesizes a function type, and a union when union is set,
// so that it reads as one type beside `[]` or `| null`.
func grouped(typ string, union bool) string {
	if strings.Contains(typ, " => ") || union && strings.Contains(typ, " | ") {
		return "(" + typ + ")"
	}
	return typ
}

// alternatives is a union: a struct alternative intersected with its
// discriminant, a fielded enum alternative under `value` beside it, and
// any other alternative as its type.
func (g *generator) alternatives(r *emit.Ref, alts []emit.Alternative) (string, error) {
	disc := ts.Property(g.Discriminant(r.Decl))
	members := make([]string, len(alts))
	for i, a := range alts {
		ref, err := g.Resolve(a.Type)
		if err != nil {
			return "", err
		}
		typ, err := g.typ(ref)
		if err != nil {
			return "", err
		}
		tag := strconv.Quote(g.Tag(a.Variant))
		switch {
		case a.Struct != nil:
			typ = fmt.Sprintf("(%s & { %s: %s })", typ, disc, tag)
		case a.Tagged():
			typ = fmt.Sprintf("{ %s: %s; value: %s }", disc, tag, typ)
		}
		members[i] = typ
	}
	return strings.Join(members, " | "), nil
}

// record renders a map as a Record keyed by a string, a number, or a
// fieldless enum, whose Record is Partial.
func (g *generator) record(r *emit.Ref) (string, error) {
	kx, err := g.Expand(r.Key)
	if err != nil {
		return "", err
	}
	key, err := g.typ(r.Key)
	if err != nil {
		return "", err
	}
	val, err := g.typ(r.Elem)
	if err != nil {
		return "", err
	}

	switch {
	case kx.Form == emit.Prim && (ts.Scalars[kx.Name] == "string" || ts.Scalars[kx.Name] == "number"):
		return "Record<" + key + ", " + val + ">", nil
	case kx.Form == emit.Named && kx.Decl.GetEnumeration() != nil && !emit.Fielded(kx.Decl.GetEnumeration()):
		return "Partial<Record<" + key + ", " + val + ">>", nil
	}
	return "", emit.Unsupported(r.Pos, "a TypeScript record key is a string, a number, or a fieldless enum, and this one is %s", key)
}

// narrowed spells a narrowed type: a union of literals, or a tuple.
func (g *generator) narrowed(n *emit.Narrowed) (string, error) {
	if n.Kind == emit.NarrowTuple {
		elem, err := g.typ(n.Elem)
		if err != nil {
			return "", err
		}
		elems := make([]string, n.Len)
		for i := range elems {
			elems[i] = elem
		}
		return "[" + strings.Join(elems, ", ") + "]", nil
	}
	values := slices.Clone(n.Values)
	if n.Kind != emit.NarrowNumbers {
		for i, v := range values {
			values[i] = strconv.Quote(v)
		}
	}
	return strings.Join(values, " | "), nil
}
