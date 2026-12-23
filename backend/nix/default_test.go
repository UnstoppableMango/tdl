package nix_test

import "testing"

const defaults = `package shop
enum Status { Draft Placed }
type Email: string
mixin Base { at: date = "nope" }
type Opts {
  n: int = 1
  s: string = "a\"${b}"
  f: float64 = -1.5
  whole: float32 = 2.0
  big: float64 = 100000000000000000000.0
  b: bool = true
  st: Status = Draft
  l: [int] = [1, -2]
  one: [string] = ["a"]
  e: Email = "x"
  d: date = "2026-01-02"
  dec: decimal = 1.5
  nul: int | null = 2
  wide: int32 = 3000000000
  dup: {int} = [1, 1]
  opt: int? = 1
  kind: Status = "Draft"
  include Base
}
`

func TestDefaults(t *testing.T) {
	resp, out := gen(t, defaults)
	contains(t, out,
		"n = mkOption { type = types.int; default = 1; };",
		`s = mkOption { type = types.str; default = "a\"\${b}"; };`,
		"f = mkOption { type = types.number; default = -1.5; };",
		"whole = mkOption { type = types.number; default = 2; };",
		"big = mkOption { type = types.number; default = 1.0e+20; };",
		"b = mkOption { type = types.bool; default = true; };",
		`st = mkOption { type = Status; default = "Draft"; };`,
		"l = mkOption { type = types.listOf types.int; default = [ 1 (-2) ]; };",
		`one = mkOption { type = types.listOf types.str; default = [ "a" ]; };`,
		`e = mkOption { type = Email; default = "x"; };`,
		`default = "2026-01-02";`,
		`default = "1.5";`,
		"nul = mkOption { type = nullable types.int; default = 2; };",
		"wide = mkOption { type = types.ints.s32; };",
		"opt = optional { type = types.int; };",
	)
	warns(t, resp,
		[2]string{"lossy.default", "Opts.wide"},
		[2]string{"lossy.default", "Opts.dup"},
		[2]string{"lossy.default", "Opts.opt"},
		[2]string{"lossy.default", "Opts.kind"},
		[2]string{"lossy.default", "Base.at"},
	)
	if warned(resp, "lossy.default", "Opts.at") {
		t.Errorf("an included field warns in its includer too: %v", resp.GetDiagnostics())
	}
}

func TestDefaultsEvaluate(t *testing.T) {
	_, out := gen(t, defaults)
	got := evaluate(t, out, `[
  (eval m.Opts { wide = 1; dup = [ ]; kind = "Placed"; at = "2026-01-01"; })
]`)
	want := `["{\"at\":\"2026-01-01\",\"b\":true,\"big\":1e+20,\"d\":\"2026-01-02\",\"dec\":\"1.5\",\"dup\":[],\"e\":\"x\",\"f\":-1.5,\"kind\":\"Placed\",\"l\":[1,-2],\"n\":1,\"nul\":2,\"one\":[\"a\"],\"s\":\"a\\\"${b}\",\"st\":\"Draft\",\"whole\":2,\"wide\":1}"]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
