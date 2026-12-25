package wire_test

import (
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/internal/wire"
	"github.com/unstoppablemango/tdl/parser"
)

func TestShapes(t *testing.T) {
	const src = `package p

type Card { last4: string }
type Email: string
type Wrapped: Email
alias Ids = [uuid]
enum Color { Red Green }
enum Shape { Circle { r: int } Square }

type Shapes<X> {
  string: string
  bytes: bytes
  decimal: decimal
  uuid: uuid
  instant: instant
  date: date
  duration: duration
  int: int
  float64: float64
  bool: bool
  list: [int]
  set: {int}
  aliased: Ids
  map: {string -> int}
  card: Card
  shape: Shape
  color: Color
  newtype: Wrapped
  param: X
}
`
	want := map[string]wire.Shape{
		"string": wire.String, "bytes": wire.String, "decimal": wire.String, "uuid": wire.String,
		"instant": wire.String, "date": wire.String, "duration": wire.String,
		"color": wire.String, "newtype": wire.String,
		"int": wire.Number, "float64": wire.Number,
		"bool": wire.Boolean,
		"list": wire.Array, "set": wire.Array, "aliased": wire.Array,
		"map":  wire.Object,
		"card": wire.Tagged, "shape": wire.Tagged,
		"param": wire.Unknown,
	}

	file, err := parser.Parse("p.tdl", strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	m, diags := sema.Lower(file)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	decl, _, _ := m.FindDecl("Shapes")
	for _, f := range decl.GetStructure().GetFields() {
		name := f.GetMeta().GetName()
		if got := wire.Of(m, f.GetType()); got != want[name] {
			t.Errorf("%s is %s, want %s", name, got, want[name])
		}
	}
}
