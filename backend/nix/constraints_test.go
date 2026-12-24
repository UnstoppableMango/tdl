package nix_test

import "testing"

const constrained = `package shop
type Email: string where { length(3..254) }
type WorkEmail: Email where { length(..10) }
enum Status { Draft Placed Gone }
enum Payment { Card { last4: string where { length(4) } } Cash }
type Cart {
  quantity: int64 where { min(1) }
  priority: int where { min(1) max(3) }
  ratio: float64 where { min(-0.5) max(2.5) }
  small: int32 where { min(-1) max(3) }
  never: int? where { min(3) max(1) }
  sku: string where { length(1..2) }
  region: string where { oneOf("us-east", "eu-west") }
  stage: Status where { oneOf(Draft, Placed) }
  skus: [string] where { unique length(..2) }
  byName: {string -> int} where { length(1..) }
  note: string? where { length(..1) }
  contact: WorkEmail where { oneOf("a@work.com", "b@b.com") }
  payment: Payment
  bad: bool where { min(1) }
}
`

func TestConstraints(t *testing.T) {
	resp, out := gen(t, constrained)
	contains(t, out,
		"priority = mkOption { type = types.ints.between 1 3; };",
		"ratio = mkOption { type = types.numbers.between (-0.5) 2.5; };",
		"never = optional { type = checked { type = types.int; min = 3; max = 1; }; };",
		`region = mkOption { type = types.enum [ "us-east" "eu-west" ]; };`,
		`Email = checked { type = types.str; minLength = 3; maxLength = 254; } // {`,
		"WorkEmail = checked { type = Email; maxLength = 10; } // {",
	)
	warns(t, resp,
		[2]string{"lossy.constraint", "only on a number"},
	)
	if warned(resp, "lossy.constraint", "validation is not generated yet") {
		t.Errorf("a constraint warns as unchecked: %v", resp.GetDiagnostics())
	}
}

func TestConstraintsEvaluate(t *testing.T) {
	_, out := gen(t, constrained)
	got := evaluate(t, out, `let
  valid = {
    quantity = 1;
    priority = 3;
    ratio = -0.5;
    small = -1;
    sku = "λλ";
    region = "eu-west";
    stage = "Placed";
    skus = [ "a" "b" ];
    byName.a = 1;
    note = "λ";
    contact = "a@work.com";
    payment = { kind = "Card"; last4 = "1234"; };
    bad = true;
  };
  refused = v: !(ok m.Cart (valid // v));
in [
  (ok m.Cart valid)
  (refused { quantity = 0; })
  (refused { priority = 4; })
  (refused { ratio = 2.6; })
  (refused { small = -2; })
  (refused { sku = ""; })
  (refused { sku = "abc"; })
  (refused { region = "us-west"; })
  (refused { stage = "Gone"; })
  (refused { skus = [ "a" "a" ]; })
  (refused { skus = [ "a" "b" "c" ]; })
  (refused { byName = { }; })
  (refused { note = "ab"; })
  (refused { contact = "ab"; })
  (refused { contact = "a@b.com"; })
  (refused { payment = { kind = "Card"; last4 = "12345"; }; })
  (ok m.WorkEmail "λλλ")
  (ok m.WorkEmail "abcdefghijk")
  (ok m.Email "ab")
]`)
	if want := `[true,true,true,true,true,true,true,true,true,true,true,true,true,true,true,true,true,false,false]`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

