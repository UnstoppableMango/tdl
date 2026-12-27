// Package nix generates nixpkgs lib.types option types from a resolved
// model. A value of a generated type is the JSON wire convention, so
// builtins.toJSON writes what the other JSON targets read.
package nix

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// Name names this backend in a target block and as tdl-gen-nix.
const Name = "nix"

// Backend implements [plugin.Backend].
type Backend struct{}

func (Backend) Describe() plugin.Description {
	str := []ir.LiteralKind{ir.LiteralKind_LITERAL_KIND_STRING}
	return plugin.Description{
		Name:    Name,
		Version: "0.1.0",
		Reuse:   true,
		Directives: []*plugin.DirectiveSpec{
			// A declaration's attribute in the file's set. On a field it
			// renames the attribute and warns, since wire renames a JSON key.
			{Name: "name", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.OnMembers()},
			// The attribute a fielded enum's variants are told apart by.
			{Name: "discriminant", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnBlock, plugin.OnDecl)},
			// A field's attribute and a variant's tag on the wire.
			{Name: "wire", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnField, plugin.OnVariant)},
			// The file's path under out.
			{Name: "file", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnBlock)},
			// A struct accepts attributes it does not declare; on the block, every struct.
			{Name: "open", Placements: plugin.On(plugin.OnBlock, plugin.OnDecl)},
			// A Nix expression, with lib in scope, in place of the generated type.
			{Name: "foreign", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnDecl)},
		},
	}
}

var ident = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_'-]*$`)

// keywords cannot name a binding.
var keywords = []string{"assert", "else", "if", "in", "inherit", "let", "or", "rec", "then", "with"}

// identifier reports whether s can be a Nix binding.
func identifier(s string) bool { return ident.MatchString(s) && !slices.Contains(keywords, s) }

// helper is a binding the file declares when a type uses it.
type helper struct{ name, text string }

// helpers is every helper, in the order the file declares them.
var helpers = []helper{
	{"after", afterHelper},
	{"struct", structHelper},
	{"open", openHelper},
	{"optional", optionalHelper},
	{"nullable", "  nullable = type: types.nullOr type // { emptyValue = { }; };\n"},
	{"opaque", opaqueHelper},
	{"duration", durationHelper},
	{"set", setHelper},
	{"taggedUnion", taggedUnionHelper},
	{"checked", checkedHelper},
	{"keyed", "  keyed = key: value: types.addCheck (types.attrsOf value) (m: lib.all key.check (lib.attrNames m));\n"},
}

// reserved is what a declaration cannot be bound as, since the file binds
// it, or a helper reads it.
func reserved(name string) bool {
	return slices.Contains([]string{"lib", "types", "mkOption", "builtins"}, name) ||
		slices.ContainsFunc(helpers, func(h helper) bool { return h.name == name })
}

type generator struct {
	*emit.Session

	// used is the helpers the declaration being rendered uses.
	used map[string]bool

	// current is the struct being rendered, and rendering the declaration.
	current, rendering *ir.Decl

	// aliases is the binding of each alias the file binds.
	aliases map[*ir.Decl]string

	// path is the file's path under out.
	path string
}

// Generate returns one .nix file: a function of lib returning an attribute
// set of option types, one per declaration, with aliases bound beside them.
func (Backend) Generate(_ context.Context, req *plugin.Request) (*plugin.Response, error) {
	g := &generator{Session: emit.NewSession(req, "Nix"), aliases: map[*ir.Decl]string{}}
	g.Generics, g.Externs = true, true
	g.path = g.file(req.GetModel().GetPackage(), nil)
	if f, ok := g.Block("file"); ok {
		g.path = f.GetArgs()[0].GetText()
	}
	own := g.Own()
	text := map[*ir.Decl]string{}
	used := map[*ir.Decl]map[string]bool{}
	skipped := map[*ir.Decl]bool{}
	// Aliases go first, so a declaration names the ones bound. One that
	// cannot be bound, or whose name another declaration takes, is
	// expanded where used instead.
	isAlias := func(d *ir.Decl) bool { return d.GetAlias() != nil }
	taken := map[string]bool{}
	for _, d := range own {
		taken[g.attr(d)] = taken[g.attr(d)] || !isAlias(d)
	}
	order := slices.Clone(own)
	slices.SortStableFunc(order, func(a, b *ir.Decl) int { return cmp.Compare(boolInt(!isAlias(a)), boolInt(!isAlias(b))) })
	for _, d := range order {
		mark := len(g.Diags)
		g.used = map[string]bool{}
		s, err := g.decl(d)
		switch {
		case isAlias(d) && (err != nil || taken[g.attr(d)]):
			g.Diags = g.Diags[:mark]
			continue
		case err != nil:
			g.Diags = g.Diags[:mark]
			g.Skip(err)
			skipped[d] = true
			continue
		case isAlias(d) && s != "":
			g.aliases[d] = g.attr(d)
			taken[g.attr(d)] = true
		}
		text[d], used[d] = s, g.used
	}
	g.Cascade(own, skipped)
	// A name goes to the first declaration still generated, and a later
	// one taking it is skipped with what names it.
	names := map[string]string{}
	for _, d := range own {
		if skipped[d] || text[d] == "" {
			continue
		}
		attr, name := g.attr(d), d.GetMeta().GetName()
		if other, ok := names[attr]; ok {
			g.Skip(emit.Unsupported(d.GetMeta().GetPosition(), "%s would be bound as %s, and %s already is", name, attr, other))
			skipped[d] = true
			continue
		}
		names[attr] = name
	}
	g.Cascade(own, skipped)
	// An alias naming a skipped declaration is dropped, as is everything
	// naming it, which Cascade has already skipped.
	for d := range g.aliases {
		if slices.ContainsFunc(g.TypeReferences(d.GetAlias().GetTarget()), func(r *ir.Decl) bool { return skipped[r] }) {
			skipped[d] = true
		}
	}

	var body, exported []string
	helped := map[string]bool{}
	for _, d := range own {
		if !skipped[d] && text[d] != "" {
			body = append(body, text[d])
			maps.Copy(helped, used[d])
			exported = append(exported, g.attr(d))
		}
	}
	if len(exported) == 0 {
		return g.Response(nil), nil
	}

	var b strings.Builder
	b.WriteString("# Code generated by tdl. DO NOT EDIT.\n{ lib }:\nlet\n  inherit (lib) types mkOption;\n")
	for _, h := range helpers {
		if helped[h.name] {
			b.WriteString(h.text)
		}
	}
	b.WriteString("\n" + strings.Join(body, "\n"))
	b.WriteString("in\n{\n  inherit\n    " + strings.Join(exported, "\n    ") + "\n    ;\n}\n")

	return g.Response([]*plugin.File{{Path: g.path, Content: []byte(b.String())}}), nil
}

// decl renders one declaration's binding, or "" for one that declares
// nothing.
func (g *generator) decl(d *ir.Decl) (string, error) {
	pos, name := d.GetMeta().GetPosition(), d.GetMeta().GetName()
	if d.GetAlias() == nil || len(d.Params()) > 0 {
		if ok, err := g.DeclaresLossy(d, func(*ir.ID) {}); !ok {
			return "", err
		}
	}
	e := d.GetEnumeration()
	attr := g.attr(d)
	switch {
	case !identifier(attr):
		return "", emit.Unsupported(pos, "%s would be bound as %q, which is not a Nix identifier", name, attr)
	case reserved(attr):
		return "", emit.Unsupported(pos, "%s would be bound as %s, which the file binds itself", name, attr)
	}
	g.LoseConforms(d, "Nix")
	g.rendering = d

	var b strings.Builder
	comment(&b, "  ", d.GetMeta())
	if expr, ok := g.Text(d.GetDirectives(), "foreign"); ok {
		fmt.Fprintf(&b, "  %s = %s;\n", attr, expr)
		cs := slices.Clone(d.GetNewtype().GetValueConstraints())
		for _, f := range d.Fields() {
			cs = append(cs, f.GetConstraints()...)
		}
		for _, c := range cs {
			g.Lossy(emit.LossConstraint, c.GetPosition(), "%s is foreign, so %s is not checked", name, emit.ConstraintText(c))
		}
		return b.String(), nil
	}
	lambda, err := g.lambda(d)
	if err != nil {
		return "", err
	}
	head := b.Len() + len("  "+attr+" =")
	switch {
	case d.GetAlias() != nil:
		err = g.alias(&b, d, attr)
	case d.GetNewtype() != nil:
		err = g.newtype(&b, d, attr)
	case e != nil:
		if g.Tagged(d.GetDirectives(), "open") {
			g.Warn(emit.Unsupported(pos, "%s is an enum, and only a struct is open", name))
		}
		err = g.enum(&b, d, attr)
	default:
		err = g.structure(&b, d, attr)
	}
	if err != nil {
		return "", err
	}
	g.WarnConstraints(d)
	text, body := b.String()[:head], b.String()[head:]
	switch {
	case lambda == "":
		return b.String(), nil
	case strings.HasPrefix(body, "\n"):
		// The body is already on lines of its own, below the binding.
		return text + "\n    " + strings.TrimSuffix(lambda, " ") + body, nil
	case !strings.Contains(strings.TrimSuffix(body, "\n"), "\n"):
		return text + " " + lambda + strings.TrimPrefix(body, " "), nil
	}
	// nixfmt puts a function's arguments, and then its body, on lines of
	// their own when the body spans lines.
	body = strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(body, " "), "\n"), "\n", "\n  ")
	return text + "\n    " + strings.TrimSuffix(lambda, " ") + "\n    " + body + "\n", nil
}

// boolInt is 1 for true.
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// attr is a declaration's attribute in the file's set.
func (g *generator) attr(d *ir.Decl) string {
	return g.DeclName(d, func(s string) string { return s })
}

// enum renders an enum whose variants carry no fields as the enum of its
// wire values.
func (g *generator) enum(b *strings.Builder, d *ir.Decl, attr string) error {
	if err := g.CheckTags(d); err != nil {
		return err
	}
	if emit.Fielded(d.GetEnumeration()) {
		return g.tagged(b, d, attr)
	}
	variants := d.GetEnumeration().GetVariants()
	if len(variants) == 0 {
		fmt.Fprintf(b, "  %s = types.enum [ ];\n", attr)
		return nil
	}
	fmt.Fprintf(b, "  %s = types.enum [\n", attr)
	for _, v := range variants {
		comment(b, "    ", v.GetMeta())
		fmt.Fprintf(b, "    %s\n", str(g.Tag(v)))
	}
	b.WriteString("  ];\n")
	return nil
}

// description is a node's doc comment and deprecation, as an option's
// description.
func description(m *ir.Meta) string {
	lines := emit.Doc(m)
	if reason, ok := emit.Deprecated(m); ok {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		if reason == "" {
			lines = append(lines, "Deprecated.")
		} else {
			lines = append(lines, "Deprecated: "+reason)
		}
	}
	return strings.Join(lines, "\n")
}

// comment writes a node's description as # lines.
func comment(b *strings.Builder, indent string, m *ir.Meta) {
	doc := description(m)
	if doc == "" {
		return
	}
	for line := range strings.SplitSeq(doc, "\n") {
		fmt.Fprintf(b, "%s%s\n", indent, strings.TrimRight("# "+line, " "))
	}
}

// str is a Nix string literal.
func str(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "${", `\${`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}
