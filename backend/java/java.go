// Package java generates Java 21 source from a resolved model.
package java

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/internal/unlower"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// Name is the backend's name in a target block.
const Name = "java"

// Backend implements [plugin.Backend].
type Backend struct{}

func (Backend) Describe() plugin.Description {
	str := []ir.LiteralKind{ir.LiteralKind_LITERAL_KIND_STRING}
	return plugin.Description{
		Name:    Name,
		Version: "0.1.0",
		Reuse:   true,
		Directives: []*plugin.DirectiveSpec{
			{Name: "package", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnBlock)},
			{Name: "name", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.OnMembers()},
			{Name: "nullness", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnBlock)},
		},
	}
}

type generator struct {
	*emit.Session

	pkg        string
	pkgPath    string
	nullMarked bool
	localNames map[string]bool
	names      map[*ir.Decl]string
	imports    map[string]bool
}

// Generate writes one Java source file per top-level type and a
// package-info.java file carrying the package's nullness default.
func (Backend) Generate(_ context.Context, req *plugin.Request) (*plugin.Response, error) {
	g := &generator{
		Session:    emit.NewSession(req, "Java"),
		nullMarked: true,
		localNames: map[string]bool{},
		names:      map[*ir.Decl]string{},
	}

	pkg := g.Model.GetPackage()
	var pkgPos *ir.Position
	if d, ok := g.Block("package"); ok {
		pkg, pkgPos = d.GetArgs()[0].GetText(), d.GetPosition()
	}
	if pkg == "" {
		g.Error(pkgPos, "java requires a package because Java's unnamed package cannot be imported")
		return g.Response(nil), nil
	}
	var err error
	g.pkg, err = javaPackage(pkg)
	if err != nil {
		g.Error(pkgPos, "invalid Java package %q: %v", pkg, err)
		return g.Response(nil), nil
	}
	g.pkgPath = strings.ReplaceAll(g.pkg, ".", "/")

	if d, ok := g.Block("nullness"); ok {
		switch d.GetArgs()[0].GetText() {
		case "jspecify":
		case "none":
			g.nullMarked = false
		default:
			g.Error(d.GetPosition(), "nullness must be \"jspecify\" or \"none\"")
			return g.Response(nil), nil
		}
	}

	own := g.Own()
	g.planNames(own)
	skipped := map[*ir.Decl]bool{}
	held := map[*ir.Decl][]*plugin.Diagnostic{}
	rendered := map[*ir.Decl]*plugin.File{}

	for _, d := range own {
		if d.GetClass() != nil {
			skipped[d] = true
			g.Skip(emit.Unsupported(d.GetMeta().GetPosition(), "%s is a class, and classes are not generated yet", d.GetMeta().GetName()))
			continue
		}
		if d.GetUnit() != nil {
			skipped[d] = true
			g.Skip(emit.Lost(emit.LossUnit, d.GetMeta().GetPosition(), "%s is a unit, and units are not generated yet", d.GetMeta().GetName()))
			continue
		}
		if d.GetPrimitive() != nil || d.GetAlias() != nil {
			continue
		}
		if g.names[d] == "" {
			skipped[d] = true
			continue
		}

		mark := len(g.Diags)
		g.imports = map[string]bool{}
		src, err := g.declaration(d)
		if err != nil {
			g.Diags = g.Diags[:mark]
			g.Skip(err)
			skipped[d] = true
			continue
		}
		held[d] = slices.Clone(g.Diags[mark:])
		g.Diags = g.Diags[:mark]
		if src != "" {
			rendered[d] = g.source(g.names[d]+".java", src, g.imports)
		}
	}

	g.Cascade(own, skipped)
	for _, d := range own {
		if !skipped[d] {
			g.Diags = append(g.Diags, held[d]...)
		}
	}

	var files []*plugin.File
	for _, d := range own {
		if f := rendered[d]; f != nil && !skipped[d] {
			files = append(files, f)
		}
	}
	files = append(files, g.packageInfo())
	return g.Response(files), nil
}

func (g *generator) planNames(decls []*ir.Decl) {
	owners := map[string][]*ir.Decl{}
	for _, d := range decls {
		if d.GetPrimitive() != nil || d.GetAlias() != nil || d.GetClass() != nil || d.GetUnit() != nil {
			continue
		}
		name := g.DeclName(d, emit.Pascal)
		name, ok := javaIdentifier(name)
		if !ok {
			g.Skip(emit.Unsupported(d.GetMeta().GetPosition(), "%q is not a valid Java type name", name))
			continue
		}
		g.names[d] = name
		owners[name] = append(owners[name], d)
	}
	for name, ds := range owners {
		if len(ds) > 1 {
			for _, d := range ds {
				g.Skip(emit.Unsupported(d.GetMeta().GetPosition(), "multiple declarations are named %s in Java", name))
				delete(g.names, d)
			}
			continue
		}
		g.localNames[name] = true
	}
}

func (g *generator) declaration(d *ir.Decl) (string, error) {
	if len(d.Params()) > 0 {
		return "", emit.Lost(emit.LossGeneric, d.GetMeta().GetPosition(), "%s is parameterized, and generics are not generated yet", d.GetMeta().GetName())
	}
	g.LoseConforms(d, "Java")
	g.WarnConstraints(d)
	if dir, ok := g.Find(d.GetDirectives(), "key"); ok {
		g.Lossy(emit.LossKey, dir.GetPosition(),
			"%s has a key directive, and Java record keys are not generated yet",
			d.GetMeta().GetName())
	}

	name := g.names[d]
	switch {
	case d.GetStructure() != nil:
		fields := d.Fields()
		includes := unlower.Includes(g.Model, fields)
		g.LoseIncludes(name, fields, includes, "record components")
		return g.record(name, d.GetMeta(), fields, "")
	case d.GetEnumeration() != nil:
		if emit.Fielded(d.GetEnumeration()) {
			return g.fieldedEnum(name, d)
		}
		if len(d.Params()) > 0 {
			return "", emit.Lost(emit.LossGeneric, d.GetMeta().GetPosition(), "%s is a generic enum, and Java enums cannot have type parameters", d.GetMeta().GetName())
		}
		return g.fieldlessEnum(name, d)
	case d.GetNewtype() != nil:
		_, err := g.javaType(d.GetNewtype().GetBase(), typeContext{})
		if err != nil {
			return "", err
		}
		meta := d.GetMeta()
		field := &ir.Field{Meta: &ir.Meta{Name: "value", Position: meta.GetPosition()}, Type: d.GetNewtype().GetBase()}
		return g.record(name, meta, []*ir.Field{field}, "")
	}
	return "", nil
}

func (g *generator) record(name string, meta *ir.Meta, fields []*ir.Field, implements string) (string, error) {
	names := make(map[string]bool, len(fields))
	types := make([]string, len(fields))
	componentNames := make([]string, len(fields))
	hasBytes := false
	hasCopiedMap := false
	for i, f := range fields {
		g.LoseOwnedDefault(name, "Java", f)
		fieldName, ok := javaIdentifier(g.FieldName(f, emit.Camel))
		if !ok || reservedRecordAccessor(fieldName) {
			return "", emit.Unsupported(f.GetMeta().GetPosition(), "%q cannot be a Java record component name", fieldName)
		}
		if names[fieldName] {
			return "", emit.Unsupported(f.GetMeta().GetPosition(), "record component %q is declared more than once", fieldName)
		}
		names[fieldName] = true
		componentNames[i] = fieldName
		var err error
		types[i], err = g.javaType(f.GetType(), typeContext{})
		if err != nil {
			return "", err
		}
		hasBytes = hasBytes || g.containsBytes(f.GetType(), map[int32]bool{})
		hasCopiedMap = hasCopiedMap || g.needsMapCopy(f.GetType(), map[int32]bool{})
	}

	var b strings.Builder
	g.doc(&b, meta, "")
	g.deprecated(&b, meta, "")
	fmt.Fprintf(&b, "@javax.annotation.processing.Generated(\"tdl\")\npublic record %s(\n", name)
	for i, f := range fields {
		if reason, ok := emit.Deprecated(f.GetMeta()); ok {
			fmt.Fprintf(&b, "    /** @deprecated %s */\n", javaDocText(reason))
		}
		fmt.Fprintf(&b, "    %s%s %s", g.deprecatedPrefix(f.GetMeta()), types[i], componentNames[i])
		if i+1 < len(fields) {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString(")")
	if implements != "" {
		fmt.Fprintf(&b, " implements %s", implements)
	}
	b.WriteString(" {\n")

	var constructor []string
	for i, f := range fields {
		fieldName := componentNames[i]
		if !g.isNullable(f.GetType()) {
			constructor = append(constructor, fmt.Sprintf("java.util.Objects.requireNonNull(%s, %q);", fieldName, name+"."+fieldName))
		}
		if g.needsCopy(f.GetType(), map[int32]bool{}) {
			constructor = append(constructor, fmt.Sprintf("%s = %s;", fieldName, g.copyExpr(f.GetType(), fieldName, false)))
		}
	}
	if len(constructor) > 0 {
		fmt.Fprintf(&b, "  public %s {\n", name)
		for _, line := range constructor {
			fmt.Fprintf(&b, "    %s\n", line)
		}
		b.WriteString("  }\n")
	}

	if hasBytes {
		for i, f := range fields {
			if g.containsBytes(f.GetType(), map[int32]bool{}) {
				fmt.Fprintf(&b, "\n  public %s %s() {\n    return %s;\n  }\n",
					types[i], componentNames[i], g.copyExpr(f.GetType(), componentNames[i], false))
			}
		}
		g.byteValueMethods(&b, name, componentNames)
	}
	if hasCopiedMap {
		b.WriteString(`
  private static <K, V> java.util.Map<K, V> copyMap(
      java.util.Map<K, V> source,
      java.util.function.Function<? super K, ? extends K> copyKey,
      java.util.function.Function<? super V, ? extends V> copy) {
    var result = new java.util.HashMap<K, V>();
    source.forEach((key, value) ->
        result.put(java.util.Objects.requireNonNull(copyKey.apply(key)), copy.apply(value)));
    return java.util.Collections.unmodifiableMap(result);
  }
`)
	}
	b.WriteString("}\n")
	return b.String(), nil
}

func (g *generator) fieldlessEnum(name string, d *ir.Decl) (string, error) {
	var b strings.Builder
	g.doc(&b, d.GetMeta(), "")
	g.deprecated(&b, d.GetMeta(), "")
	fmt.Fprintf(&b, "@javax.annotation.processing.Generated(\"tdl\")\npublic enum %s {\n", name)
	seen := map[string]bool{}
	variants := d.GetEnumeration().GetVariants()
	for i, v := range variants {
		variantName, ok := javaIdentifier(g.VariantName(v, identity))
		if !ok {
			return "", emit.Unsupported(v.GetMeta().GetPosition(), "%q is not a valid Java enum constant", variantName)
		}
		if seen[variantName] {
			return "", emit.Unsupported(v.GetMeta().GetPosition(), "enum constant %q is declared more than once", variantName)
		}
		seen[variantName] = true
		g.doc(&b, v.GetMeta(), "  ")
		g.deprecated(&b, v.GetMeta(), "  ")
		fmt.Fprintf(&b, "  %s", variantName)
		if i+1 < len(variants) {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	return b.String(), nil
}

func (g *generator) fieldedEnum(name string, d *ir.Decl) (string, error) {
	var b strings.Builder
	g.doc(&b, d.GetMeta(), "")
	g.deprecated(&b, d.GetMeta(), "")
	fmt.Fprintf(&b, "@javax.annotation.processing.Generated(\"tdl\")\npublic sealed interface %s {\n", name)
	seen := map[string]bool{}
	for _, v := range d.GetEnumeration().GetVariants() {
		variantName, ok := javaIdentifier(g.VariantName(v, identity))
		if !ok {
			return "", emit.Unsupported(v.GetMeta().GetPosition(), "%q is not a valid Java variant name", variantName)
		}
		if seen[variantName] {
			return "", emit.Unsupported(v.GetMeta().GetPosition(), "variant %q is declared more than once", variantName)
		}
		seen[variantName] = true
		fields := v.GetFields()
		src, err := g.record(variantName, v.GetMeta(), fields, name)
		if err != nil {
			return "", err
		}
		for _, line := range strings.Split(strings.TrimSuffix(src, "\n"), "\n") {
			b.WriteString("  ")
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	b.WriteString("}\n")
	return b.String(), nil
}

type typeContext struct {
	boxed    bool
	nullable bool
}

func (g *generator) javaType(id *ir.ID, ctx typeContext) (string, error) {
	t := g.Model.Type(id)
	if t == nil {
		return "", emit.Unsupported(nil, "type %s did not resolve", id.GetName())
	}
	if t.GetParam() != nil {
		return "", emit.Lost(emit.LossGeneric, t.GetPosition(), "type parameter %s is not generated yet", t.GetParam().GetName())
	}
	if t.GetUnit() != nil {
		return "", emit.Lost(emit.LossUnit, t.GetPosition(), "unit types are not generated yet")
	}
	if t.GetExtern() != nil {
		return "", emit.Unsupported(t.GetPosition(), "%s is declared in another package, and externs are not generated yet", t.GetExtern().GetName())
	}
	d := g.Model.Decl(t.GetCtor())
	if d == nil {
		return "", emit.Unsupported(t.GetPosition(), "type %s did not resolve", id.GetName())
	}
	if d.GetAlias() != nil {
		if len(t.GetArgs()) != len(d.Params()) {
			return "", emit.Unsupported(t.GetPosition(), "%s takes %d type argument(s), and %d were given", d.GetMeta().GetName(), len(d.Params()), len(t.GetArgs()))
		}
		return g.javaType(d.GetAlias().GetTarget(), ctx)
	}
	name := emit.LastSegment(d.GetMeta().GetName())
	isCollection := d.GetPrimitive() != nil && (name == "List" || name == "Set" || name == "Map")
	if !isCollection && len(t.GetArgs()) != len(d.Params()) {
		return "", emit.Unsupported(t.GetPosition(), "%s takes %d type argument(s), and %d were given", d.GetMeta().GetName(), len(d.Params()), len(t.GetArgs()))
	}

	if d.GetPrimitive() != nil {
		if name == "List" || name == "Set" || name == "Map" {
			return g.collectionType(name, t, ctx)
		}
		typ, primitive, ok := g.primitive(name)
		if !ok {
			return "", emit.Unsupported(t.GetPosition(), "primitive %s has no Java type", name)
		}
		if primitive && (ctx.boxed || ctx.nullable) {
			typ = g.wrapperType(typ)
		}
		if ctx.nullable {
			typ = g.nullableType(typ)
		}
		return typ, nil
	}
	if d.GetUnit() != nil {
		return "", emit.Lost(emit.LossUnit, t.GetPosition(), "%s is a unit, and units are not generated yet", name)
	}
	if d.GetClass() != nil {
		return "", emit.Unsupported(t.GetPosition(), "%s is a class, and classes are not generated yet", name)
	}

	switch {
	case d.GetEnumeration() != nil && (name == "Option" || name == "Nullable") && len(t.GetArgs()) == 1:
		inner := t.GetArgs()[0]
		if name == "Option" {
			typ, err := g.javaType(inner, typeContext{boxed: true})
			if err != nil {
				return "", err
			}
			typ = g.jdkType("Optional", "java.util.Optional") + "<" + typ + ">"
			if ctx.nullable {
				typ = g.nullableType(typ)
			}
			return typ, nil
		}
		return g.javaType(inner, typeContext{boxed: true, nullable: true})
	case d.GetPrimitive() != nil:
		return "", emit.Unsupported(t.GetPosition(), "primitive %s has no Java type", name)
	case d.GetStructure() != nil || d.GetNewtype() != nil || d.GetEnumeration() != nil:
		typeName := g.names[d]
		if typeName == "" {
			typeName = g.DeclName(d, emit.Pascal)
			typeName, _ = javaIdentifier(typeName)
		}
		if ctx.nullable {
			typeName = g.nullableType(typeName)
		}
		return typeName, nil
	}
	return "", emit.Unsupported(t.GetPosition(), "%s has no Java type", name)
}

func (g *generator) collectionType(name string, t *ir.Type, ctx typeContext) (string, error) {
	want := 1
	if name == "Map" {
		want = 2
	}
	if len(t.GetArgs()) != want {
		return "", emit.Unsupported(t.GetPosition(), "%s takes %d type argument(s), and %d were given", name, want, len(t.GetArgs()))
	}
	if name == "Set" && g.containsBytes(t.GetArgs()[0], map[int32]bool{}) {
		return "", emit.Unsupported(t.GetPosition(), "a Set containing bytes cannot preserve Java's array-based element equality")
	}
	if name == "Map" && g.containsBytes(t.GetArgs()[0], map[int32]bool{}) {
		return "", emit.Unsupported(t.GetPosition(), "a Map with byte-containing keys cannot preserve Java's key equality")
	}
	args := make([]string, len(t.GetArgs()))
	for i, arg := range t.GetArgs() {
		typ, err := g.javaType(arg, typeContext{boxed: true})
		if err != nil {
			return "", err
		}
		args[i] = typ
	}
	names := map[string][2]string{
		"List": {"List", "java.util.List"},
		"Set":  {"Set", "java.util.Set"},
		"Map":  {"Map", "java.util.Map"},
	}[name]
	typ := g.jdkType(names[0], names[1]) + "<" + strings.Join(args, ", ") + ">"
	if ctx.nullable {
		typ = g.nullableType(typ)
	}
	return typ, nil
}

func (g *generator) primitive(name string) (string, bool, bool) {
	types := map[string]string{
		"string": "String", "int": "long", "int32": "int", "uint32": "long",
		"int64": "long", "float32": "float", "float64": "double",
		"bool": "boolean", "bytes": "byte[]",
	}
	if typ, ok := types[name]; ok {
		if name == "string" {
			return g.jdkType("String", "java.lang.String"), false, true
		}
		return typ, typ != "byte[]", true
	}
	jdk := map[string][2]string{
		"decimal":  {"BigDecimal", "java.math.BigDecimal"},
		"uint64":   {"BigInteger", "java.math.BigInteger"},
		"uuid":     {"UUID", "java.util.UUID"},
		"instant":  {"Instant", "java.time.Instant"},
		"date":     {"LocalDate", "java.time.LocalDate"},
		"duration": {"Duration", "java.time.Duration"},
	}
	if pair, ok := jdk[name]; ok {
		return g.jdkType(pair[0], pair[1]), false, true
	}
	return "", false, false
}

func (g *generator) wrapperType(typ string) string {
	wrapper := map[string][2]string{
		"long":    {"Long", "java.lang.Long"},
		"int":     {"Integer", "java.lang.Integer"},
		"float":   {"Float", "java.lang.Float"},
		"double":  {"Double", "java.lang.Double"},
		"boolean": {"Boolean", "java.lang.Boolean"},
	}[typ]
	if wrapper[0] == "" {
		return typ
	}
	return g.jdkType(wrapper[0], wrapper[1])
}

func (g *generator) jdkType(simple, qualified string) string {
	if g.localNames[simple] {
		return qualified
	}
	if !strings.HasPrefix(qualified, "java.lang.") {
		g.imports[qualified] = true
	}
	return simple
}

func (g *generator) nullableType(typ string) string {
	if !g.nullMarked {
		return typ
	}
	if strings.HasSuffix(typ, "[]") {
		return strings.TrimSuffix(typ, "[]") + " @org.jspecify.annotations.Nullable []"
	}
	return "@org.jspecify.annotations.Nullable " + typ
}

func (g *generator) isNullable(id *ir.ID) bool {
	d, args := g.resolve(id, map[int32]bool{})
	return d != nil && d.GetEnumeration() != nil && d.GetMeta().GetName() == "Nullable" && len(args) == 1
}

func (g *generator) resolve(id *ir.ID, seen map[int32]bool) (*ir.Decl, []*ir.ID) {
	t := g.Model.Type(id)
	if t == nil || t.GetCtor() == nil || seen[t.GetCtor().GetIndex()] {
		return nil, nil
	}
	d := g.Model.Decl(t.GetCtor())
	if d == nil {
		return nil, nil
	}
	if d.GetAlias() != nil {
		seen[t.GetCtor().GetIndex()] = true
		return g.resolve(d.GetAlias().GetTarget(), seen)
	}
	return d, t.GetArgs()
}

func (g *generator) needsCopy(id *ir.ID, seen map[int32]bool) bool {
	d, args := g.resolve(id, seen)
	if d == nil {
		return false
	}
	name := emit.LastSegment(d.GetMeta().GetName())
	switch {
	case d.GetPrimitive() != nil:
		return name == "bytes" || name == "List" || name == "Set" || name == "Map"
	case d.GetEnumeration() != nil && (name == "Option" || name == "Nullable") && len(args) == 1:
		return g.needsCopy(args[0], seen)
	}
	return false
}

func (g *generator) needsMapCopy(id *ir.ID, seen map[int32]bool) bool {
	d, args := g.resolve(id, seen)
	if d == nil {
		return false
	}
	if d.GetPrimitive() != nil && emit.LastSegment(d.GetMeta().GetName()) == "Map" &&
		len(args) == 2 &&
		(g.needsCopy(args[0], map[int32]bool{}) || g.needsCopy(args[1], map[int32]bool{})) {
		return true
	}
	for _, arg := range args {
		if g.needsMapCopy(arg, seen) {
			return true
		}
	}
	if d.GetNewtype() != nil {
		return g.needsMapCopy(d.GetNewtype().GetBase(), seen)
	}
	return false
}

func (g *generator) copyExpr(id *ir.ID, expr string, nested bool) string {
	d, args := g.resolve(id, map[int32]bool{})
	if d == nil {
		return expr
	}
	name := emit.LastSegment(d.GetMeta().GetName())
	if d.GetAlias() != nil {
		return g.copyExpr(d.GetAlias().GetTarget(), expr, nested)
	}
	if d.GetPrimitive() != nil {
		switch name {
		case "bytes":
			return "(" + expr + " == null ? null : " + expr + ".clone())"
		case "List":
			if len(args) != 1 {
				return expr
			}
			v := "item"
			mapped := g.copyExpr(args[0], v, true)
			if mapped != v {
				return "java.util.Collections.unmodifiableList(" + expr + ".stream().map(" + v + " -> " + mapped + ").toList())"
			}
			if g.nullableElement(args[0]) {
				return "java.util.Collections.unmodifiableList(new java.util.ArrayList<>(" + expr + "))"
			}
			return g.jdkType("List", "java.util.List") + ".copyOf(" + expr + ")"
		case "Set":
			if len(args) != 1 {
				return expr
			}
			mapped := g.copyExpr(args[0], "item", true)
			if mapped != "item" {
				if g.nullableElement(args[0]) {
					return "java.util.Collections.unmodifiableSet(" + expr +
						".stream().map(item -> " + mapped +
						").collect(java.util.stream.Collectors.toCollection(java.util.HashSet::new)))"
				}
				return expr + ".stream().map(item -> " + mapped +
					").collect(java.util.stream.Collectors.toUnmodifiableSet())"
			}
			if g.nullableElement(args[0]) {
				return "java.util.Collections.unmodifiableSet(new java.util.HashSet<>(" + expr + "))"
			}
			return g.jdkType("Set", "java.util.Set") + ".copyOf(" + expr + ")"
		case "Map":
			if len(args) != 2 {
				return expr
			}
			if g.needsCopy(args[0], map[int32]bool{}) || g.needsCopy(args[1], map[int32]bool{}) {
				mappedKey := g.copyExpr(args[0], "key", true)
				mapped := g.copyExpr(args[1], "value", true)
				return "(" + expr + " == null ? null : copyMap(" + expr +
					", key -> " + mappedKey + ", value -> " + mapped + "))"
			}
			if g.nullableElement(args[1]) {
				return "java.util.Collections.unmodifiableMap(new java.util.HashMap<>(" + expr + "))"
			}
			return g.jdkType("Map", "java.util.Map") + ".copyOf(" + expr + ")"
		}
	}
	if d.GetEnumeration() != nil && (name == "Option" || name == "Nullable") && len(args) == 1 {
		if name == "Nullable" {
			return "(" + expr + " == null ? null : " + g.copyExpr(args[0], expr, nested) + ")"
		}
		inner := g.copyExpr(args[0], "value", false)
		if inner == "value" {
			return expr
		}
		return expr + ".map(value -> " + inner + ")"
	}
	return expr
}

func (g *generator) nullableElement(id *ir.ID) bool {
	d, args := g.resolve(id, map[int32]bool{})
	return d != nil && d.GetEnumeration() != nil &&
		emit.LastSegment(d.GetMeta().GetName()) == "Nullable" &&
		len(args) == 1
}

func (g *generator) containsBytes(id *ir.ID, seen map[int32]bool) bool {
	d, args := g.resolve(id, seen)
	if d == nil {
		return false
	}
	name := emit.LastSegment(d.GetMeta().GetName())
	if d.GetPrimitive() != nil && name == "bytes" {
		return true
	}
	for _, arg := range args {
		if g.containsBytes(arg, seen) {
			return true
		}
	}
	if d.GetNewtype() != nil {
		return g.containsBytes(d.GetNewtype().GetBase(), seen)
	}
	if d.GetAlias() != nil {
		return g.containsBytes(d.GetAlias().GetTarget(), seen)
	}
	return false
}

func (g *generator) byteValueMethods(b *strings.Builder, name string, fields []string) {
	b.WriteString("\n  @Override\n  public boolean equals(Object other) {\n")
	fmt.Fprintf(b, "    if (this == other) return true;\n    if (!(other instanceof %s that)) return false;\n", name)
	var comparisons []string
	for _, f := range fields {
		comparisons = append(comparisons, fmt.Sprintf("deepEquals(%s, that.%s)", f, f))
	}
	if len(comparisons) == 0 {
		b.WriteString("    return true;\n")
	} else {
		fmt.Fprintf(b, "    return %s;\n", strings.Join(comparisons, " && "))
	}
	b.WriteString("  }\n")

	b.WriteString("\n  @Override\n  public int hashCode() {\n")
	var hashes []string
	for _, f := range fields {
		hashes = append(hashes, "deepHash("+f+")")
	}
	fmt.Fprintf(b, "    return java.util.Objects.hash(%s);\n  }\n", strings.Join(hashes, ", "))

	fmt.Fprintf(b, "\n  @Override\n  public %s toString() {\n", g.jdkType("String", "java.lang.String"))
	fmt.Fprintf(b, "    return %q", name+"[")
	for i, f := range fields {
		if i > 0 {
			fmt.Fprintf(b, " + %q", ", ")
		}
		fmt.Fprintf(b, " + %q + deepString(%s)", f+"=", f)
	}
	b.WriteString(" + \"]\";\n  }\n")

	b.WriteString(`
  private static boolean deepEquals(Object left, Object right) {
    if (left == right) return true;
    if (left == null || right == null) return false;
    if (left instanceof byte[] a && right instanceof byte[] b) return java.util.Arrays.equals(a, b);
    if (left instanceof java.util.Optional<?> a && right instanceof java.util.Optional<?> b) {
      return a.isEmpty() ? b.isEmpty() : b.isPresent() && deepEquals(a.get(), b.get());
    }
    if (left instanceof java.util.List<?> a && right instanceof java.util.List<?> b) {
      if (a.size() != b.size()) return false;
      for (int i = 0; i < a.size(); i++) if (!deepEquals(a.get(i), b.get(i))) return false;
      return true;
    }
    if (left instanceof java.util.Set<?> a && right instanceof java.util.Set<?> b) {
      if (a.size() != b.size()) return false;
      var unmatched = new java.util.ArrayList<>(b);
      for (Object value : a) {
        int match = -1;
        for (int i = 0; i < unmatched.size(); i++) {
          if (deepEquals(value, unmatched.get(i))) {
            match = i;
            break;
          }
        }
        if (match < 0) return false;
        unmatched.remove(match);
      }
      return true;
    }
    if (left instanceof java.util.Map<?, ?> a && right instanceof java.util.Map<?, ?> b) {
      if (a.size() != b.size()) return false;
      var unmatched = new java.util.ArrayList<>(b.entrySet());
      for (var entry : a.entrySet()) {
        int match = -1;
        for (int i = 0; i < unmatched.size(); i++) {
          var candidate = unmatched.get(i);
          if (deepEquals(entry.getKey(), candidate.getKey()) &&
              deepEquals(entry.getValue(), candidate.getValue())) {
            match = i;
            break;
          }
        }
        if (match < 0) return false;
        unmatched.remove(match);
      }
      return true;
    }
    return left.equals(right);
  }

  private static int deepHash(Object value) {
    if (value == null) return 0;
    if (value instanceof byte[] bytes) return java.util.Arrays.hashCode(bytes);
    if (value instanceof java.util.Optional<?> optional) return optional.map(Record::deepHash).orElse(0);
    if (value instanceof java.util.List<?> list) {
      int result = 1;
      for (Object element : list) result = 31 * result + deepHash(element);
      return result;
    }
    if (value instanceof java.util.Set<?> set) {
      int result = 0;
      for (Object element : set) result += deepHash(element);
      return result;
    }
    if (value instanceof java.util.Map<?, ?> map) {
      int result = 0;
      for (var entry : map.entrySet()) result += deepHash(entry.getKey()) ^ deepHash(entry.getValue());
      return result;
    }
    return value.hashCode();
  }

  private static java.lang.String deepString(Object value) {
    if (value instanceof byte[] bytes) return java.util.Arrays.toString(bytes);
    if (value instanceof java.util.Optional<?> optional) {
      return optional.isEmpty() ? "Optional.empty" : "Optional[" + deepString(optional.get()) + "]";
    }
    if (value instanceof java.util.Collection<?> collection) {
      return collection.stream().map(Record::deepString).collect(java.util.stream.Collectors.joining(", ", "[", "]"));
    }
    if (value instanceof java.util.Map<?, ?> map) {
      return map.entrySet().stream()
          .map(entry -> deepString(entry.getKey()) + "=" + deepString(entry.getValue()))
          .collect(java.util.stream.Collectors.joining(", ", "{", "}"));
    }
    return java.lang.String.valueOf(value);
  }
`)
	// The method references above use Record as the enclosing class name.
	body := b.String()
	body = strings.ReplaceAll(body, "Record::deepHash", name+"::deepHash")
	body = strings.ReplaceAll(body, "Record::deepString", name+"::deepString")
	body = strings.ReplaceAll(body, "private static String deepString", "private static java.lang.String deepString")
	b.Reset()
	b.WriteString(body)
}

func (g *generator) source(filename, body string, imports map[string]bool) *plugin.File {
	var b strings.Builder
	b.WriteString("// Code generated by tdl. DO NOT EDIT.\n")
	fmt.Fprintf(&b, "package %s;\n", g.pkg)
	paths := slices.Sorted(maps.Keys(imports))
	if len(paths) > 0 {
		b.WriteString("\n")
		for _, path := range paths {
			fmt.Fprintf(&b, "import %s;\n", path)
		}
	}
	b.WriteString("\n")
	b.WriteString(body)
	return &plugin.File{Path: pathJoin(g.pkgPath, filename), Content: []byte(b.String())}
}

func (g *generator) packageInfo() *plugin.File {
	var b strings.Builder
	b.WriteString("// Code generated by tdl. DO NOT EDIT.\n")
	g.doc(&b, &ir.Meta{Doc: g.Model.GetDoc()}, "")
	if g.nullMarked {
		b.WriteString("@org.jspecify.annotations.NullMarked\n")
	}
	fmt.Fprintf(&b, "package %s;\n", g.pkg)
	return &plugin.File{Path: pathJoin(g.pkgPath, "package-info.java"), Content: []byte(b.String())}
}

func (g *generator) doc(b *strings.Builder, meta *ir.Meta, indent string) {
	lines := emit.Doc(meta)
	reason, deprecated := emit.Deprecated(meta)
	if len(lines) == 0 && !deprecated {
		return
	}
	fmt.Fprintf(b, "%s/**\n", indent)
	for _, line := range lines {
		fmt.Fprintf(b, "%s * %s\n", indent, javaDocText(line))
	}
	if deprecated {
		if len(lines) > 0 {
			fmt.Fprintf(b, "%s *\n", indent)
		}
		fmt.Fprintf(b, "%s * @deprecated %s\n", indent, javaDocText(reason))
	}
	fmt.Fprintf(b, "%s */\n", indent)
}

func (g *generator) deprecated(b *strings.Builder, meta *ir.Meta, indent string) {
	if _, ok := emit.Deprecated(meta); ok {
		fmt.Fprintf(b, "%s@Deprecated\n", indent)
	}
}

func (g *generator) deprecatedPrefix(meta *ir.Meta) string {
	if _, ok := emit.Deprecated(meta); ok {
		return "@Deprecated "
	}
	return ""
}

func javaDocText(s string) string {
	return strings.ReplaceAll(s, "*/", "*&#47;")
}

func javaPackage(pkg string) (string, error) {
	parts := strings.Split(pkg, ".")
	for i, part := range parts {
		name, ok := javaIdentifier(part)
		if !ok {
			return "", fmt.Errorf("segment %q is not a Java identifier", part)
		}
		parts[i] = name
	}
	return strings.Join(parts, "."), nil
}

func javaIdentifier(name string) (string, bool) {
	if name == "" {
		return "", false
	}
	for i, r := range name {
		if i == 0 {
			if !(unicode.IsLetter(r) || r == '_' || r == '$') {
				return name, false
			}
		} else if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$') {
			return name, false
		}
	}
	if javaKeywords[name] {
		return name + "_", true
	}
	return name, true
}

func identity(s string) string { return s }

func reservedRecordAccessor(name string) bool {
	switch name {
	case "clone", "equals", "finalize", "hashCode", "toString", "getClass", "notify", "notifyAll", "wait":
		return true
	default:
		return false
	}
}

func pathJoin(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

var javaKeywords = map[string]bool{
	"abstract": true, "assert": true, "boolean": true, "break": true, "byte": true,
	"case": true, "catch": true, "char": true, "class": true, "const": true,
	"continue": true, "default": true, "do": true, "double": true, "else": true,
	"enum": true, "extends": true, "final": true, "finally": true, "float": true,
	"for": true, "goto": true, "if": true, "implements": true, "import": true,
	"instanceof": true, "int": true, "interface": true, "long": true, "native": true,
	"new": true, "package": true, "private": true, "protected": true, "public": true,
	"return": true, "short": true, "static": true, "strictfp": true, "super": true,
	"switch": true, "synchronized": true, "this": true, "throw": true, "throws": true,
	"transient": true, "try": true, "void": true, "volatile": true, "while": true,
	"true": true, "false": true, "null": true, "_": true, "exports": true,
	"module": true, "open": true, "opens": true, "provides": true, "requires": true,
	"record": true, "sealed": true, "permits": true, "yield": true, "var": true,
	"when": true, "transitive": true, "to": true, "uses": true, "with": true,
}
