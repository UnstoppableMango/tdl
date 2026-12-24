package nix

import (
	"cmp"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/ir"
)

// intRanges bounds each integer primitive's option type.
var intRanges = map[string][2]int64{
	"int32":  {math.MinInt32, math.MaxInt32},
	"uint32": {0, math.MaxUint32},
	"uint64": {0, math.MaxInt64},
}

// defaultValue is a field's default as a Nix value, checked against the
// field's type r, since a default the type refuses fails every
// evaluation leaving the field unset. One that cannot be written warns
// and is left out.
func (g *generator) defaultValue(owner string, f *ir.Field, r *emit.Ref, optional bool) (string, bool) {
	def := f.GetDefaultValue()
	if def == nil {
		return "", false
	}
	v, why := g.value(r, def, "      ")
	if why == "" {
		why = g.refused(r, f.GetConstraints(), def)
	}
	if optional {
		why = "the field may be left out, and a default would make its value always hold it"
	}
	if why != "" {
		// The mixin a field was copied from warns for it.
		if f.GetIncludedFrom() == nil {
			g.Lossy(emit.LossDefault, cmp.Or(def.GetPosition(), f.GetMeta().GetPosition()),
				"%s.%s's default %s is not written: %s", owner, f.GetMeta().GetName(), def.Source(), why)
		}
		return "", false
	}
	return v, true
}

// value is a literal as a Nix value of r's type, at indent, or why the
// type refuses it.
func (g *generator) value(r *emit.Ref, l *ir.Literal, indent string) (string, string) {
	kind, text := l.GetKind(), l.GetText()
	switch r.Form {
	case emit.Option, emit.Nullable:
		return g.value(r.Elem, l, indent)
	case emit.List, emit.Set:
		if kind != ir.LiteralKind_LITERAL_KIND_LIST {
			return "", "it is not a list"
		}
		items := make([]string, len(l.GetItems()))
		seen := map[string]bool{}
		for i, item := range l.GetItems() {
			v, why := g.value(r.Elem, item, indent+"  ")
			if why != "" {
				return "", why
			}
			if r.Form == emit.Set && seen[v] {
				return "", "it holds " + item.Source() + " twice, and a set holds each element once"
			}
			seen[v] = true
			if strings.HasPrefix(v, "-") {
				v = "(" + v + ")"
			}
			items[i] = v
		}
		switch len(items) {
		case 0:
			return "[ ]", ""
		case 1:
			return "[ " + items[0] + " ]", ""
		}
		return "[\n" + indent + "  " + strings.Join(items, "\n"+indent+"  ") + "\n" + indent + "]", ""
	case emit.Named:
		d := r.Decl
		switch e := d.GetEnumeration(); {
		case d.GetNewtype() != nil:
			base, err := g.Resolve(d.GetNewtype().GetBase())
			if err != nil {
				return "", err.Error()
			}
			if why := g.refused(base, d.GetNewtype().GetValueConstraints(), l); why != "" {
				return "", why
			}
			return g.value(base, l, indent)
		case e != nil && !emit.Fielded(e) && kind == ir.LiteralKind_LITERAL_KIND_NAME:
			return str(g.TagOf(d, text)), ""
		case e != nil && !emit.Fielded(e):
			return "", "it is not a variant of " + d.GetMeta().GetName()
		}
		return "", "it is on " + d.GetMeta().GetName() + ", which no literal can hold"
	case emit.Map:
		return "", "it is not a map"
	case emit.Prim:
	default:
		return "", "no literal holds a value of its type"
	}

	isStr := kind == ir.LiteralKind_LITERAL_KIND_STRING
	switch name := r.Name; name {
	case "string":
		if isStr {
			return str(text), ""
		}
		return "", "it is not a string"
	case "bool":
		if kind == ir.LiteralKind_LITERAL_KIND_BOOL {
			return text, ""
		}
		return "", "it is not a bool"
	case "int", "int64", "int32", "uint32", "uint64":
		n, err := strconv.ParseInt(text, 10, 64)
		if kind != ir.LiteralKind_LITERAL_KIND_INT || err != nil {
			return "", "it is not an integer a Nix int holds"
		}
		if b, ok := intRanges[name]; ok && (n < b[0] || n > b[1]) {
			return "", "it is out of " + name + "'s range"
		}
		return strconv.FormatInt(n, 10), ""
	case "float32", "float64":
		f, err := strconv.ParseFloat(text, 64)
		if (kind != ir.LiteralKind_LITERAL_KIND_INT && kind != ir.LiteralKind_LITERAL_KIND_FLOAT) || err != nil || math.IsInf(f, 0) {
			return "", "it is not a finite number"
		}
		if name == "float32" && math.Abs(f) > math.MaxFloat32 {
			return "", "it is out of float32's range"
		}
		return float(f), ""
	case "decimal":
		isStr = isStr || kind == ir.LiteralKind_LITERAL_KIND_INT || kind == ir.LiteralKind_LITERAL_KIND_FLOAT
	}
	form, ok := wireForms[r.Name]
	if !ok {
		return "", "it is on " + r.Name + ", which has no Nix type"
	}
	if !isStr || !regexp.MustCompile(`^(?:`+form+`)$`).MatchString(text) ||
		(r.Name == "duration" && (text == "P" || strings.HasSuffix(text, "T"))) {
		return "", "it is not a " + r.Name + " string"
	}
	return str(text), ""
}

// float is a number as a Nix literal: an int when it is a whole one an int
// holds exactly, else a float, which Nix spells with a point.
func float(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1<<53 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if !strings.Contains(s, ".") {
		s = strings.Replace(s, "e", ".0e", 1)
	}
	return s
}
