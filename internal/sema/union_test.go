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
