package nix

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/ir"
)

// checkedHelper adds a check to a type for each constraint its argument
// names. A length counts a string's code points, the bytes that are not
// UTF-8 continuation bytes (0x80 to 0xBF); no Nix string spells one, so a
// byte past DEL is compared with U+0080, whose first byte is 0xC2.
const checkedHelper = `  checked =
    c:
    let
      del = builtins.fromJSON ''"\u007f"'';
      u80 = builtins.fromJSON ''"\u0080"'';
      starts = b: b <= del || b + u80 > u80;
      codePoints = s: lib.count starts (lib.stringToCharacters s);
      size =
        x:
        if builtins.isString x then
          codePoints x
        else if builtins.isAttrs x then
          builtins.length (builtins.attrNames x)
        else
          builtins.length x;
    in
    lib.foldl' types.addCheck c.type (
      lib.optional (c ? min) (x: x >= c.min)
      ++ lib.optional (c ? max) (x: x <= c.max)
      ++ lib.optional (c ? minLength) (x: size x >= c.minLength)
      ++ lib.optional (c ? maxLength) (x: size x <= c.maxLength)
      ++ lib.optional (c ? matches) (x: builtins.match c.matches x != null)
      ++ lib.optional (c ? oneOf) (x: builtins.elem x c.oneOf)
      ++ lib.optional (c.unique or false) lib.allUnique
    );
`

// constrain is t, the type of r, checked by each of cs it can state. A
// constraint inherited from a newtype is already that newtype's check;
// one with no check warns. The text is unindented past its first line.
func (g *generator) constrain(subject string, r *emit.Ref, t string, cs []*ir.Constraint) string {
	x, err := g.Expand(r)
	if err != nil {
		return t
	}
	var keys []string
	vals := map[string]string{}
	set := func(c *ir.Constraint, key, val string) {
		if _, ok := vals[key]; ok {
			g.Lossy(emit.LossConstraint, c.GetPosition(), "%s: %s is not checked: another constraint states %s", subject, emit.ConstraintText(c), key)
			return
		}
		keys = append(keys, key)
		vals[key] = val
	}
	for _, c := range cs {
		if g.Enforced(c) {
			continue
		}
		g.Enforce(c)
		if c.GetFrom() != nil {
			continue
		}
		if why := g.check(x, c, set); why != "" {
			g.Lossy(emit.LossConstraint, c.GetPosition(), "%s: %s is not checked: %s", subject, emit.ConstraintText(c), why)
		}
	}
	switch {
	case len(keys) == 0:
		return t
	case len(keys) == 2 && between[t] != "" && vals["min"] != "" && vals["max"] != "" && lessEq(vals["min"], vals["max"]):
		return between[t] + " " + num(vals["min"]) + " " + num(vals["max"])
	case len(keys) == 1 && keys[0] == "oneOf" && r.Form == emit.Prim:
		return "types.enum " + strings.ReplaceAll(vals["oneOf"], "\n  ", "\n")
	}
	g.used["checked"] = true
	var b strings.Builder
	fmt.Fprintf(&b, "checked {\n  type = %s;\n", t)
	for _, k := range keys {
		fmt.Fprintf(&b, "  %s = %s;\n", k, vals[k])
	}
	b.WriteString("}")
	return b.String()
}

// check states one constraint on a value of x through set, or says why it
// cannot.
func (g *generator) check(x *emit.Ref, c *ir.Constraint, set func(*ir.Constraint, string, string)) string {
	args := c.GetArgs()
	switch c.GetName() {
	case "min", "max":
		if x.Form != emit.Prim || !isNumeric(x.Name) {
			return "Nix checks min and max only on a number"
		}
		f, err := strconv.ParseFloat(args[0].GetText(), 64)
		if err != nil {
			return err.Error()
		}
		set(c, c.GetName(), float(f))
	case "length":
		low, high, err := emit.Length(args[0])
		if err != nil {
			return err.Error()
		}
		sized := x.Form == emit.Prim && x.Name == "string" || x.Form == emit.List || x.Form == emit.Set || x.Form == emit.Map
		if !sized {
			return "Nix checks a length only on a string, a list, a set, or a map"
		}
		if low != nil {
			set(c, "minLength", strconv.FormatInt(*low, 10))
		}
		if high != nil {
			set(c, "maxLength", strconv.FormatInt(*high, 10))
		}
	case "matches":
		if x.Form != emit.Prim || x.Name != "string" {
			return "Nix checks a pattern only on a string"
		}
		re, err := emit.Pattern(args[0])
		if err != nil {
			return err.Error()
		}
		ere, err := emit.ERE(re)
		if err != nil {
			return "POSIX ERE cannot state it: " + err.Error()
		}
		set(c, "matches", str(ere))
	case "unique":
		switch x.Form {
		case emit.Set:
		case emit.List:
			set(c, "unique", "true")
		default:
			return "Nix checks unique only on a list or a set"
		}
	case "oneOf":
		n := g.Narrow(x, []*ir.Constraint{c}, nil)
		if n == nil {
			return "Nix checks oneOf only on a string, a number, or a fieldless enum"
		}
		items := make([]string, len(n.Values))
		for i, v := range n.Values {
			if n.Kind == emit.NarrowNumbers {
				items[i] = num(v)
			} else {
				items[i] = str(v)
			}
		}
		if len(items) == 1 {
			set(c, "oneOf", "[ "+items[0]+" ]")
		} else {
			set(c, "oneOf", "[\n    "+strings.Join(items, "\n    ")+"\n  ]")
		}
	default:
		return "Nix gives " + c.GetName() + " no meaning"
	}
	return ""
}

// between is the bounded type of each type `min` and `max` together bound.
// nixpkgs asserts its bounds are in order, so two that are not stay checks,
// refusing every value.
var between = map[string]string{"types.int": "types.ints.between", "types.number": "types.numbers.between"}

// lessEq reports whether number a is at most b.
func lessEq(a, b string) bool {
	x, _ := strconv.ParseFloat(a, 64)
	y, _ := strconv.ParseFloat(b, 64)
	return x <= y
}

// isNumeric reports whether JSON writes the primitive as a number.
func isNumeric(name string) bool {
	_, ok := emit.Numerics[name]
	return ok
}

// num parenthesizes a negative number, which a list or an application
// would otherwise read as a subtraction.
func num(v string) string {
	if strings.HasPrefix(v, "-") {
		return "(" + v + ")"
	}
	return v
}

// refused is why a constraint among cs that a type of x checks refuses a
// literal, or "". A default refused would fail every evaluation leaving
// its field unset.
func (g *generator) refused(r *emit.Ref, cs []*ir.Constraint, l *ir.Literal) string {
	x, err := g.Expand(r)
	if err != nil {
		return ""
	}
	n := int64(len([]rune(l.GetText())))
	if l.GetKind() == ir.LiteralKind_LITERAL_KIND_LIST {
		n = int64(len(l.GetItems()))
	}
	for _, c := range cs {
		if c.GetFrom() != nil || g.check(x, c, func(*ir.Constraint, string, string) {}) != "" {
			continue
		}
		args := c.GetArgs()
		bad := false
		switch c.GetName() {
		case "min", "max":
			v, err1 := strconv.ParseFloat(l.GetText(), 64)
			b, err2 := strconv.ParseFloat(args[0].GetText(), 64)
			bad = err1 == nil && err2 == nil && (c.GetName() == "min" && v < b || c.GetName() == "max" && v > b)
		case "length":
			low, high, _ := emit.Length(args[0])
			bad = low != nil && n < *low || high != nil && n > *high
		case "matches":
			re, err := regexp.Compile(args[0].GetText())
			bad = err == nil && !re.MatchString(l.GetText())
		case "oneOf":
			bad = !slices.ContainsFunc(args, func(a *ir.Literal) bool { return a.Source() == l.Source() })
		case "unique":
			seen := map[string]bool{}
			for _, item := range l.GetItems() {
				bad = bad || seen[item.Source()]
				seen[item.Source()] = true
			}
		}
		if bad {
			return "it fails " + emit.ConstraintText(c)
		}
	}
	return ""
}
