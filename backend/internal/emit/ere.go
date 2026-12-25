package emit

import (
	"errors"
	"fmt"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode"
)

// maxEnumerated is the most characters past ASCII a class is written out
// as, one alternative each.
const maxEnumerated = 32

// ERE prints a pattern as a POSIX extended regular expression run over a
// string's UTF-8 bytes, as builtins.match runs one, matching the whole of
// each valid string RE2 finds the pattern in, or reports why it cannot.
//
// ERE has no line anchor or word boundary. A character past ASCII is its
// bytes, so a class reaching past ASCII is written out when it is small;
// one reaching every character past ASCII, as `.` and `[^@]` do, is a byte
// class, which only `*` and `+` may repeat, since there the count of
// bytes and of characters agree. Laziness changes where a match ends, not
// whether there is one, so a lazy quantifier is greedy.
func ERE(re *syntax.Regexp) (string, error) {
	if Surrogates(re) {
		return "", errors.New("it names a surrogate, which no string holds")
	}
	p := &erePrinter{}
	if re.Op != syntax.OpConcat {
		p.b.WriteString(".*(")
		p.print(re, false)
		p.b.WriteString(").*")
		return p.b.String(), p.err
	}
	// The pattern's own anchors stand in for the .* around it.
	subs := re.Sub
	head, tail := ".*", ".*"
	if len(subs) > 0 && subs[0].Op == syntax.OpBeginText {
		head, subs = "", subs[1:]
	}
	if len(subs) > 0 && subs[len(subs)-1].Op == syntax.OpEndText {
		tail, subs = "", subs[:len(subs)-1]
	}
	p.b.WriteString(head)
	if len(subs) > 0 {
		p.print(&syntax.Regexp{Op: syntax.OpConcat, Sub: subs}, false)
	}
	p.b.WriteString(tail)
	return p.b.String(), p.err
}

type erePrinter struct {
	b   strings.Builder
	err error
}

func (p *erePrinter) fail(format string, a ...any) {
	if p.err == nil {
		p.err = fmt.Errorf(format, a...)
	}
}

// print prints re. repeated is whether `*` or `+` repeats it.
func (p *erePrinter) print(re *syntax.Regexp, repeated bool) {
	b := &p.b
	switch re.Op {
	case syntax.OpNoMatch:
		p.fail("it matches nothing")
	case syntax.OpEmptyMatch:
		b.WriteString("()")
	case syntax.OpLiteral:
		for _, r := range re.Rune {
			set := []rune{r, r}
			if re.Flags&syntax.FoldCase != 0 {
				for _, f := range orbit(r) {
					set = union(set, []rune{f, f})
				}
			}
			p.set(set, false)
		}
	case syntax.OpCharClass:
		p.set(re.Rune, repeated)
	case syntax.OpAnyCharNotNL:
		p.set([]rune{0, '\n' - 1, '\n' + 1, unicode.MaxRune}, repeated)
	case syntax.OpAnyChar:
		p.set([]rune{0, unicode.MaxRune}, repeated)
	case syntax.OpBeginText:
		b.WriteString("^")
	case syntax.OpEndText:
		b.WriteString("$")
	case syntax.OpBeginLine, syntax.OpEndLine:
		p.fail("ERE has no line anchor")
	case syntax.OpWordBoundary, syntax.OpNoWordBoundary:
		p.fail("ERE has no word boundary")
	case syntax.OpCapture:
		b.WriteString("(")
		p.print(re.Sub[0], repeated)
		b.WriteString(")")
	case syntax.OpStar, syntax.OpPlus, syntax.OpQuest, syntax.OpRepeat:
		if re.Op == syntax.OpRepeat && re.Min > 1 && slices.ContainsFunc(re.Sub, loose) {
			p.fail("a repetition of a class reaching past ASCII counts bytes in ERE")
		}
		if again := re.Op != syntax.OpQuest && re.Max != 1; again && !wide(re.Sub[0]) && edge(re.Sub[0], false) && edge(re.Sub[0], true) {
			p.fail("one pass of a repetition may end and the next begin with classes reaching past ASCII, and ERE may split a character between them")
		}
		p.operand(re.Sub[0], re.Op == syntax.OpStar || re.Op == syntax.OpPlus || re.Op == syntax.OpRepeat && re.Min <= 1 && re.Max == -1)
		switch {
		case re.Op == syntax.OpStar:
			b.WriteString("*")
		case re.Op == syntax.OpPlus:
			b.WriteString("+")
		case re.Op == syntax.OpQuest:
			b.WriteString("?")
		case re.Max == -1:
			fmt.Fprintf(b, "{%d,}", re.Min)
		case re.Min == re.Max:
			fmt.Fprintf(b, "{%d}", re.Min)
		default:
			fmt.Fprintf(b, "{%d,%d}", re.Min, re.Max)
		}
	case syntax.OpConcat:
		if len(re.Sub) == 0 {
			b.WriteString("()")
		}
		// after is whether a loose run may end just before this item.
		after := false
		for _, s := range re.Sub {
			if after && edge(s, false) {
				p.fail("two classes reaching past ASCII may meet, and ERE may split a character between them")
			}
			if edge(s, true) {
				after = true
			} else if _, empty := firstOf(s); !empty {
				after = false
			}
			if s.Op == syntax.OpAlternate {
				b.WriteString("(")
				p.print(s, false)
				b.WriteString(")")
			} else {
				p.print(s, false)
			}
		}
	case syntax.OpAlternate:
		for i, s := range re.Sub {
			if i > 0 {
				b.WriteString("|")
			}
			p.print(s, false)
		}
	}
}

// operand prints a repetition's operand, grouped unless it is one atom.
func (p *erePrinter) operand(re *syntax.Regexp, repeated bool) {
	sub := &erePrinter{}
	sub.print(re, repeated)
	if p.err == nil {
		p.err = sub.err
	}
	s := sub.b.String()
	one := re.Op == syntax.OpCharClass || re.Op == syntax.OpAnyChar || re.Op == syntax.OpAnyCharNotNL ||
		re.Op == syntax.OpLiteral && len(re.Rune) == 1
	// A set is a bracket, a group, or one character, which is an atom
	// unless its bytes are several.
	atom := re.Op == syntax.OpCapture || one && (len(s) == 1 || len(s) == 2 && s[0] == '\\' || strings.HasPrefix(s, "[") || strings.HasPrefix(s, "("))
	if !atom {
		s = "(" + s + ")"
	}
	p.b.WriteString(s)
}

// run reports whether re is `*`, `+`, `{0,}`, or `{1,}` repeating a class
// reaching every character past ASCII, which ERE matches byte by byte.
func run(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpStar, syntax.OpPlus:
		return wide(re.Sub[0])
	case syntax.OpRepeat:
		return re.Min <= 1 && re.Max == -1 && wide(re.Sub[0])
	}
	return false
}

// loose reports whether re holds a [run].
func loose(re *syntax.Regexp) bool {
	return run(re) || slices.ContainsFunc(re.Sub, loose)
}

// edge reports whether a match of re may begin, or where end is set end,
// inside a [run].
func edge(re *syntax.Regexp, end bool) bool {
	if run(re) {
		return true
	}
	if re.Op != syntax.OpConcat {
		return slices.ContainsFunc(re.Sub, func(s *syntax.Regexp) bool { return edge(s, end) })
	}
	subs := slices.Clone(re.Sub)
	if end {
		slices.Reverse(subs)
	}
	for _, s := range subs {
		if edge(s, end) {
			return true
		}
		if _, empty := firstOf(s); !empty {
			return false
		}
	}
	return false
}

// wide reports whether re is a class reaching every character past ASCII.
func wide(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpCapture:
		return wide(re.Sub[0])
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return true
	case syntax.OpCharClass:
		return pastASCII(re.Rune)
	}
	return false
}

// pastASCII reports whether ranges holds every character past ASCII but
// the surrogates, which no string holds.
func pastASCII(ranges []rune) bool {
	cover := func(lo, hi rune) bool {
		for i := 0; i+1 < len(ranges); i += 2 {
			if ranges[i] <= lo && ranges[i+1] >= hi {
				return true
			}
		}
		return false
	}
	return cover(0x80, 0xD7FF) && cover(0xE000, unicode.MaxRune)
}

// set prints a set of characters: ASCII as a bracket, a few more each as
// its bytes, and every character past ASCII, where repeated, as a byte
// class refusing only the ASCII the set leaves out.
func (p *erePrinter) set(ranges []rune, repeated bool) {
	var ascii [128]bool
	var more []string
	for i := 0; i+1 < len(ranges); i += 2 {
		for r := ranges[i]; r <= ranges[i+1] && r < 128; r++ {
			ascii[r] = true
		}
		for r := max(ranges[i], 128); r <= ranges[i+1] && len(more) <= maxEnumerated; r++ {
			more = append(more, string(r))
		}
	}
	// A string holds no NUL, so no set needs it.
	ascii[0] = false
	switch {
	case pastASCII(ranges):
		if !repeated {
			p.fail("a class reaching past ASCII is one character in RE2 and one byte in ERE, unless `*` or `+` repeats it")
			return
		}
		var out [128]bool
		every := true
		for r := 1; r < 128; r++ {
			out[r] = !ascii[r]
			every = every && ascii[r]
		}
		if every {
			p.b.WriteString(".")
			return
		}
		p.b.WriteString(bracket(out, true))
	case len(more) > maxEnumerated:
		p.fail("a class names more than %d characters past ASCII", maxEnumerated)
	case len(more) == 0:
		if ascii == [128]bool{} {
			p.fail("it matches only NUL, which no string holds")
			return
		}
		p.b.WriteString(bracket(ascii, false))
	default:
		if ascii != [128]bool{} {
			more = append([]string{bracket(ascii, false)}, more...)
		}
		if len(more) == 1 {
			p.b.WriteString(more[0])
			return
		}
		p.b.WriteString("(" + strings.Join(more, "|") + ")")
	}
}

// bracket is a bracket expression of ASCII characters, or a lone one
// escaped. In POSIX a backslash is itself inside brackets, `]` comes
// first, `-` last, `^` anywhere but first, and `[` before neither `.`,
// `=`, nor `:`.
func bracket(in [128]bool, negate bool) string {
	var members []byte
	for c := range 128 {
		if in[c] {
			members = append(members, byte(c))
		}
	}
	if len(members) == 1 && !negate {
		c := members[0]
		// `]` and `}` are themselves, and refuse a backslash.
		if strings.IndexByte(`^$\.*+?()[{|`, c) >= 0 {
			return `\` + string(c)
		}
		return string(c)
	}
	special := func(c int) bool { return strings.IndexByte("]^-[", byte(c)) >= 0 }
	var b strings.Builder
	b.WriteString("[")
	if negate {
		b.WriteString("^")
	}
	if in[']'] {
		b.WriteString("]")
	}
	for c := 0; c < 128; c++ {
		if !in[c] || special(c) {
			continue
		}
		hi := c
		for hi+1 < 128 && in[hi+1] && !special(hi+1) {
			hi++
		}
		b.WriteByte(byte(c))
		if hi > c+1 {
			b.WriteString("-")
		}
		if hi > c {
			b.WriteByte(byte(hi))
		}
		c = hi
	}
	if in['['] {
		b.WriteString("[")
	}
	if in['^'] {
		if b.Len() == 1 {
			// Only `-` follows, so it goes first.
			return "[-^]"
		}
		b.WriteString("^")
	}
	if in['-'] {
		b.WriteString("-")
	}
	b.WriteString("]")
	return b.String()
}
