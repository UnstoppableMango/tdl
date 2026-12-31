package ast_test

import (
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/parser"
)

func mustParse(t *testing.T, src string) *ast.File {
	t.Helper()
	file, err := parser.Parse("test.tdl", strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	return file
}

func TestFprintCanonical(t *testing.T) {
	src := `package example.aliases

import "common.tdl" as common

/// A handler table.
primitive string

primitive Map: type -> type -> type
primitive Higher: (type -> type) -> type
unit kg
unit m
unit s
unit N = kg*m/s^2
unit Complex = (kg*m)/(s^2*m)
alias Applied<f: type -> type, T> = f<T>
alias Handler = {string -> [Event]}
alias Both = LineItem? | null
alias Qualified = Map<string, common.Address>

/// A distinct type over another.
type Email: string where {
  matches(/^[^@]+@[^@]+$/)
  length(3..254)
}

type Slug: string where { length(1..64) }

type Order: Entity {
  id: OrderId
  customer: Customer
  items: [LineItem] owned
  status: Status = Draft
  quantity: int where { min(1) }
  deprecated legacy: string
}

type Money {
  amount: decimal
  currency: Currency
}

type Weight {
  net: decimal<kg>
  force: decimal<kg*m/s^2>
  cubed: decimal<m^3>
}

alias Handler = (req: Request) -> Response
alias Pipeline = (A -> B) -> B -> C

type WidgetService {
  getWidget(id: string, locale: string) -> Widget
  notify(w: Widget)
  find: (query: string, limit: int) -> [Widget]
  onChange: Widget -> ()
  filters: [(Widget) -> bool]
}

mixin Timestamps {
  include Auditable
  createdAt: instant
}

class Auditable: Timestamped requires Ord<T> {
  type Cursor: type
  createdAt: instant
}

class Container<f: type -> type> { }
class Projection<from, to> | from -> to { }
instance Auditable<shipping.Address>
instance Auditable for shipping.Address
instance <T> Auditable<Page<T>> requires Auditable<T>

instance Paged for OrderList {
  type Cursor = OrderCursor
}

enum Status { Draft Placed Shipped }

enum Payment {
  Card { last4: string brand: CardBrand }
  Credit
}

deprecated("use Contact")
type LegacyContact: Entity {
  id: string
}

target go for example.aliases {
  out("./gen/go")
  package("github.com/acme/x")
  Order {
    name("PurchaseOrder")
    customer => tag("json:buyer")
  }
  Order.items => slice
  Money => foreign("github.com/shopspring/decimal", "Decimal")
}
`

	got := ast.Fprint(mustParse(t, src))
	if got != src {
		t.Errorf("Fprint mismatch\n--- got ---\n%s\n--- want ---\n%s", got, src)
	}
}

// Formatting reaches canonical output in one pass.
func TestFprintIdempotent(t *testing.T) {
	messy := `package   p
primitive string primitive int
alias   A=[  T ]
alias B = { K->V }
alias F = (  a:A,b :B )->( )
type S { get( id:string )->  T }
type  E: Entity{id:string
  tags:{string}=[]
  n:int where{min(0) max(10)}}
enum Big { AlphaVariant BetaVariant GammaVariant DeltaVariant EpsilonVariant ZetaVariant }
`

	once := ast.Fprint(mustParse(t, messy))
	twice := ast.Fprint(mustParse(t, once))
	if once != twice {
		t.Errorf("not idempotent\n--- once ---\n%s\n--- twice ---\n%s", once, twice)
	}
}

func TestPrintDecl(t *testing.T) {
	file := mustParse(t, `package p

/// An order.
deprecated("use Purchase")
type Order: Entity {
  // placed by position, and not part of the declaration
  id: string
  /// What it costs.
  total: decimal
}
`)
	got := ast.PrintDecl(file.Decls[0])
	want := "type Order: Entity {\n  id: string\n  /// What it costs.\n  total: decimal\n}\n"
	if got != want {
		t.Errorf("PrintDecl =\n%s\nwant\n%s", got, want)
	}
}

// variantNames returns n variant names of width w, distinct by their first
// letter.
func variantNames(n, w int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = string(rune('A'+i)) + strings.Repeat("a", w-1)
	}
	return names
}

// Layout decisions at their edges: where a file starts, and the column limit.
func TestFprintLayouts(t *testing.T) {
	// "enum E {" plus each " Name", then " }", at 80 or 81 columns.
	at80 := strings.Join(append(variantNames(3, 19), "D"+strings.Repeat("d", 8)), " ")
	at81 := strings.Join(append(variantNames(3, 19), "D"+strings.Repeat("d", 9)), " ")
	expanded := func(names string) string {
		return "  " + strings.ReplaceAll(names, " ", "\n  ") + "\n"
	}
	// "  n: string" then " where { matches(/.../) }", at 80 or 81 columns.
	at80re := "matches(/" + strings.Repeat("a", 47) + "/)"
	at81re := "matches(/" + strings.Repeat("a", 48) + "/)"

	tests := []struct {
		name string
		src  string
		want string // empty when src is canonical
	}{
		{name: "imports without a package", src: "import \"x.tdl\" as x\n"},
		{name: "declarations without a header", src: "primitive string\nprimitive int\n"},
		{name: "only a comment", src: "// only\n"},
		{name: "enum at the column limit", src: "enum E { " + at80 + " }\n"},
		{
			name: "enum past the column limit",
			src:  "enum E { " + at81 + " }\n",
			want: "enum E {\n" + expanded(at81) + "}\n",
		},
		{
			name: "constraint at the column limit",
			src:  "type T {\n  n: string where { " + at80re + " }\n}\n",
		},
		{
			name: "constraint past the column limit",
			src:  "type T {\n  n: string where { " + at81re + " }\n}\n",
			want: "type T {\n  n: string where {\n    " + at81re + "\n  }\n}\n",
		},
		{
			name: "comment after a payload's closing brace",
			src:  "enum E {\n  A { x: string\n  }  // c\n  B\n}\n",
			want: "enum E {\n  A { x: string }  // c\n  B\n}\n",
		},
		{
			name: "variant after an expanded payload",
			src:  "enum E {\n  A {\n    // c\n    x: string\n  }\n  B\n}\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.want
			if want == "" {
				want = tt.src
			}
			if got := ast.Fprint(mustParse(t, tt.src)); got != want {
				t.Errorf("Fprint mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
}
