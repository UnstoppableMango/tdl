package parser_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/parser"
)

func parse(t *testing.T, src string) *ast.File {
	t.Helper()
	file, err := parser.Parse("test.tdl", strings.NewReader(src))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	return file
}

func parseErr(t *testing.T, src string) string {
	t.Helper()
	_, err := parser.Parse("test.tdl", strings.NewReader(src))
	if err == nil {
		t.Fatal("expected a parse error, got none")
	}
	return err.Error()
}

func TestPackageAndImports(t *testing.T) {
	file := parse(t, `
package shop.orders

import "common.tdl" as common
import "std/prelude" as _
`)

	if file.Package == nil || file.Package.Path != "shop.orders" {
		t.Fatalf("package = %+v, want shop.orders", file.Package)
	}
	if len(file.Imports) != 2 {
		t.Fatalf("got %d imports, want 2", len(file.Imports))
	}
	if got := file.Imports[1].Alias; got != "_" {
		t.Errorf("second import alias = %q, want _", got)
	}
}

func TestPackagePathKeywordSegment(t *testing.T) {
	file := parse(t, `
package google.type

type Money { units: int }
`)

	if file.Package == nil || file.Package.Path != "google.type" {
		t.Fatalf("package = %+v, want google.type", file.Package)
	}
}

func TestMisplacedPackage(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"second", "package p\npackage q\n", "unexpected second 'package' declaration"},
		{"deprecated", "deprecated package p\n", "'package' declaration cannot be deprecated"},
		{"after import", "import \"other.tdl\" as other\npackage p\n", "'package' must come before imports and declarations"},
		{"after decl", "type T { }\npackage p\n", "'package' must come before imports and declarations"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseErr(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("error = %q, want it to contain %q", got, c.want)
			}
		})
	}
}

func TestTargetPackageKeywordSegment(t *testing.T) {
	file := parse(t, `target protobuf for google.type { }`)

	d := file.Decls[0].(*ast.TargetDecl)
	if d.N != "protobuf" || d.For != "google.type" {
		t.Errorf("target = %q for %q, want protobuf for google.type", d.N, d.For)
	}
}

func TestPrimitiveKinds(t *testing.T) {
	file := parse(t, `
primitive string
primitive Map: type -> type -> type
primitive Higher: (type -> type) -> type
primitive Measured: unit -> type
`)

	if len(file.Decls) != 4 {
		t.Fatalf("got %d decls, want 4", len(file.Decls))
	}

	if p := file.Decls[0].(*ast.PrimitiveDecl); p.Kind != nil {
		t.Errorf("string kind = %+v, want nil", p.Kind)
	}

	// `type -> type -> type` associates to the right.
	m := file.Decls[1].(*ast.PrimitiveDecl)
	if m.Kind.N != "type" || m.Kind.Arrow == nil || m.Kind.Arrow.Arrow == nil {
		t.Fatalf("Map kind did not associate right: %+v", m.Kind)
	}
	if m.Kind.Arrow.Arrow.Arrow != nil {
		t.Error("Map kind has a fourth atom")
	}

	// A parenthesized kind is the left operand, not the right.
	h := file.Decls[2].(*ast.PrimitiveDecl)
	if h.Kind.Paren == nil {
		t.Fatalf("Higher kind lost its parentheses: %+v", h.Kind)
	}
	if h.Kind.Paren.Arrow == nil || h.Kind.Arrow == nil {
		t.Errorf("Higher kind = %+v", h.Kind)
	}
}

func TestAliasParameters(t *testing.T) {
	file := parse(t, `alias Applied<f: type -> type, T> = f<T>`)

	a := file.Decls[0].(*ast.AliasDecl)
	if len(a.Params) != 2 {
		t.Fatalf("got %d params, want 2", len(a.Params))
	}
	if a.Params[0].Kind == nil {
		t.Error("first param lost its kind annotation")
	}
	if a.Params[1].Kind != nil {
		t.Error("second param gained a kind annotation")
	}
	if a.Target.N != "f" || len(a.Target.Args) != 1 {
		t.Errorf("target = %+v", a.Target)
	}
}

func TestTypeRefForms(t *testing.T) {
	tests := []struct {
		src   string
		check func(*testing.T, *ast.TypeRef)
	}{
		{"[T]", func(t *testing.T, r *ast.TypeRef) {
			if r.List == nil || r.List.N != "T" {
				t.Errorf("list = %+v", r)
			}
		}},
		{"{T}", func(t *testing.T, r *ast.TypeRef) {
			if r.Set == nil || r.Set.N != "T" {
				t.Errorf("set = %+v", r)
			}
		}},
		{"{K -> V}", func(t *testing.T, r *ast.TypeRef) {
			if r.MapKey == nil || r.MapValue == nil {
				t.Errorf("map = %+v", r)
			}
		}},
		{"T?", func(t *testing.T, r *ast.TypeRef) {
			if !r.Optional || r.Nullable {
				t.Errorf("optional = %+v", r)
			}
		}},
		{"T | null", func(t *testing.T, r *ast.TypeRef) {
			if r.Optional || !r.Nullable {
				t.Errorf("nullable = %+v", r)
			}
		}},
		{"T? | null", func(t *testing.T, r *ast.TypeRef) {
			if !r.Optional || !r.Nullable {
				t.Errorf("both = %+v", r)
			}
		}},
		{"common.Address", func(t *testing.T, r *ast.TypeRef) {
			if r.Qualifier != "common" || r.N != "Address" {
				t.Errorf("qualified = %+v", r)
			}
		}},
		{"Map<string, [T]>", func(t *testing.T, r *ast.TypeRef) {
			if len(r.Args) != 2 || r.Args[1].Type == nil || r.Args[1].Type.List == nil {
				t.Errorf("args = %+v", r)
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			file := parse(t, "alias X = "+tt.src)
			tt.check(t, file.Decls[0].(*ast.AliasDecl).Target)
		})
	}
}

func TestDocComments(t *testing.T) {
	file := parse(t, `
/// A handler table.
/// Keyed by event name.
alias Handler = {string -> [Event]}
`)

	doc := file.Decls[0].Head().Doc
	if len(doc) != 2 || doc[0] != "A handler table." {
		t.Errorf("doc = %q", doc)
	}
}

func TestWhitespaceInsignificant(t *testing.T) {
	oneLine := parse(t, `primitive string primitive int alias A = string`)
	if len(oneLine.Decls) != 3 {
		t.Fatalf("got %d decls on one line, want 3", len(oneLine.Decls))
	}
}

func TestErrorsAccumulate(t *testing.T) {
	msg := parseErr(t, `
import "a.tdl"
alias Broken =
`)
	if !strings.Contains(msg, "expected as") {
		t.Errorf("error missing the import problem: %s", msg)
	}
}

func TestReservedKeywordsCannotName(t *testing.T) {
	if msg := parseErr(t, `alias mixin = string`); !strings.Contains(msg, "expected identifier") {
		t.Errorf("error = %s", msg)
	}
}

func TestContextualKeywordsAreIdentifiers(t *testing.T) {
	for _, name := range []string{"owned", "deprecated", "min", "max", "length", "matches", "oneOf", "unique"} {
		t.Run(name, func(t *testing.T) {
			file := parse(t, "alias "+name+" = string")
			if got := file.Decls[0].Name(); got != name {
				t.Errorf("name = %q, want %q", got, name)
			}
		})
	}
}

func TestNewtype(t *testing.T) {
	file := parse(t, `type Email: string`)

	d := file.Decls[0].(*ast.NewtypeDecl)
	if d.N != "Email" || d.Base.N != "string" {
		t.Errorf("newtype = %+v", d)
	}
}

// A body makes the colon list conformance; a newtype takes one base.
func TestTypeForms(t *testing.T) {
	file := parse(t, `
type Money { amount: decimal }
type Order<T>: Entity requires Ord<T> { }
type Email: string where { length(..254) }
`)

	if d := file.Decls[0].(*ast.StructDecl); d.Keyword != "type" || len(d.Conforms) != 0 {
		t.Errorf("Money = %+v", d)
	}
	if d := file.Decls[1].(*ast.StructDecl); len(d.Conforms) != 1 || d.Conforms[0].N != "Entity" || len(d.Requires) != 1 {
		t.Errorf("Order = %+v", d)
	}
	if d := file.Decls[2].(*ast.NewtypeDecl); d.Base.N != "string" || len(d.Constraints) != 1 {
		t.Errorf("Email = %+v", d)
	}

	if msg := parseErr(t, "type Email: string, Entity"); !strings.Contains(msg, "a newtype has one base") {
		t.Errorf("error = %s", msg)
	}
	if msg := parseErr(t, "type Tags: [string] { }"); !strings.Contains(msg, "expected a class") {
		t.Errorf("error = %s", msg)
	}
}

func TestStructDecls(t *testing.T) {
	file := parse(t, `
type Order: Entity, Tenanted requires Ord<T> {
  id: OrderId
  sku: string
  include Timestamps
  items: [LineItem] owned
  status: Status = Draft
  deprecated("gone soon") legacy: string
}

mixin Timestamps { createdAt: instant }
`)

	order := file.Decls[0].(*ast.StructDecl)
	if order.Keyword != "type" {
		t.Errorf("keyword = %q", order.Keyword)
	}
	if len(order.Conforms) != 2 || len(order.Requires) != 1 {
		t.Errorf("conforms %d, requires %d", len(order.Conforms), len(order.Requires))
	}
	if len(order.Members) != 6 {
		t.Fatalf("got %d members, want 6", len(order.Members))
	}
	if _, ok := order.Members[2].(*ast.Include); !ok {
		t.Errorf("third member is not an include: %T", order.Members[2])
	}
	if f := order.Members[3].(*ast.Field); !f.Owned {
		t.Errorf("items lost `owned`: %+v", f)
	}
	if f := order.Members[4].(*ast.Field); f.Default == nil || f.Default.Kind != ast.LitName {
		t.Errorf("status default = %+v", f.Default)
	}
	if f := order.Members[5].(*ast.Field); f.Dep == nil || f.Dep.Reason != "gone soon" {
		t.Errorf("legacy deprecation = %+v", f.Dep)
	}

	if file.Decls[1].(*ast.StructDecl).Keyword != "mixin" {
		t.Error("mixin keyword lost")
	}
}

func TestContextualModifiersAsFieldNames(t *testing.T) {
	file := parse(t, `type V {
  deprecated: bool
  owned: int
  deprecated id: string
}`)

	members := file.Decls[0].(*ast.StructDecl).Members
	if len(members) != 3 {
		t.Fatalf("got %d members, want 3", len(members))
	}
	for i, want := range []string{"deprecated", "owned"} {
		f := members[i].(*ast.Field)
		if f.N != want || f.Dep != nil {
			t.Errorf("member %d = %+v, want a field named %q", i, f, want)
		}
	}
	if f := members[2].(*ast.Field); f.Dep == nil || f.N != "id" {
		t.Errorf("last member = %+v", f)
	}
}

func TestEnumVariants(t *testing.T) {
	file := parse(t, `enum Payment {
  Card { last4: string brand: CardBrand }
  deprecated Credit
  Cash
}`)

	d := file.Decls[0].(*ast.EnumDecl)
	if len(d.Variants) != 3 {
		t.Fatalf("got %d variants, want 3", len(d.Variants))
	}
	if len(d.Variants[0].Fields) != 2 {
		t.Errorf("Card payload = %d fields", len(d.Variants[0].Fields))
	}
	if d.Variants[1].Dep == nil {
		t.Error("Credit lost its deprecation")
	}
	if len(d.Variants[2].Fields) != 0 {
		t.Error("Cash gained a payload")
	}
}

// A member missing its colon reports one error, and parsing resumes at the
// next `name:`.
func TestMemberRecoveryResumesAtNextField(t *testing.T) {
	_, err := parser.Parse("test.tdl", strings.NewReader("type A {\n  foo bar baz\n  y: string\n}\n"))
	var errs parser.ErrorList
	if !errors.As(err, &errs) {
		t.Fatalf("err = %v, want an ErrorList", err)
	}
	if len(errs) != 1 {
		t.Errorf("got %d errors, want 1: %v", len(errs), err)
	}
}

// Recovery stops at a `name:` and parses that field, so its own error is
// reported too.
func TestMemberRecoveryReportsTheNextFieldsError(t *testing.T) {
	msg := parseErr(t, "type A {\n  foo bar\n  y:\n}\n")
	if !strings.Contains(msg, "test.tdl:2:7") || !strings.Contains(msg, "test.tdl:4:1") {
		t.Errorf("want errors at 2:7 and 4:1, got %s", msg)
	}
}

// Only an identifier, or a reserved word followed by `:`, names a field.
func TestFieldNameRejectsOtherTokens(t *testing.T) {
	for _, src := range []string{
		"type A { 1: string }",
		`type A { "x": string }`,
	} {
		t.Run(src, func(t *testing.T) {
			if msg := parseErr(t, src); !strings.Contains(msg, "expected a field name") {
				t.Errorf("error = %s", msg)
			}
		})
	}
}

func TestEnumValuesRejected(t *testing.T) {
	if msg := parseErr(t, `enum Role { Admin = "admin" }`); !strings.Contains(msg, "carry fields, not values") {
		t.Errorf("error = %s", msg)
	}
}

func TestCommasRejectedInBlocks(t *testing.T) {
	if msg := parseErr(t, "type P {\n  x: int,\n  y: int\n}"); !strings.Contains(msg, "not separators inside a block") {
		t.Errorf("error = %s", msg)
	}
}

func TestDeprecatedDecl(t *testing.T) {
	file := parse(t, `
deprecated("use Contact")
type Legacy: Entity { id: string }
`)

	dep := file.Decls[0].Head().Dep
	if dep == nil || dep.Reason != "use Contact" {
		t.Errorf("deprecation = %+v", dep)
	}
}

func TestTargetBlock(t *testing.T) {
	file := parse(t, `target go for billing {
  out("./gen/go")
  package("github.com/acme/billing")
  User {
    name("Account")
    email => tag("x")
  }
  Order.items => slice
}`)

	d := file.Decls[0].(*ast.TargetDecl)
	if d.N != "go" || d.For != "billing" {
		t.Errorf("target = %+v", d)
	}
	if len(d.Entries) != 4 {
		t.Fatalf("got %d entries, want 4", len(d.Entries))
	}

	// A reserved keyword is a legal directive name.
	if got := d.Entries[1].Directive.N; got != "package" {
		t.Errorf("second directive = %q, want package", got)
	}
	if nested := d.Entries[2]; nested.Path != "User" || len(nested.Entries) != 2 {
		t.Errorf("nested block = %+v", nested)
	}
	if last := d.Entries[3]; last.Path != "Order.items" || last.Directive.N != "slice" {
		t.Errorf("last entry = %+v", last)
	}
}

func TestDirectiveArguments(t *testing.T) {
	file := parse(t, `target go for p {
  foreign("a", "b")
  slice
  numbers(1, 2.5, true, [1, 2])
  none()
  empty([])
}`)

	entries := file.Decls[0].(*ast.TargetDecl).Entries
	if got := len(entries[0].Directive.Args); got != 2 {
		t.Errorf("foreign args = %d, want 2", got)
	}
	if got := len(entries[1].Directive.Args); got != 0 {
		t.Errorf("slice args = %d, want 0", got)
	}
	args := entries[2].Directive.Args
	if len(args) != 4 || args[3].Kind != ast.LitList || len(args[3].Items) != 2 {
		t.Errorf("numbers args = %+v", args)
	}
	if got := len(entries[3].Directive.Args); got != 0 {
		t.Errorf("none() args = %d, want 0", got)
	}
	if args := entries[4].Directive.Args; len(args) != 1 || args[0].Kind != ast.LitList || len(args[0].Items) != 0 {
		t.Errorf("empty([]) args = %+v", args)
	}
}

// Directive arguments and list items need commas between them.
func TestArgumentsAndItemsNeedCommas(t *testing.T) {
	for _, src := range []string{
		"target go for p { numbers(1 2) }",
		"type T { xs: [int] = [1 2] }",
	} {
		t.Run(src, func(t *testing.T) {
			if msg := parseErr(t, src); !strings.Contains(msg, "expected") {
				t.Errorf("error = %s", msg)
			}
		})
	}
}

// A reserved word followed by `:` is a field name; the prelude relies on it.
func TestKeywordFieldNames(t *testing.T) {
	file := parse(t, `type V {
  value: string
  type: string
  unit: string
  target: string
  include: string
  where: string
}`)

	members := file.Decls[0].(*ast.StructDecl).Members
	if len(members) != 6 {
		t.Fatalf("got %d members, want 6", len(members))
	}
	for i, want := range []string{"value", "type", "unit", "target", "include", "where"} {
		f, ok := members[i].(*ast.Field)
		if !ok {
			t.Fatalf("member %d is %T, want a field", i, members[i])
		}
		if f.N != want {
			t.Errorf("member %d = %q, want %q", i, f.N, want)
		}
	}
}

// A field named `where` is not the previous field's constraint block.
func TestWhereFieldNameAfterAField(t *testing.T) {
	file := parse(t, `type V {
  a: string
  where: int where { min(0) }
  b: string
}`)

	members := file.Decls[0].(*ast.StructDecl).Members
	if len(members) != 3 {
		t.Fatalf("got %d members, want 3", len(members))
	}

	fields := make([]*ast.Field, len(members))
	for i, want := range []string{"a", "where", "b"} {
		f, ok := members[i].(*ast.Field)
		if !ok {
			t.Fatalf("member %d is %T, want a field", i, members[i])
		}
		if f.N != want {
			t.Errorf("member %d = %q, want %q", i, f.N, want)
		}
		fields[i] = f
	}

	if n := len(fields[0].Constraints); n != 0 {
		t.Errorf("field a took %d constraints, want none", n)
	}
	if cs := fields[1].Constraints; len(cs) != 1 || cs[0].N != "min" {
		t.Errorf("field where constraints = %+v, want min", cs)
	}
	if n := len(fields[2].Constraints); n != 0 {
		t.Errorf("field b took %d constraints, want none", n)
	}
}

func TestUnionIsAnOrdinaryIdentifier(t *testing.T) {
	file := parse(t, `type union { x: string }
type W<union> { u: union }`)

	if got := file.Decls[0].(*ast.StructDecl).N; got != "union" {
		t.Errorf("declaration name = %q, want \"union\"", got)
	}

	w := file.Decls[1].(*ast.StructDecl)
	if len(w.Params) != 1 || w.Params[0].N != "union" {
		t.Errorf("type params = %+v, want one named union", w.Params)
	}
	if got := w.Members[0].(*ast.Field).Type.N; got != "union" {
		t.Errorf("field type = %q, want \"union\"", got)
	}
}

func TestIncludeStillParses(t *testing.T) {
	file := parse(t, `type V { include Timestamps }`)
	if _, ok := file.Decls[0].(*ast.StructDecl).Members[0].(*ast.Include); !ok {
		t.Error("include parsed as something else")
	}
}

func TestConstraints(t *testing.T) {
	file := parse(t, `type Email: string where {
  matches(/^[^@]+@[^@]+$/)
  length(3..254)
  unique
}`)

	cs := file.Decls[0].(*ast.NewtypeDecl).Constraints
	if len(cs) != 3 {
		t.Fatalf("got %d constraints, want 3", len(cs))
	}

	if cs[0].N != "matches" || cs[0].Args[0].Kind != ast.LitRegex {
		t.Errorf("matches = %+v", cs[0])
	}
	if got := cs[0].Args[0].Text; got != "^[^@]+@[^@]+$" {
		t.Errorf("regex body = %q", got)
	}
	if cs[1].Args[0].Kind != ast.LitRange {
		t.Fatalf("length arg = %+v", cs[1].Args[0])
	}
	if r := cs[1].Args[0]; r.Lo.Text != "3" || r.Hi.Text != "254" {
		t.Errorf("range = %+v", r)
	}
	if len(cs[2].Args) != 0 {
		t.Errorf("unique took arguments: %+v", cs[2])
	}
}

func TestRangeForms(t *testing.T) {
	tests := []struct {
		src    string
		lo, hi string
	}{
		{"3..254", "3", "254"},
		{"1..", "1", ""},
		{"..64", "", "64"},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			file := parse(t, "type T: string where { length("+tt.src+") }")
			arg := file.Decls[0].(*ast.NewtypeDecl).Constraints[0].Args[0]
			if arg.Kind != ast.LitRange {
				t.Fatalf("kind = %v", arg.Kind)
			}
			var lo, hi string
			if arg.Lo != nil {
				lo = arg.Lo.Text
			}
			if arg.Hi != nil {
				hi = arg.Hi.Text
			}
			if lo != tt.lo || hi != tt.hi {
				t.Errorf("got %q..%q, want %q..%q", lo, hi, tt.lo, tt.hi)
			}
		})
	}
}

func TestUnknownConstraintParses(t *testing.T) {
	file := parse(t, `type E: Entity { x: int where { between(0, 100) } }`)

	f := file.Decls[0].(*ast.StructDecl).Members[0].(*ast.Field)
	if len(f.Constraints) != 1 || f.Constraints[0].N != "between" {
		t.Fatalf("constraints = %+v", f.Constraints)
	}
	if len(f.Constraints[0].Args) != 2 {
		t.Errorf("got %d args, want 2", len(f.Constraints[0].Args))
	}
}

func TestConstraintWithEmptyArguments(t *testing.T) {
	file := parse(t, `type E: Entity { x: int where { between() } }`)

	f := file.Decls[0].(*ast.StructDecl).Members[0].(*ast.Field)
	if len(f.Constraints) != 1 || len(f.Constraints[0].Args) != 0 {
		t.Errorf("constraints = %+v", f.Constraints)
	}
}

func TestFieldConstraintsThenDefault(t *testing.T) {
	file := parse(t, `type E: Entity { status: Status where { unique } = Draft }`)

	f := file.Decls[0].(*ast.StructDecl).Members[0].(*ast.Field)
	if len(f.Constraints) != 1 {
		t.Errorf("constraints = %+v", f.Constraints)
	}
	if f.Default == nil || f.Default.Text != "Draft" {
		t.Errorf("default = %+v", f.Default)
	}
}

func TestConstraintBlockNeedsWhere(t *testing.T) {
	if msg := parseErr(t, "type Email: string {\n  length(3..254)\n}"); !strings.Contains(msg, "expected :") {
		t.Errorf("error = %s", msg)
	}
}

func TestRegexVersusDivision(t *testing.T) {
	file := parse(t, `type Path: string where { matches(/a\/b/) }`)

	arg := file.Decls[0].(*ast.NewtypeDecl).Constraints[0].Args[0]
	if arg.Kind != ast.LitRegex || arg.Text != `a\/b` {
		t.Errorf("regex = %v %q", arg.Kind, arg.Text)
	}
}

func TestUnterminatedRegex(t *testing.T) {
	if msg := parseErr(t, "type T: string where { matches(/nope) }"); !strings.Contains(msg, "unterminated regex") {
		t.Errorf("error = %s", msg)
	}
}

func TestClassDecl(t *testing.T) {
	file := parse(t, `class Auditable: Timestamped requires Ord<T> {
  type Cursor: type
  createdAt: instant
}`)

	d := file.Decls[0].(*ast.ClassDecl)
	if len(d.Conforms) != 1 || len(d.Requires) != 1 {
		t.Errorf("conforms %d, requires %d", len(d.Conforms), len(d.Requires))
	}
	if len(d.Members) != 2 {
		t.Fatalf("got %d members, want 2", len(d.Members))
	}
	req, ok := d.Members[0].(*ast.AssocTypeReq)
	if !ok {
		t.Fatalf("first member is %T, want an associated type", d.Members[0])
	}
	if req.N != "Cursor" || req.Kind == nil {
		t.Errorf("assoc type = %+v", req)
	}
	if _, ok := d.Members[1].(*ast.Field); !ok {
		t.Errorf("second member is %T, want a field", d.Members[1])
	}
}

func TestClassKeywordFields(t *testing.T) {
	file := parse(t, `class C {
  type: string
  unit: string
}`)

	members := file.Decls[0].(*ast.ClassDecl).Members
	for i, want := range []string{"type", "unit"} {
		f, ok := members[i].(*ast.Field)
		if !ok {
			t.Fatalf("member %d is %T, want a field", i, members[i])
		}
		if f.N != want {
			t.Errorf("member %d = %q, want %q", i, f.N, want)
		}
	}
}

func TestClassFieldDocComment(t *testing.T) {
	file := parse(t, `class C {
  /// When it was made.
  createdAt: instant
}`)

	f := file.Decls[0].(*ast.ClassDecl).Members[0].(*ast.Field)
	if len(f.Doc) != 1 || !strings.Contains(f.Doc[0], "When it was made.") {
		t.Errorf("doc = %q", f.Doc)
	}
	if len(f.DocP) != 1 || f.DocP[0].Line != 2 {
		t.Errorf("doc positions = %+v", f.DocP)
	}
}

func TestFunDeps(t *testing.T) {
	file := parse(t, `class Projection<from, to, extra> | from -> to, from to -> extra { }`)

	deps := file.Decls[0].(*ast.ClassDecl).FunDeps
	if len(deps) != 2 {
		t.Fatalf("got %d fundeps, want 2", len(deps))
	}
	if len(deps[0].From) != 1 || deps[0].To[0] != "to" {
		t.Errorf("first fundep = %+v", deps[0])
	}
	if len(deps[1].From) != 2 || deps[1].To[0] != "extra" {
		t.Errorf("second fundep = %+v", deps[1])
	}
}

func TestInstanceForms(t *testing.T) {
	file := parse(t, `
instance Auditable<shipping.Address>
instance Auditable for shipping.Address
instance Paged for OrderList {
  type Cursor = OrderCursor
}
instance <T> Auditable<Page<T>> requires Auditable<T>
`)

	if len(file.Decls) != 4 {
		t.Fatalf("got %d decls, want 4", len(file.Decls))
	}

	// The tree records which of the two equivalent forms was written.
	args := file.Decls[0].(*ast.InstanceDecl)
	if args.For != nil || len(args.Class.Args) != 1 {
		t.Errorf("argument form = %+v", args)
	}
	sugar := file.Decls[1].(*ast.InstanceDecl)
	if sugar.For == nil || sugar.For.Qualifier != "shipping" {
		t.Errorf("for form = %+v", sugar)
	}

	binds := file.Decls[2].(*ast.InstanceDecl).Binds
	if len(binds) != 1 || binds[0].N != "Cursor" || binds[0].Target.N != "OrderCursor" {
		t.Errorf("binds = %+v", binds)
	}

	conditional := file.Decls[3].(*ast.InstanceDecl)
	if len(conditional.Params) != 1 || len(conditional.Requires) != 1 {
		t.Errorf("conditional instance = %+v", conditional)
	}
}

func TestInstanceNeedsSubject(t *testing.T) {
	if msg := parseErr(t, "instance Auditable"); !strings.Contains(msg, "expected type arguments or 'for'") {
		t.Errorf("error = %s", msg)
	}
}

func TestUnitDecls(t *testing.T) {
	file := parse(t, `
unit kg
unit N = kg*m/s^2
unit Hz = s^-1
unit Complex = (kg*m)/(s^2*m)
`)

	if len(file.Decls) != 4 {
		t.Fatalf("got %d decls, want 4", len(file.Decls))
	}

	if base := file.Decls[0].(*ast.UnitDecl); base.Expr != nil {
		t.Errorf("base unit gained an expression: %+v", base.Expr)
	}

	// A flat sequence of terms, each carrying its operator.
	n := file.Decls[1].(*ast.UnitDecl).Expr
	if len(n.Terms) != 3 {
		t.Fatalf("N has %d terms, want 3", len(n.Terms))
	}
	if n.Terms[0].Op != "" || n.Terms[1].Op != "*" || n.Terms[2].Op != "/" {
		t.Errorf("operators = %q %q %q", n.Terms[0].Op, n.Terms[1].Op, n.Terms[2].Op)
	}
	if n.Terms[0].Exp != 1 || n.Terms[2].Exp != 2 {
		t.Errorf("exponents = %d %d", n.Terms[0].Exp, n.Terms[2].Exp)
	}

	if exp := file.Decls[2].(*ast.UnitDecl).Expr.Terms[0].Exp; exp != -1 {
		t.Errorf("Hz exponent = %d, want -1", exp)
	}

	compound := file.Decls[3].(*ast.UnitDecl).Expr
	if compound.Terms[0].Paren == nil || compound.Terms[1].Paren == nil {
		t.Errorf("parenthesized terms lost: %+v", compound.Terms)
	}
}

// A bare name in `<...>` is a type reference; an operator makes it a unit.
func TestUnitVersusTypeArguments(t *testing.T) {
	tests := []struct {
		src    string
		isUnit bool
	}{
		{"decimal<kg>", false},
		{"decimal<kg*m/s^2>", true},
		{"decimal<m^3>", true},
		{"decimal<(kg*m)/s>", true},
		{"Map<string, int>", false},
		{"decimal<(kg)>", true},
		{"decimal<((kg*m))^2/s>", true},
		{"Page<(A | B)>", false},
		{"Page<(A | B)?>", false},
		{"Page<(A)?>", false},
		{"Page<(A) | null>", false},
		{"Page<([A])>", false},
		{"Page<(A | B) | C>", false},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			file := parse(t, "alias X = "+tt.src)
			target := file.Decls[0].(*ast.AliasDecl).Target
			arg := target.Args[0]
			if (arg.Unit != nil) != tt.isUnit {
				t.Errorf("unit = %v, want %v (arg %+v)", arg.Unit != nil, tt.isUnit, arg)
			}
			if got := ast.PrintTypeRef(target); got != tt.src {
				t.Errorf("printed %s", got)
			}
		})
	}
}

// Only a bare unqualified name starts a unit; a decorated or qualified one
// stays a type reference, and the operator after it is an error.
func TestDecoratedTypeArgumentIsNotAUnit(t *testing.T) {
	for _, src := range []string{
		"alias X = decimal<m? / s>",
		"alias X = decimal<m | null / s>",
		"alias X = decimal<si.kg * m>",
	} {
		t.Run(src, func(t *testing.T) {
			parseErr(t, src)
		})
	}
}

func TestUnitExponentMustBeInteger(t *testing.T) {
	if msg := parseErr(t, "unit Bad = kg^x"); !strings.Contains(msg, "expected a unit exponent") {
		t.Errorf("error = %s", msg)
	}
}

// Two or more alternatives are a union; one alternative with `| null` or
// in parentheses stays itself.
func TestUnions(t *testing.T) {
	tests := []struct {
		src      string
		alts     int
		nullable bool
	}{
		{"A | B", 2, false},
		{"a.A | [B] | {string -> C}", 3, false},
		{"A | B | null", 2, true},
		{"A | null", 0, true},
		{"A? | null", 0, true},
		{"(A | B)?", 0, false},
		{"(A | B)? | null", 0, true},
		{"(A | B) | C", 2, false},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			target := parse(t, "alias X = "+tt.src).Decls[0].(*ast.AliasDecl).Target
			if len(target.Union) != tt.alts || target.Nullable != tt.nullable {
				t.Errorf("got %d alternatives, nullable %v", len(target.Union), target.Nullable)
			}
			if got := ast.PrintTypeRef(target); got != tt.src {
				t.Errorf("printed %s", got)
			}
			if want := len("alias X = " + tt.src); target.E.Offset != want {
				t.Errorf("ends at offset %d, want %d", target.E.Offset, want)
			}
		})
	}

	optional := parse(t, "alias X = (A | B)?").Decls[0].(*ast.AliasDecl).Target
	if !optional.Optional || len(optional.Paren.Union) != 2 {
		t.Errorf("(A | B)? = %+v", optional)
	}
}

func TestUnionErrors(t *testing.T) {
	tests := []struct{ src, want string }{
		{"A | B?", "`?` binds to one type; write (A | B)? for an optional union"},
		{"A? | B | null", "write (A | B)? | null for an optional union"},
		{"[A]? | b.B?", "write ([A] | b.B)? for an optional union"},
		{"null | A", "null is the last alternative; write `T | null`"},
		{"A | null | B", "null is the last alternative"},
		{"A | null | null", "null is the last alternative"},
		{"(A | B", "expected )"},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			if msg := parseErr(t, "alias X = "+tt.src); !strings.Contains(msg, tt.want) {
				t.Errorf("error = %s", msg)
			}
		})
	}
}

func TestAUnionIsNotAClass(t *testing.T) {
	if msg := parseErr(t, "type T: A | B {\n}"); !strings.Contains(msg, "expected a class, got a type") {
		t.Errorf("error = %s", msg)
	}
}

// A parenthesized list followed by `->` is a function; `T -> R` is the
// one-parameter shorthand, binding looser than `|` and `?`.
func TestFunctions(t *testing.T) {
	tests := []struct {
		src    string
		params []string // each parameter's name, "_" for an unnamed one
		short  bool
		result string // "" for no result
	}{
		{"(id: string, locale: string) -> Widget", []string{"id", "locale"}, false, "Widget"},
		{"(Widget) -> bool", []string{"_"}, false, "bool"},
		{"() -> Widget", nil, false, "Widget"},
		{"(Widget) -> ()", []string{"_"}, false, ""},
		{"(A, [B]) -> {string -> C}", []string{"_", "_"}, false, "{string -> C}"},
		{"Widget -> bool", []string{"_"}, true, "bool"},
		{"A -> B -> C", []string{"_"}, true, "B -> C"},
		{"(A -> B) -> C", []string{"_"}, false, "C"},
		{"A | B -> C?", []string{"_"}, true, "C?"},
		{"(A)? -> B", []string{"_"}, true, "B"},
		{"(a: A) -> B | C", []string{"a"}, false, "B | C"},
		{"A -> () -> B", []string{"_"}, true, "() -> B"},
		{"(type: string) -> T", []string{"type"}, false, "T"},
		{"Option<(A) -> B>", nil, false, ""},
		{"[(Widget) -> bool]", nil, false, ""},
		{"{string -> ((a: A, b: B) -> C)}", nil, false, ""},
		{"((A) -> B)?", nil, false, ""},
		{"X | ((A) -> B)", nil, false, ""},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			target := parse(t, "alias X = "+tt.src).Decls[0].(*ast.AliasDecl).Target
			if got := ast.PrintTypeRef(target); got != tt.src {
				t.Errorf("printed %s", got)
			}
			if want := len("alias X = " + tt.src); target.E.Offset != want {
				t.Errorf("ends at offset %d, want %d", target.E.Offset, want)
			}
			f := target.Func
			if tt.params == nil && tt.result == "" {
				if f != nil {
					t.Errorf("got a function, want another form")
				}
				return
			}
			if f == nil {
				t.Fatalf("got %+v, want a function", target)
			}
			var names []string
			for _, p := range f.Params {
				n := p.N
				if n == "" {
					n = "_"
				}
				names = append(names, n)
			}
			if strings.Join(names, ",") != strings.Join(tt.params, ",") || f.Short != tt.short {
				t.Errorf("params %v short %v", names, f.Short)
			}
			if got := ast.PrintTypeRef(f.Result); got != tt.result {
				t.Errorf("result %q, want %q", got, tt.result)
			}
		})
	}
}

func TestFunctionErrors(t *testing.T) {
	tests := []struct {
		src  string
		want string
	}{
		{"(a: A, B) -> C", "test.tdl:1:18: parameters are all named or all unnamed"},
		{"(A, b: B) -> C", "test.tdl:1:15: parameters are all named or all unnamed"},
		{"(a: A)", "expected -> after a parameter list"},
		{"(A, B)", "expected -> after a parameter list"},
		{"()", "expected -> after a parameter list"},
		{"(a: A) | B", "expected -> after a parameter list"},
		{"{K -> A -> B}", "expected }"},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			if msg := parseErr(t, "alias X = "+tt.src); !strings.Contains(msg, tt.want) {
				t.Errorf("error = %s", msg)
			}
		})
	}
}

// `name(params) -> R` in a body is the field `name: (params) -> R`.
func TestMemberSugar(t *testing.T) {
	file := parse(t, `type WidgetService {
  getWidget(id: string, locale: string) -> Widget
  notify(w: Widget)
  find: (query: string) -> [Widget]
}

class Store<T> {
  get(id: string) -> T
}`)

	members := file.Decls[0].(*ast.StructDecl).Members
	get := members[0].(*ast.Field)
	if !get.Method || get.N != "getWidget" || len(get.Type.Func.Params) != 2 || get.Type.Func.Result.N != "Widget" {
		t.Errorf("getWidget = %+v", get)
	}
	if notify := members[1].(*ast.Field); !notify.Method || notify.Type.Func.Result != nil {
		t.Errorf("notify = %+v", notify)
	}
	if find := members[2].(*ast.Field); find.Method || find.Type.Func == nil {
		t.Errorf("find = %+v", find)
	}
	if get := file.Decls[1].(*ast.ClassDecl).Members[0].(*ast.Field); !get.Method {
		t.Errorf("class get = %+v", get)
	}
}
