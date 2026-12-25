package salesforce

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/lex"
	"github.com/unstoppablemango/tdl/plugin"
)

// formulaString escapes a Text default as a formula's string literal.
var formulaString = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)

// defaultValue writes a field's default as the field type takes one: a
// Checkbox's bool, a number field's number, a Text field's string, and a
// picklist's value. Any other warns and the field is written without it.
func (g *generator) defaultValue(what string, f *ir.Field, fld *customField) {
	def := f.GetDefaultValue()
	if def == nil {
		return
	}
	kind, text := def.GetKind(), def.GetText()
	switch {
	case fld.Type == "Checkbox" && kind == ir.LiteralKind_LITERAL_KIND_BOOL,
		numeric(fld.Type) && kind == ir.LiteralKind_LITERAL_KIND_INT,
		numeric(fld.Type) && kind == ir.LiteralKind_LITERAL_KIND_FLOAT && fld.Scale != nil && *fld.Scale > 0:
		fld.DefaultValue = text
		return
	case fld.Type == "Text" && kind == ir.LiteralKind_LITERAL_KIND_STRING:
		fld.DefaultValue = `"` + formulaString.Replace(text) + `"`
		return
	case fld.Type == "Picklist" && kind == ir.LiteralKind_LITERAL_KIND_NAME:
		for i, v := range fld.ValueSet.Definition.Values {
			if v.FullName == text {
				fld.ValueSet.Definition.Values[i].Default = true
				return
			}
		}
	}
	// The mixin a field was copied from warns for it.
	if f.GetIncludedFrom() == nil {
		g.Lossy(emit.LossDefault, cmp.Or(def.GetPosition(), f.GetMeta().GetPosition()),
			"%s's default %s is not written, since a %s field does not take it", what, def.Source(), fld.Type)
	}
}

var (
	intDefault     = regexp.MustCompile(`^` + lex.IntPattern + `$`)
	decimalDefault = regexp.MustCompile(`^` + lex.FloatPattern + `$`)
)

// defaultOf reads a field's default back, warning about one that is a
// formula, or nil when it has none.
func (r *reader) defaultOf(cf *customField, f *plugin.File, typ *ast.TypeRef, what string) *ast.Literal {
	def := cf.DefaultValue
	var lit *ast.Literal
	switch {
	case cf.Type == "Picklist":
		for _, v := range cf.ValueSet.Definition.Values {
			if v.Default && lit == nil {
				lit = &ast.Literal{Kind: ast.LitName, Text: v.FullName}
			} else if v.Default {
				r.Warn(emit.LossDefault, at(f, "default"), "%s defaults to %s too, which is not read", what, v.FullName)
			}
		}
		return lit
	case cf.Type == "MultiselectPicklist":
		for _, v := range cf.ValueSet.Definition.Values {
			if v.Default {
				r.Warn(emit.LossDefault, at(f, "default"), "%s defaults to %s, which is not read", what, v.FullName)
			}
		}
		return nil
	case def == "", cf.Type == "Checkbox" && def == "false":
		return nil
	case cf.Type == "Checkbox" && def == "true":
		lit = &ast.Literal{Kind: ast.LitBool, Text: def}
	case numeric(cf.Type) && intDefault.MatchString(def):
		lit = &ast.Literal{Kind: ast.LitInt, Text: def}
	case numeric(cf.Type) && typ.N == "decimal" && decimalDefault.MatchString(def):
		lit = &ast.Literal{Kind: ast.LitFloat, Text: def}
	case cf.Type == "Text" && strings.HasPrefix(def, `"`):
		if s, err := strconv.Unquote(def); err == nil {
			lit = &ast.Literal{Kind: ast.LitString, Text: s}
		}
	}
	if lit == nil {
		r.Warn(emit.LossDefault, at(f, "defaultValue"), "%s defaults to %s, which is not read", what, def)
	}
	return lit
}
