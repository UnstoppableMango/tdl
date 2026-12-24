package emit_test

import (
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
)

func TestERESpelling(t *testing.T) {
	for _, c := range []struct{ pattern, want string }{
		{`^[A-Z0-9-]+$`, `[0-9A-Z-]+`},
		{`^a`, `a.*`},
		{`a$`, `.*a`},
		{`a|bc`, `.*(a|bc).*`},
		{`^$`, ``},
		{`\d{3}`, `.*([0-9]{3}).*`},
		{`^a+?$`, `a+`},
		{`^(?i)k$`, "([Kk]|\u212A)"},
		{`^λ+$`, `(λ)+`},
		{`^[\]\[^-]$`, `[][^-]`},
		{`^a]}$`, `a]}`},
		{`^[-^]$`, `[-^]`},
		{`^a\.b\\$`, `a\.b\\`},
		{`^(ab|cd)*$`, `(ab|cd)*`},
		{`^x(?:a|bc)y$`, `x(a|bc)y`},
	} {
		got, err := emit.ERE(parsePattern(t, c.pattern))
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v, want %q", c.pattern, got, err, c.want)
		}
	}
}

func TestEREUntranslatable(t *testing.T) {
	for _, c := range []struct{ pattern, why string }{
		{`\bcat\b`, "word boundary"},
		{`^[^@]+$`, "more than 32"},
		{`(?m)^a$`, "line anchor"},
		{`^\pL+$`, "more than 32"},
		{`\x00`, "only NUL"},
		{`\x{D800}`, "surrogate"},
	} {
		_, err := emit.ERE(parsePattern(t, c.pattern))
		if err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v, want an error about %s", c.pattern, err, c.why)
		}
	}
}
