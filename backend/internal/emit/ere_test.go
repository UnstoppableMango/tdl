package emit_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/internal/tooltest"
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
		{`^[^a]{1,}$`, `[^a]{1,}`},
		{`^[^@]+@[^@]+$`, `[^@]+@[^@]+`},
		{`^.*$`, `[^` + "\n" + `]*`},
		{`(?s)^.*$`, `.*`},
		{`^(?i)k$`, "([Kk]|\u212A)"},
		{`^λ+$`, `(λ)+`},
		{`^[\]\[^-]$`, `[][^-]`},
		{`^a]}$`, `a]}`},
		{`^[-^]$`, `[-^]`},
		{`^a\.b\\$`, `a\.b\\`},
		{`^(ab|cd)*$`, `(ab|cd)*`},
		{`^x(?:a|bc)y$`, `x(a|bc)y`},
		{`^([^a]+x)[^b]+$`, `([^a]+x)[^b]+`},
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
		{`(?m)^a$`, "line anchor"},
		{`^\pL+$`, "more than 32"},
		{`^.$`, "one byte in ERE"},
		{`^[^a]{2}$`, "one byte in ERE"},
		{`^[^a]+[^b]+$`, "split a character"},
		{`^[^a]+b?[^c]+$`, "split a character"},
		{`^[^a]+x*[^c]+$`, "split a character"},
		{`^(?:[^,]+,?){2}$`, "counts bytes"},
		{`^[^a]{1,}[^b]+$`, "split a character"},
		{`^([^a]+)+[^b]+$`, "split a character"},
		{`^(?:([^a]+)+){2}$`, "counts bytes"},
		{`^(?:b[^d]+|[^b]+d)*$`, "next begin"},
		{`^([^a]+)*$`, "next begin"},
		{`\x00`, "only NUL"},
		{`\x{D800}`, "surrogate"},
	} {
		_, err := emit.ERE(parsePattern(t, c.pattern))
		if err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v, want an error about %s", c.pattern, err, c.why)
		}
	}
}

// TestEREAgreesWithRE2 runs every pattern [emit.ERE] translates from
// testdata/patterns.json under builtins.match and compares what it
// matches with Go's regexp.
func TestEREAgreesWithRE2(t *testing.T) {
	nix := tooltest.Require(t, "nix-instantiate")
	type run struct {
		ERE    string   `json:"ere"`
		Inputs []string `json:"inputs"`
	}
	var runs []run
	var kept []patternCase
	for _, c := range patternCases(t) {
		ere, err := emit.ERE(parsePattern(t, c.Pattern))
		if err != nil {
			continue
		}
		// A Nix string holds no NUL.
		var inputs []string
		for _, in := range c.Inputs {
			if !strings.ContainsRune(in, 0) {
				inputs = append(inputs, in)
			}
		}
		runs = append(runs, run{ere, inputs})
		kept = append(kept, patternCase{c.Pattern, inputs})
	}
	data, err := json.Marshal(runs)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "cases.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	expr := `map (c: map (s: builtins.match c.ere s != null) c.inputs) (builtins.fromJSON (builtins.readFile ` + path + `))`
	out, err := exec.Command(nix, "--eval", "--strict", "--json", "-E", expr).CombinedOutput()
	if err != nil {
		t.Fatalf("nix-instantiate: %v\n%s", err, out)
	}
	var got [][]bool
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for i, c := range kept {
		re := regexp.MustCompile(c.Pattern)
		for j, in := range c.Inputs {
			if want := re.MatchString(in); got[i][j] != want {
				t.Errorf("%s on %q: builtins.match %v, RE2 %v (from %s)", runs[i].ERE, in, got[i][j], want, c.Pattern)
			}
		}
	}
}
