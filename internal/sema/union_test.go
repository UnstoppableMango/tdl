package sema

import (
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/parser"
)

const unionDecls = `
type Card { last4: string }
type Bank { iban: string }
type Email: string
enum Color { Red Green }
enum Shape { Circle { r: int } Square }
alias Id = string
alias Funds = Card | Bank
`

// Every spelling of one set of alternatives is one type and one enum,
// whose variants are sorted by name.
func TestAUnionIsASet(t *testing.T) {
	m := lower(t, unionDecls+`
type Order {
  a: Card | Bank
  b: Bank | Card
  c: (Bank | Card)
  d: Funds | Card
  e: Later | Bank
  f: Bank | (Card)
  g: Card | Bank | int
  h: (Card | Bank) | int
  i: Funds | int
}
alias Later = Card
`)
	order, _, _ := m.FindDecl("Order")
	fields := order.GetStructure().GetFields()
	for _, f := range fields[1:6] {
		if got, want := m.Type(f.GetType()).GetCtor(), m.Type(fields[0].GetType()).GetCtor(); got.GetIndex() != want.GetIndex() {
			t.Errorf("%s is %s, want %s", f.GetMeta().GetName(), got.GetName(), want.GetName())
		}
	}
	for _, f := range fields[7:] {
		if got, want := f.GetType().GetIndex(), fields[6].GetType().GetIndex(); got != want {
			t.Errorf("%s is types[%d], want types[%d]", f.GetMeta().GetName(), got, want)
		}
	}

	union, _, ok := m.FindDecl("BankOrCardOrInt")
	if !ok || !union.GetEnumeration().GetUnion() {
		t.Fatalf("BankOrCardOrInt = %v", union)
	}
	var names []string
	for _, v := range union.GetEnumeration().GetVariants() {
		names = append(names, v.GetMeta().GetName()+":"+v.GetFields()[0].GetMeta().GetName())
	}
	if got := strings.Join(names, " "); got != "Bank:value Card:value Int:value" {
		t.Errorf("variants = %s", got)
	}
}

func TestVariantNames(t *testing.T) {
	m := lower(t, unionDecls+`
type Page<X> { items: [X] }
type Order {
  a: [Card] | {string -> int} | decimal<kg>
  b: {Card} | Id
  c: Page<Card> | Color
}
`)
	for _, name := range []string{"CardListOrKgDecimalOrStringIntMap", "CardSetOrString", "CardPageOrColor"} {
		if _, _, ok := m.FindDecl(name); !ok {
			t.Errorf("no union named %s", name)
		}
	}
}

func TestUnionsThatLower(t *testing.T) {
	for _, src := range []string{
		"type A { x: string | int | bool | [string] | {string -> int} }",
		"type A { x: Card | Bank | Shape | [Card] }",
		"type A { x: Color | int }",
		"type A { x: (Card | int)? | null }",
		"type Tree { children: [Tree | Card]  index: {string -> Tree | Card} }",
		"type Node { next: Node | int }",
		"class Holder { held: Card | Bank }\ntype A: Holder { held: Bank | Card }",
	} {
		t.Run(src, func(t *testing.T) { lower(t, unionDecls+src) })
	}
}

// Each rule a union breaks is one diagnostic, at the alternative or the
// union that breaks it.
func TestUnionRules(t *testing.T) {
	tests := []struct{ name, src, at, want string }{
		{"one alternative", "type A { x: string | string }", "string | string", "a union needs two alternatives, and every one here is string"},
		{"one alternative through an alias", "type A { x: Id | string }", "Id | string", "a union needs two alternatives"},
		{"a parameter", "type A<X> { x: X | string }", "X |", "a union takes no type parameter as an alternative"},
		{"a parameter inside", "type A<X> { x: [X] | string }", "[X]", "a union takes no type parameter as an alternative"},
		{"a class", "class C { }\ntype A { x: C | string }", "", "C is a class, not a type"},
		{"a unit", "type A { x: kg | string }", "kg |", "kg is a unit, not a type"},
		{"a spelled optional", "type A { x: Option<string> | int }", "Option<string>", "an alternative is neither optional nor nullable"},
		{"two strings", "type A { x: string | uuid }", "uuid", "string and uuid are both a string in JSON"},
		{"two numbers", "type A { x: int | float64 }", "int |", "float64 and int are both a number in JSON"},
		{"a newtype and its base", "type A { x: Email | string }", "string }", "Email and string are both a string in JSON"},
		{"a fieldless enum and a string", "type A { x: Color | string }", "string }", "Color and string are both a string in JSON"},
		{"a list and a set", "type A { x: [int] | {int} }", "{int}", "List<int> and Set<int> are both an array in JSON"},
		{"a map and a struct", "type A { x: {string -> int} | Card }", "{string", "Card and Map<string, int> are both an object in JSON"},
		{"two variants of one name", "type CardList { n: int }\ntype A { x: [Card] | CardList }", "[Card] |", "CardList and List<Card> would both be the variant CardList"},
		{"a declared name", "type IntOrString { n: int }\ntype A { x: int | string }", "int | string", "this union would be named IntOrString, which is declared at test.tdl:"},
		{"a constraint", "type A { x: string | int where { min(1) } }", "min(1)", "a union takes no constraint; constrain an alternative as a newtype"},
		{"a constraint through an alias", "type A { x: Funds where { min(1) } }", "min(1)", "a union takes no constraint"},
		{"no finite value", "type A { b: B | C }\ntype B { a: A }\ntype C { a: A }", "", "A"},
		{"an alias through itself", "alias Loop = Loop | int", "", "Loop"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := preamble + unionDecls + tt.src
			file, err := parser.Parse("test.tdl", strings.NewReader(src))
			if err != nil {
				t.Fatalf("unexpected parse error: %v", err)
			}
			_, diags := Lower(file)
			if tt.at == "" {
				if len(diags) == 0 || !strings.Contains(diags.Error(), tt.want) {
					t.Fatalf("diagnostics = %v", diags)
				}
				return
			}
			if len(diags) != 1 || !strings.Contains(diags[0].Msg, tt.want) {
				t.Fatalf("diagnostics = %v, want one containing %q", diags, tt.want)
			}
			if want := strings.LastIndex(src, tt.at); diags[0].Pos.Offset != want {
				t.Errorf("reported at offset %d (%s), want %d", diags[0].Pos.Offset, diags[0].Pos, want)
			}
		})
	}
}

// An alternative from another package has the shape its dependency gives
// it, and two packages' declarations of one name make one variant name.
func TestUnionOfImports(t *testing.T) {
	deps := MapLoader{
		"billing.tdl": "package shop.billing\n\ntype Card { last4: string }\ntype Code: string\n",
		"legacy.tdl":  "package shop.legacy\n\ntype Card { number: string }\n",
	}
	const imports = "package shop\n\nimport \"billing.tdl\" as billing\nimport \"legacy.tdl\" as legacy\n\n"

	tests := []struct{ src, want string }{
		{"type A { x: billing.Card | int | [legacy.Card] }", ""},
		{"type A { x: billing.Card | legacy.Card }", "shop.billing.Card and shop.legacy.Card would both be the variant Card"},
		{"type A { x: billing.Code | string }", "shop.billing.Code and string are both a string in JSON"},
		{
			"type Bank { iban: string }\ntype A { x: billing.Card | Bank }\ntype B { x: legacy.Card | Bank }",
			"this union would be named BankOrCard, as the union of other alternatives at a.tdl:",
		},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			file, err := parser.Parse("a.tdl", strings.NewReader(imports+tt.src))
			if err != nil {
				t.Fatalf("unexpected parse error: %v", err)
			}
			_, diags := Lower(file, WithLoader(deps))
			switch {
			case tt.want == "" && len(diags) > 0:
				t.Errorf("unexpected diagnostics: %v", diags)
			case tt.want != "" && (len(diags) != 1 || !strings.Contains(diags[0].Msg, tt.want)):
				t.Errorf("diagnostics = %v, want one containing %q", diags, tt.want)
			}
		})
	}
}
