package golang

import (
	"fmt"
	goast "go/ast"
	"slices"
	"strings"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/ir"
)

// The JSON wire convention writes a duration as an ISO 8601 string and a
// date as YYYY-MM-DD, which encoding/json does not do for a time.Duration
// or a time.Time. The helper implements
// encoding.TextMarshaler, which encoding/json uses for a value and a map key. Under json, the package
// declares a helper type in its place, written once and only when the model
// uses the primitive. It is named for the primitive, or Wire and that name
// when the model declares a type of that name.

// wireType is a helper type standing for a primitive under json.
type wireType struct {
	// prim is the primitive it stands for, and name its Go name before a
	// clash renames it.
	prim, name string
	// doc follows the type's name in its doc comment, which import reads
	// to tell the helper from a newtype.
	doc string
	// base is the type it is declared over, as package path and name, or
	// "" for a struct holding fields, each a name and a type spelled the
	// same way.
	base    string
	fields  [][2]string
	imports []string
	// body writes the type and its methods, given its name.
	body func(name string) string
}

// over reports whether a type expression is what the helper type is
// declared over, in a file importing packages by those names.
func (w wireType) over(e goast.Expr, imports map[string]string) bool {
	if w.base == "" {
		st, ok := e.(*goast.StructType)
		if !ok {
			return false
		}
		var fields [][2]string
		for _, f := range st.Fields.List {
			if len(f.Names) == 0 {
				return false
			}
			for _, n := range f.Names {
				fields = append(fields, [2]string{n.Name, typeSpelling(f.Type, imports)})
			}
		}
		return slices.Equal(fields, w.fields)
	}
	return typeSpelling(e, imports) == w.base
}

// typeSpelling spells a predeclared or imported type as wireType does, or
// returns "" for any other expression.
func typeSpelling(e goast.Expr, imports map[string]string) string {
	switch e := e.(type) {
	case *goast.Ident:
		return e.Name
	case *goast.SelectorExpr:
		if pkg, ok := e.X.(*goast.Ident); ok && imports[pkg.Name] != "" {
			return imports[pkg.Name] + "." + e.Sel.Name
		}
	}
	return ""
}

var wireTypes = []wireType{
	{
		prim:    "duration",
		name:    "Duration",
		doc:     "is a time.Duration that the JSON wire convention writes as an ISO 8601 duration with no year or month part, such as PT1M30S.",
		base:    "time.Duration",
		imports: []string{"fmt", "strconv", "strings", "time"},
		body:    durationBody,
	},
	{
		prim:    "date",
		name:    "Date",
		doc:     "is a calendar date that the JSON wire convention writes as YYYY-MM-DD.",
		fields:  [][2]string{{"Year", "int"}, {"Month", "time.Month"}, {"Day", "int"}},
		imports: []string{"fmt", "time"},
		body:    dateBody,
	},
}

// wireFor is the helper type standing for a primitive, if one does.
func wireFor(prim string) (wireType, bool) {
	for _, w := range wireTypes {
		if w.prim == prim {
			return w, true
		}
	}
	return wireType{}, false
}

// wireTypeName is the Go name of a helper type in this package, or an
// error when the package declares both names it could take.
func (g *generator) wireTypeName(w wireType, pos *ir.Position) (string, error) {
	for _, name := range []string{w.name, "Wire" + w.name} {
		if !g.packageDeclares(name) {
			return name, nil
		}
	}
	return "", emit.Unsupported(pos, "%s is written by a type named %s or Wire%s under json, and the model declares both", w.prim, w.name, w.name)
}

// packageDeclares reports whether the package declares an identifier for
// the model: a declaration, a variant, a key struct, or an enum's decoder.
func (g *generator) packageDeclares(goName string) bool {
	if g.declares(goName) {
		return true
	}
	for _, d := range g.Own() {
		name := g.declName(d)
		if goName == name+"Key" || goName == "Unmarshal"+name {
			return true
		}
		for _, v := range d.GetEnumeration().GetVariants() {
			if g.variantName(name, v) == goName {
				return true
			}
		}
	}
	return false
}

// useWire records that the declaration being rendered names a helper type.
func (g *generator) useWire(w wireType) {
	g.wireUsed[w.prim] = true
}

// wirePieces renders the helper types the pieces name, in a stable order.
func (g *generator) wirePieces(pieces []*piece) []*wirePiece {
	var out []*wirePiece
	for _, w := range wireTypes {
		used := false
		for _, p := range pieces {
			used = used || p.wire[w.prim]
		}
		if !used {
			continue
		}
		// Every use already resolved the name.
		name, _ := g.wireTypeName(w, nil)
		imports := map[string]string{}
		for _, path := range w.imports {
			imports[path] = ""
		}
		body := fmt.Sprintf("// %s %s\n", name, w.doc) + w.body(name)
		out = append(out, &wirePiece{name: name, piece: &piece{body: body, imports: imports}})
	}
	return out
}

// wirePiece is a rendered helper type.
type wirePiece struct {
	name  string
	piece *piece
}

// wirePath is the file a helper type is written to without a file
// directive, past the paths taken.
func wirePath(name string, taken func(string) bool) string {
	path := fileName(name)
	for taken(path) {
		path = "tdl_" + path
	}
	return path
}

// durationBody writes a Duration: String writes the convention's form,
// MarshalText refuses a negative one, which ISO 8601 cannot write, and
// UnmarshalText reads weeks, days, hours, minutes, and seconds with a
// fraction, and refuses a sign or a year or month part.
func durationBody(name string) string {
	return strings.NewReplacer("$T", name, "$r", strings.ToLower(name[:1])).Replace(`type $T time.Duration

// String writes $r as an ISO 8601 duration, counting a day as 24 hours,
// and a negative one with a leading -, which MarshalText refuses.
func ($r $T) String() string {
	if $r == 0 {
		return "PT0S"
	}
	var b strings.Builder
	u := uint64($r)
	if $r < 0 {
		b.WriteByte('-')
		u = -u
	}
	b.WriteByte('P')
	if n := u / uint64(24*time.Hour); n > 0 {
		b.WriteString(strconv.FormatUint(n, 10) + "D")
		u %= uint64(24 * time.Hour)
	}
	if u == 0 {
		return b.String()
	}
	b.WriteByte('T')
	if n := u / uint64(time.Hour); n > 0 {
		b.WriteString(strconv.FormatUint(n, 10) + "H")
		u %= uint64(time.Hour)
	}
	if n := u / uint64(time.Minute); n > 0 {
		b.WriteString(strconv.FormatUint(n, 10) + "M")
		u %= uint64(time.Minute)
	}
	if u > 0 {
		b.WriteString(strconv.FormatUint(u/uint64(time.Second), 10))
		if frac := u % uint64(time.Second); frac > 0 {
			b.WriteString("." + strings.TrimRight(strconv.FormatUint(frac+uint64(time.Second), 10)[1:], "0"))
		}
		b.WriteByte('S')
	}
	return b.String()
}

// MarshalText writes $r as an ISO 8601 duration, which encoding/json
// writes as a string, as a map key too, and refuses a negative one.
func ($r $T) MarshalText() ([]byte, error) {
	if $r < 0 {
		return nil, fmt.Errorf("%v is negative, which an ISO 8601 duration cannot be", time.Duration($r))
	}
	return []byte($r.String()), nil
}

// UnmarshalText reads an ISO 8601 duration with no sign and no year or
// month part, and with weeks only alone.
func ($r *$T) UnmarshalText(text []byte) error {
	s := string(text)
	bad := fmt.Errorf("%q is not an ISO 8601 duration", s)
	rest, ok := strings.CutPrefix(s, "P")
	if !ok || rest == "" {
		return bad
	}
	const limit = uint64(1) << 63
	total, last, inTime := uint64(0), ^uint64(0), false
	for rest != "" {
		if rest[0] == 'T' {
			if inTime || len(rest) == 1 {
				return bad
			}
			rest, inTime = rest[1:], true
			continue
		}
		i := 0
		for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
			i++
		}
		whole, frac := rest[:i], ""
		if i < len(rest) && (rest[i] == '.' || rest[i] == ',') {
			j := i + 1
			for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
				j++
			}
			frac, i = rest[i+1:j], j
			if frac == "" {
				return bad
			}
		}
		if whole == "" || i == len(rest) {
			return bad
		}
		unit := rest[i]
		rest = rest[i+1:]
		var scale uint64
		switch {
		case unit == 'Y' || (unit == 'M' && !inTime):
			return fmt.Errorf("%q has a year or month part, which has no fixed length", s)
		case unit == 'W' && !inTime && last == ^uint64(0) && rest == "":
			scale = uint64(7 * 24 * time.Hour)
		case unit == 'D' && !inTime:
			scale = uint64(24 * time.Hour)
		case unit == 'H' && inTime:
			scale = uint64(time.Hour)
		case unit == 'M' && inTime:
			scale = uint64(time.Minute)
		case unit == 'S' && inTime:
			scale = uint64(time.Second)
		default:
			return bad
		}
		if scale >= last || (frac != "" && unit != 'S') {
			return bad
		}
		last = scale
		n, err := strconv.ParseUint(whole, 10, 64)
		if err != nil || n > limit/scale {
			return fmt.Errorf("%q does not fit a time.Duration", s)
		}
		n *= scale
		if frac != "" {
			frac = (frac + "00000000")[:9]
			f, _ := strconv.ParseUint(frac, 10, 64)
			n += f
		}
		if n > limit-total {
			return fmt.Errorf("%q does not fit a time.Duration", s)
		}
		total += n
	}
	if total == limit {
		return fmt.Errorf("%q does not fit a time.Duration", s)
	}
	*$r = $T(total)
	return nil
}
`)
}

// dateBody writes a Date: a year, month, and day, which String and
// MarshalText write as YYYY-MM-DD and UnmarshalText reads, refusing
// anything else.
func dateBody(name string) string {
	return strings.NewReplacer("$T", name, "$r", strings.ToLower(name[:1])).Replace(`type $T struct {
	Year  int
	Month time.Month
	Day   int
}

// day is $r, but for the zero $T, which is 0001-01-01, as the zero
// time.Time is.
func ($r $T) day() $T {
	if $r == ($T{}) {
		return $T{Year: 1, Month: time.January, Day: 1}
	}
	return $r
}

// String writes $r as YYYY-MM-DD.
func ($r $T) String() string {
	day := $r.day()
	return fmt.Sprintf("%04d-%02d-%02d", day.Year, int(day.Month), day.Day)
}

// Time is $r at midnight UTC, so the zero $T is the zero time.Time.
func ($r $T) Time() time.Time {
	day := $r.day()
	return time.Date(day.Year, day.Month, day.Day, 0, 0, 0, 0, time.UTC)
}

// MarshalText writes $r as YYYY-MM-DD, which encoding/json writes as a
// string, as a map key too, and refuses a date the calendar does not hold
// or a year outside 0 to 9999.
func ($r $T) MarshalText() ([]byte, error) {
	day, t := $r.day(), $r.Time()
	if day.Year < 0 || day.Year > 9999 || t.Year() != day.Year || t.Month() != day.Month || t.Day() != day.Day {
		return nil, fmt.Errorf("%s is not a calendar date YYYY-MM-DD holds", $r)
	}
	return []byte($r.String()), nil
}

// UnmarshalText reads a date written YYYY-MM-DD, and 0001-01-01 as the
// zero $T, so the zero $T reads back as itself.
func ($r *$T) UnmarshalText(text []byte) error {
	t, err := time.Parse(time.DateOnly, string(text))
	if err != nil || len(text) != len(time.DateOnly) {
		return fmt.Errorf("%q is not a date written YYYY-MM-DD", text)
	}
	*$r = $T{}
	if !t.IsZero() {
		*$r = $T{Year: t.Year(), Month: t.Month(), Day: t.Day()}
	}
	return nil
}
`)
}

// overDoc ends the doc comment of the text methods a newtype over a helper
// type gets, which import reads as this backend's output.
const overDoc = "it is over, since Go drops methods across a type definition."

// overWire reports whether a type is a helper type or an instant, whose
// time.Time writes RFC 3339 as the convention does, or an own newtype over
// one, past aliases.
func (g *generator) overWire(id *ir.ID) bool {
	for seen := map[*ir.Decl]bool{}; ; {
		t, decl, _, ok := g.resolveFill(id, nil)
		if !ok || seen[decl] {
			return false
		}
		seen[decl] = true
		if decl.GetPrimitive() != nil {
			_, ok := wireFor(decl.GetMeta().GetName())
			return (ok || decl.GetMeta().GetName() == "instant") && g.wire && len(t.GetArgs()) == 0
		}
		if decl.GetNewtype() == nil || !emit.IsOwn(decl) {
			return false
		}
		id = decl.GetNewtype().GetBase()
	}
}

// writeOverWire writes a newtype's text methods when it is over a helper
// type, whose methods its type definition drops, converting back to call
// them.
func (g *generator) writeOverWire(b *strings.Builder, decl *ir.Decl, name, base string) {
	if !g.overWire(decl.GetNewtype().GetBase()) {
		return
	}
	recv, self := receiver(decl, name), name+typeArgs(decl)
	fmt.Fprintf(b, "\n// MarshalText encodes a %s as the %s %s\n", name, base, overDoc)
	fmt.Fprintf(b, "func (%s %s) MarshalText() ([]byte, error) {\nreturn %s(%s).MarshalText()\n}\n", recv, self, base, recv)
	fmt.Fprintf(b, "\n// UnmarshalText decodes a %s as the %s %s\n", name, base, overDoc)
	fmt.Fprintf(b, "func (%s *%s) UnmarshalText(text []byte) error {\nreturn (*%s)(%s).UnmarshalText(text)\n}\n", recv, self, base, recv)
}
