package nix

import (
	"fmt"
	"strings"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/ir"
)

// taggedUnionHelper is a type choosing one of variants, submodules keyed
// by tag, by a value's key attribute, as the JSON wire convention tags a
// fielded enum's variants. Each variant's own key option holds only its
// tag, so definitions naming two variants are refused.
const taggedUnionHelper = `  taggedUnion =
    name: key: variants:
    let
      tag = v: v.${key} or null;
    in
    types.mkOptionType {
      inherit name;
      description = "${name}, told apart by ${key}";
      check =
        v:
        builtins.isAttrs v && builtins.isString (tag v) && variants ? ${tag v} && variants.${tag v}.check v;
      merge = loc: defs: variants.${tag (lib.head defs).value}.merge loc defs;
    };
`

// tagged renders an enum whose variants carry fields as a taggedUnion of
// one struct per variant, each holding the discriminant.
func (g *generator) tagged(b *strings.Builder, d *ir.Decl, attr string) error {
	g.used["taggedUnion"] = true
	g.current = d
	disc := g.Discriminant(d)
	fmt.Fprintf(b, "  %s = taggedUnion %s %s {\n", attr, str(attr), str(disc))
	for _, v := range d.GetEnumeration().GetVariants() {
		tag := g.Tag(v)
		first := fmt.Sprintf("    %s = mkOption {\n      type = types.enum [ %s ];\n    };\n", key(disc), str(tag))
		expr, err := g.submodule(emit.LastSegment(d.GetMeta().GetName())+"."+v.GetMeta().GetName(), first, v.GetFields(), map[string]bool{disc: true})
		if err != nil {
			return err
		}
		comment(b, "    ", v.GetMeta())
		fmt.Fprintf(b, "    %s = %s;\n", key(tag), strings.ReplaceAll(expr, "\n", "\n  "))
	}
	b.WriteString("  };\n")
	return nil
}
