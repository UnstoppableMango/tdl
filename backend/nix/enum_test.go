package nix_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	sjs "github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/unstoppablemango/tdl/backend/jsonschema"
	"github.com/unstoppablemango/tdl/internal/schematest"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
)

const payment = `package shop
/// How an order is paid.
enum Payment {
  /// By card.
  Card {
    last4: string
    note: string?
  }
  Cash
  Voucher { code: string }
}
enum Tagged { A { a: int } }
type Order {
  pay: Payment
  pays: [Payment]
}
target nix for shop {
  Payment.Voucher => wire("voucher")
  Tagged => discriminant("type")
}
`

func TestFieldedEnum(t *testing.T) {
	_, out := gen(t, payment)
	contains(t, out,
		`# How an order is paid.
  Payment = taggedUnion "Payment" "kind" {
    # By card.
    Card = struct {
      kind = mkOption { type = types.enum [ "Card" ]; };
      last4 = mkOption { type = types.str; };
      note = optional { type = types.str; };
    };
    Cash = struct { kind = mkOption { type = types.enum [ "Cash" ]; }; };
    voucher = struct {`,
		`Tagged = taggedUnion "Tagged" "type" { A = struct { type = mkOption { type = types.enum [ "A" ]; };`,
		"pays = mkOption { type = types.listOf Payment; };",
	)
}

func TestFieldedEnumClash(t *testing.T) {
	resp, out := gen(t, "package shop\nenum E { A { kind: int } }\nenum K { X }\n")
	if strings.Contains(out, "E =") {
		t.Errorf("output has E:\n%s", out)
	}
	warns(t, resp, [2]string{"", "two attributes named kind"})
}

// values are values of each fielded enum, each of which evaluates.
var values = map[string][]string{
	"Payment": {
		`{ kind = "Card"; last4 = "1234"; note = "n"; }`,
		`{ kind = "Cash"; }`,
		`{ kind = "voucher"; code = "c"; }`,
	},
	"Tagged": {`{ type = "A"; a = 1; }`},
}

func TestFieldedEnumEvaluates(t *testing.T) {
	_, out := gen(t, payment)
	got := evaluate(t, out, `[
  (ok m.Payment { kind = "Cash"; last4 = "1"; })
  (ok m.Payment { kind = "Nope"; })
  (ok m.Payment { last4 = "1"; })
  (ok m.Payment { kind = "Card"; })
  (eval m.Order { pay = { kind = "Cash"; }; pays = [ { kind = "Card"; last4 = "1"; } ]; })
]`)
	want := `[false,false,false,false,"{\"pay\":{\"kind\":\"Cash\"},\"pays\":[{\"kind\":\"Card\",\"last4\":\"1\"}]}"]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	msg := failure(t, out, `eval m.Payment { kind = "Cash"; last4 = "1"; }`)
	if !strings.Contains(msg, "x.last4") {
		t.Errorf("the refusal does not name x.last4:\n%s", msg)
	}
}

// The JSON a Nix value writes is what the jsonschema output accepts.
func TestFieldedEnumAgreesWithJSONSchema(t *testing.T) {
	_, out := gen(t, payment)
	file, err := parser.Parse("shop.tdl", strings.NewReader(strings.ReplaceAll(payment, "target nix", "target jsonschema")))
	if err != nil {
		t.Fatal(err)
	}
	m, diags := sema.Lower(file)
	if len(diags) > 0 {
		t.Fatal(diags.Error())
	}
	resp, err := jsonschema.Backend{}.Generate(context.Background(), &plugin.Request{Target: jsonschema.Name, Model: m})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sjs.UnmarshalJSON(strings.NewReader(string(resp.GetFiles()[0].GetContent())))
	if err != nil {
		t.Fatal(err)
	}
	c := sjs.NewCompiler()
	c.UseRegexpEngine(schematest.Engine)
	if err := c.AddResource("shop.schema.json", doc); err != nil {
		t.Fatal(err)
	}
	for def, vs := range values {
		var written []string
		if err := json.Unmarshal([]byte(evaluate(t, out, "map (eval m."+def+") [ "+strings.Join(vs, " ")+" ]")), &written); err != nil {
			t.Fatal(err)
		}
		s, err := c.Compile("shop.schema.json#/$defs/" + def)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range written {
			v, err := sjs.UnmarshalJSON(strings.NewReader(w))
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Validate(v); err != nil {
				t.Errorf("jsonschema refuses %s: %v", w, err)
			}
		}
	}
}
