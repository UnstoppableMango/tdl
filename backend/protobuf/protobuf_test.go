package protobuf_test

import (
	"context"
	"maps"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/bufbuild/protocompile/experimental/incremental"
	"github.com/bufbuild/protocompile/experimental/incremental/queries"
	protoir "github.com/bufbuild/protocompile/experimental/ir"
	"github.com/bufbuild/protocompile/experimental/report"
	"github.com/bufbuild/protocompile/experimental/source"

	"github.com/unstoppablemango/tdl/backend/internal/irtest"
	"github.com/unstoppablemango/tdl/backend/protobuf"
	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

func generate(t *testing.T, b *irtest.Builder) *plugin.Response {
	t.Helper()
	resp, err := protobuf.Backend{}.Generate(context.Background(), &plugin.Request{
		Target: protobuf.Name,
		Model:  b.Model,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	return resp
}

// compile returns the response's one file, and asserts protobuf accepts it.
// Parsing would miss a dangling reference or a map keyed by a message.
func compile(t *testing.T, resp *plugin.Response) string {
	t.Helper()
	return compileWith(t, resp, nil)
}

// compileWith is compile with extra files, by path, available to import.
func compileWith(t *testing.T, resp *plugin.Response, extra map[string]string) string {
	t.Helper()
	if len(resp.GetFiles()) != 1 {
		t.Fatalf("files = %d, diagnostics = %+v", len(resp.GetFiles()), uncoded(resp.GetDiagnostics()))
	}
	f := resp.GetFiles()[0]
	sources := map[string]string{f.GetPath(): string(f.GetContent())}
	maps.Copy(sources, extra)
	compileSources(t, sources, f.GetPath())
	return string(f.GetContent())
}

// compileSources asserts protobuf accepts the files at paths compiled
// together, importing from sources or the well-known types. It uses
// protocompile's experimental compiler, the one that handles edition 2024.
func compileSources(t *testing.T, sources map[string]string, paths ...string) {
	t.Helper()
	files := source.NewMap(nil)
	for p, text := range sources {
		files.Add(p, text)
	}
	results, diags, err := incremental.Run(context.Background(), incremental.New(), queries.FDS{
		Opener:    &source.Openers{files, source.WKTs()},
		Session:   new(protoir.Session),
		Workspace: source.NewWorkspace(paths...),
	})
	if err != nil {
		t.Fatalf("compile %v: %v", paths, err)
	}
	if fatal := results[0].Fatal; fatal != nil {
		t.Errorf("%v do not compile: %v\n%v", paths, fatal, sources)
	}
	if text, errs, _ := (report.Renderer{}).RenderString(diags); errs != 0 {
		t.Errorf("%v do not compile:\n%s\n%v", paths, text, sources)
	}
}

// contains asserts on the output with runs of whitespace collapsed.
func contains(t *testing.T, src string, wants ...string) {
	t.Helper()
	flat := collapse(src)
	for _, want := range wants {
		if !strings.Contains(flat, collapse(want)) {
			t.Errorf("output missing %q:\n%s", want, src)
		}
	}
}

func absent(t *testing.T, src string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(src, u) {
			t.Errorf("output has %q:\n%s", u, src)
		}
	}
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func structure(name string, kind ir.StructKind, fields ...*ir.Field) *ir.Decl {
	return &ir.Decl{
		Meta: &ir.Meta{Name: name},
		Node: &ir.Decl_Structure{Structure: &ir.Struct{Kind: kind, Fields: fields}},
	}
}

func value(name string, fields ...*ir.Field) *ir.Decl {
	return structure(name, ir.StructKind_STRUCT_KIND_VALUE, fields...)
}

func enum(name string, variants ...*ir.Variant) *ir.Decl {
	return &ir.Decl{
		Meta: &ir.Meta{Name: name},
		Node: &ir.Decl_Enumeration{Enumeration: &ir.Enum{Variants: variants}},
	}
}

func variant(name string, fields ...*ir.Field) *ir.Variant {
	return &ir.Variant{Meta: &ir.Meta{Name: name}, Fields: fields}
}

func renamed(n string) []*ir.Directive {
	return []*ir.Directive{{
		Name: "name", Target: protobuf.Name, Args: []*ir.Literal{irtest.Text(n)},
		Position: &ir.Position{Filename: "shop.tdl", Line: 7},
	}}
}

func number(n string) *ir.Directive {
	return &ir.Directive{Name: "number", Target: protobuf.Name, Args: []*ir.Literal{{Kind: ir.LiteralKind_LITERAL_KIND_INT, Text: n}}}
}

func TestDescribe(t *testing.T) {
	d := protobuf.Backend{}.Describe()
	if d.Name != "protobuf" || !d.Reuse {
		t.Errorf("description = %+v", d)
	}
	declared := map[string]bool{}
	for _, spec := range d.Directives {
		declared[spec.GetName()] = true
	}
	for _, want := range []string{"package", "name", "number", "foreign"} {
		if !declared[want] {
			t.Errorf("directive %q is acted on but not declared", want)
		}
	}
}

func TestMessages(t *testing.T) {
	b := irtest.New("shop.billing")
	b.Own(value("LineItem",
		irtest.Field("sku", b.Named("string")),
		irtest.Field("quantity", b.Named("int")),
	))
	b.Own(structure("Order", ir.StructKind_STRUCT_KIND_ENTITY,
		irtest.Field("id", b.Named("uuid")),
		irtest.Field("placedAt", b.Named("instant")),
		irtest.Field("items", b.Named("List", b.Named("LineItem"))),
		irtest.Field("tags", b.Named("Set", b.Named("string"))),
		irtest.Field("totals", b.Named("Map", b.Named("string"), b.Named("decimal"))),
		irtest.Field("note", b.Named("Option", b.Named("string"))),
		irtest.Field("took", b.Named("duration")),
		irtest.Field("shipOn", b.Named("Nullable", b.Named("date"))),
		irtest.Field("receipt", b.Named("bytes")),
		irtest.Field("paid", b.Named("bool")),
		irtest.Field("first", b.Named("Option", b.Named("LineItem"))),
	))

	resp := generate(t, b)
	if len(uncoded(resp.GetDiagnostics())) != 0 {
		t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
	}
	src := compile(t, resp)
	if path := resp.GetFiles()[0].GetPath(); path != "shop/billing/billing.proto" {
		t.Errorf("path = %q", path)
	}
	contains(t, src,
		"// Code generated by tdl. DO NOT EDIT.",
		`syntax = "proto3";`,
		"package shop.billing;",
		`import "google/protobuf/duration.proto";`,
		`import "google/protobuf/timestamp.proto";`,
		"message LineItem { string sku = 1; int64 quantity = 2; }",
		"string id = 1;",
		"google.protobuf.Timestamp placed_at = 2;",
		"repeated LineItem items = 3;",
		"repeated string tags = 4;",
		"map<string, string> totals = 5;",
		"optional string note = 6;",
		"google.protobuf.Duration took = 7;",
		"optional string ship_on = 8;",
		"bytes receipt = 9;",
		"bool paid = 10;",
		// A message field already has presence.
		"LineItem first = 11;",
	)
}

func TestFixedWidthNumerics(t *testing.T) {
	b := irtest.New("shop")
	b.Own(value("Sizes",
		irtest.Field("a", b.Named("int32")),
		irtest.Field("b", b.Named("uint32")),
		irtest.Field("c", b.Named("int64")),
		irtest.Field("d", b.Named("uint64")),
		irtest.Field("e", b.Named("float32")),
		irtest.Field("f", b.Named("float64")),
	))

	resp := generate(t, b)
	if len(uncoded(resp.GetDiagnostics())) != 0 {
		t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
	}
	contains(t, compile(t, resp),
		"message Sizes { int32 a = 1; uint32 b = 2; int64 c = 3; uint64 d = 4; float e = 5; double f = 6; }",
	)
}

func TestFixedWidthIntegerMapKeys(t *testing.T) {
	for _, key := range []string{"int32", "uint32", "int64", "uint64"} {
		t.Run(key, func(t *testing.T) {
			b := irtest.New("shop")
			b.Own(value("Index", irtest.Field("m", b.Named("Map", b.Named(key), b.Named("string")))))

			resp := generate(t, b)
			if len(uncoded(resp.GetDiagnostics())) != 0 {
				t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
			}
			contains(t, compile(t, resp), "message Index { map<"+key+", string> m = 1; }")
		})
	}
}

func TestFloatMapKeysAreRefused(t *testing.T) {
	for _, tt := range []struct{ key, proto string }{
		{"float32", "float"},
		{"float64", "double"},
	} {
		t.Run(tt.key, func(t *testing.T) {
			b := irtest.New("shop")
			b.Own(value("Fine", irtest.Field("a", b.Named("string"))))
			b.Own(value("Index", irtest.Field("m", b.Named("Map", b.Named(tt.key), b.Named("string")))))

			resp := generate(t, b)
			diags := uncoded(resp.GetDiagnostics())
			if len(diags) != 1 {
				t.Fatalf("want one warning for Index: %+v", diags)
			}
			if diags[0].GetSeverity() != plugin.Severity_SEVERITY_WARNING {
				t.Errorf("severity = %v", diags[0].GetSeverity())
			}
			want := "a protobuf map key is a string, an integer, or a bool, and this one is " + tt.proto
			if !strings.Contains(diags[0].GetMessage(), want) {
				t.Errorf("message = %q, want it to contain %q", diags[0].GetMessage(), want)
			}
			src := compile(t, resp)
			absent(t, src, "message Index")
			contains(t, src, "message Fine")
		})
	}
}

func TestImportsOnlyWhatIsUsed(t *testing.T) {
	b := irtest.New("shop")
	b.Own(value("Note", irtest.Field("body", b.Named("string"))))
	absent(t, compile(t, generate(t, b)), "import")
}

func TestFieldlessEnum(t *testing.T) {
	b := irtest.New("shop")
	b.Own(enum("Status", variant("Active"), variant("InProgress")))
	b.Own(value("Ticket", irtest.Field("status", b.Named("Option", b.Named("Status")))))

	contains(t, compile(t, generate(t, b)),
		"enum Status { STATUS_UNSPECIFIED = 0; STATUS_ACTIVE = 1; STATUS_IN_PROGRESS = 2; }",
		"optional Status status = 1;",
	)
}

// A reference inside a sum type to a declaration sharing a variant's name
// is fully qualified.
func TestFieldedEnumIsAOneof(t *testing.T) {
	b := irtest.New("shop")
	b.Own(value("Card", irtest.Field("pan", b.Named("string"))))
	b.Own(enum("Payment",
		variant("Card", irtest.Field("last4", b.Named("string")), irtest.Field("card", b.Named("Card"))),
		variant("Cash"),
	))
	b.Own(value("Checkout", irtest.Field("payment", b.Named("Option", b.Named("Payment")))))

	contains(t, compile(t, generate(t, b)),
		"message Payment {",
		"message Card { string last4 = 1; .shop.Card card = 2; }",
		"message Cash {}",
		"oneof variant { Card card = 1; Cash cash = 2; }",
		"Payment payment = 1;",
	)
}

// A list cannot be a oneof member, so it alone is nested in a message.
func TestUnions(t *testing.T) {
	b := irtest.New("shop")
	b.Own(value("Card", irtest.Field("last4", b.Named("string"))))
	b.Own(value("Order", irtest.Field("funds", b.Union(b.Named("Card"), b.Named("string"), b.Named("List", b.Named("int"))))))

	resp := generate(t, b)
	if len(resp.GetDiagnostics()) > 0 {
		t.Errorf("diagnostics = %+v", resp.GetDiagnostics())
	}
	contains(t, compile(t, resp),
		"message CardOrListOrString {",
		"message List { repeated int64 value = 1; }",
		"oneof variant { Card card = 1; List list = 2; string string = 3; }",
		"CardOrListOrString funds = 1;",
	)
}

func TestNewtypesAndAliasesExpand(t *testing.T) {
	b := irtest.New("shop")
	b.Own(&ir.Decl{Meta: &ir.Meta{Name: "Sku"}, Node: &ir.Decl_Newtype{Newtype: &ir.Newtype{Base: b.Named("string")}}})
	b.Own(&ir.Decl{Meta: &ir.Meta{Name: "Email"}, Node: &ir.Decl_Newtype{Newtype: &ir.Newtype{Base: b.Named("Sku")}}})
	b.Own(&ir.Decl{Meta: &ir.Meta{Name: "Tags"}, Node: &ir.Decl_Alias{Alias: &ir.Alias{Target: b.Named("List", b.Named("Sku"))}}})
	b.Own(value("Item",
		irtest.Field("sku", b.Named("Sku")),
		irtest.Field("tags", b.Named("Tags")),
		irtest.Field("byEmail", b.Named("Map", b.Named("Email"), b.Named("int"))),
	))

	src := compile(t, generate(t, b))
	contains(t, src, "string sku = 1;", "repeated string tags = 2;", "map<string, int64> by_email = 3;")
	absent(t, src, "Sku", "Email", "Tags")
}

func TestNumbers(t *testing.T) {
	b := irtest.New("shop")
	pinned := irtest.Field("b", b.Named("string"))
	pinned.Directives = []*ir.Directive{number("10")}
	b.Own(value("Pinned", irtest.Field("a", b.Named("string")), pinned, irtest.Field("c", b.Named("string"))))

	cash := variant("Cash")
	cash.Directives = []*ir.Directive{number("5")}
	b.Own(enum("Payment", variant("Card", irtest.Field("last4", b.Named("string"))), cash))

	closed := variant("Closed")
	closed.Directives = []*ir.Directive{number("9")}
	b.Own(enum("Status", variant("Open"), closed))

	contains(t, compile(t, generate(t, b)),
		"string a = 1; string b = 10; string c = 2;",
		"Card card = 1; Cash cash = 5;",
		"STATUS_OPEN = 1; STATUS_CLOSED = 9;",
	)
}

func TestNumbersProtobufRefuses(t *testing.T) {
	for name, pins := range map[string][2]string{
		"a collision":         {"1", "1"},
		"the reserved range":  {"", "19500"},
		"zero":                {"", "0"},
		"past the last field": {"", "536870912"},
	} {
		t.Run(name, func(t *testing.T) {
			b := irtest.New("shop")
			fields := []*ir.Field{irtest.Field("a", b.Named("string")), irtest.Field("b", b.Named("string"))}
			for i, n := range pins {
				if n != "" {
					fields[i].Directives = []*ir.Directive{number(n)}
				}
			}
			b.Own(value("Broken", fields...))
			b.Own(value("Fine", irtest.Field("a", b.Named("string"))))

			resp := generate(t, b)
			if len(uncoded(resp.GetDiagnostics())) != 1 {
				t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
			}
			src := compile(t, resp)
			absent(t, src, "message Broken")
			contains(t, src, "message Fine")
		})
	}
}

// An inexpressible shape warns and skips its declaration and every
// declaration naming it.
func TestUnsupportedShapesAreSkipped(t *testing.T) {
	for _, tt := range []struct {
		name string
		typ  func(b *irtest.Builder) *ir.ID
	}{
		{"a list of lists", func(b *irtest.Builder) *ir.ID { return b.Named("List", b.Named("List", b.Named("int"))) }},
		{"a list of optionals", func(b *irtest.Builder) *ir.ID { return b.Named("List", b.Named("Option", b.Named("int"))) }},
		{"an optional list", func(b *irtest.Builder) *ir.ID { return b.Named("Option", b.Named("List", b.Named("int"))) }},
		{"an optional optional", func(b *irtest.Builder) *ir.ID {
			return b.Named("Nullable", b.Named("Option", b.Named("int")))
		}},
		{"a map keyed by bytes", func(b *irtest.Builder) *ir.ID { return b.Named("Map", b.Named("bytes"), b.Named("int")) }},
		{"a map keyed by a message", func(b *irtest.Builder) *ir.ID { return b.Named("Map", b.Named("Fine"), b.Named("int")) }},
		{"a map of lists", func(b *irtest.Builder) *ir.ID {
			return b.Named("Map", b.Named("string"), b.Named("List", b.Named("int")))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := irtest.New("shop")
			b.Own(value("Fine", irtest.Field("a", b.Named("string"))))
			b.Own(value("Broken", irtest.Field("x", tt.typ(b))))
			b.Own(value("Holder", irtest.Field("broken", b.Named("Broken"))))

			resp := generate(t, b)
			if len(uncoded(resp.GetDiagnostics())) != 2 {
				t.Errorf("want a warning for Broken and one for Holder: %+v", uncoded(resp.GetDiagnostics()))
			}
			for _, d := range uncoded(resp.GetDiagnostics()) {
				if d.GetSeverity() != plugin.Severity_SEVERITY_WARNING {
					t.Errorf("severity = %v", d.GetSeverity())
				}
			}
			src := compile(t, resp)
			absent(t, src, "message Broken", "message Holder")
			contains(t, src, "message Fine")
		})
	}
}

func TestClassesAndUnitsWarn(t *testing.T) {
	b := irtest.New("shop")
	b.Own(&ir.Decl{Meta: &ir.Meta{Name: "Auditable", Position: &ir.Position{Filename: "shop.tdl", Line: 4}}, Node: &ir.Decl_Class{Class: &ir.Class{}}})
	b.Own(value("Note", irtest.Field("body", b.Named("string"))))

	resp := generate(t, b)
	diags := coded(resp.GetDiagnostics(), "lossy.class")
	if len(diags) != 1 || diags[0].GetPosition().GetLine() != 4 {
		t.Errorf("diagnostics = %+v", resp.GetDiagnostics())
	}
	contains(t, compile(t, resp), "message Note")
}

// The declaration is still emitted.
func TestConstraintsWarn(t *testing.T) {
	b := irtest.New("shop")
	b.Own(&ir.Decl{Meta: &ir.Meta{Name: "Email"}, Node: &ir.Decl_Newtype{Newtype: &ir.Newtype{
		Base:             b.Named("string"),
		ValueConstraints: []*ir.Constraint{{Name: "matches"}},
	}}})
	qty := irtest.Field("quantity", b.Named("int"))
	qty.Constraints = []*ir.Constraint{{Name: "min"}}
	b.Own(value("Line", qty, irtest.Field("email", b.Named("Email"))))

	resp := generate(t, b)
	if diags := coded(resp.GetDiagnostics(), "lossy.constraint"); len(diags) != 2 {
		t.Errorf("diagnostics = %+v", resp.GetDiagnostics())
	}
	contains(t, compile(t, resp), "int64 quantity = 1;", "string email = 2;")
}

func TestNames(t *testing.T) {
	b := irtest.New("shop")
	user := value("User", irtest.Field("email", b.Named("string")))
	user.Directives = []*ir.Directive{{Name: "name", Target: protobuf.Name, Args: []*ir.Literal{irtest.Text("Account")}}}
	user.GetStructure().GetFields()[0].Directives = []*ir.Directive{
		{Name: "name", Target: protobuf.Name, Args: []*ir.Literal{irtest.Text("email_address")}},
		{Name: "name", Target: "go", Args: []*ir.Literal{irtest.Text("Nope")}},
	}
	b.Own(user)
	b.Own(value("Clash", irtest.Field("userId", b.Named("string")), irtest.Field("user_id", b.Named("string"))))

	resp := generate(t, b)
	if len(uncoded(resp.GetDiagnostics())) != 1 {
		t.Errorf("want one warning, for the clash: %+v", uncoded(resp.GetDiagnostics()))
	}
	src := compile(t, resp)
	contains(t, src, "message Account { string email_address = 1; }")
	absent(t, src, "Nope", "message Clash")
}

// A `name` directive protobuf refuses skips its declaration.
func TestInvalidNames(t *testing.T) {
	b := irtest.New("shop")

	decl := value("Bad", irtest.Field("body", b.Named("string")))
	decl.Directives = renamed("a-b")
	b.Own(decl)

	field := irtest.Field("second", b.Named("string"))
	field.Directives = renamed("2nd")
	b.Own(value("BadField", field))

	red := variant("Red")
	red.Directives = renamed("RED COLOR")
	b.Own(enum("BadValue", red, variant("Blue")))

	member := variant("Cash", irtest.Field("amount", b.Named("int")))
	member.Directives = renamed("cash.paid")
	b.Own(enum("BadVariant", member, variant("Card")))

	b.Own(value("Good", irtest.Field("body", b.Named("string"))))

	resp := generate(t, b)
	if len(uncoded(resp.GetDiagnostics())) != 4 {
		t.Errorf("want a warning per invalid name: %+v", uncoded(resp.GetDiagnostics()))
	}
	for _, d := range uncoded(resp.GetDiagnostics()) {
		if d.GetPosition().GetLine() != 7 {
			t.Errorf("a name is reported where it was written: %+v", d)
		}
	}
	src := compile(t, resp)
	contains(t, src, "message Good")
	absent(t, src, "a-b", "2nd", "RED COLOR", "cash.paid")
}

func TestPackageDirective(t *testing.T) {
	block := func(pkg string) []*ir.TargetBlock {
		return []*ir.TargetBlock{{
			Meta: &ir.Meta{Name: protobuf.Name},
			Directives: []*ir.Directive{{
				Name: "package", Target: protobuf.Name, Args: []*ir.Literal{irtest.Text(pkg)},
				Position: &ir.Position{Filename: "shop.tdl", Line: 2},
			}},
		}}
	}

	b := irtest.New("shop")
	b.Own(value("Note", irtest.Field("body", b.Named("string"))))
	b.Model.Targets = block("acme.billing.v1")
	resp := generate(t, b)
	contains(t, compile(t, resp), "package acme.billing.v1;")
	if path := resp.GetFiles()[0].GetPath(); path != "acme/billing/v1/v1.proto" {
		t.Errorf("path = %q", path)
	}

	b.Model.Targets = block("acme-billing")
	resp = generate(t, b)
	if len(resp.GetFiles()) != 0 || len(uncoded(resp.GetDiagnostics())) != 1 ||
		uncoded(resp.GetDiagnostics())[0].GetSeverity() != plugin.Severity_SEVERITY_ERROR {
		t.Errorf("a package protobuf refuses should be an error and nothing else: %+v", resp)
	}
}

// The file directive names the generated file within the package's
// directory.
func TestFileDirective(t *testing.T) {
	b := irtest.New("acme.finance.account.v1")
	b.Own(value("Account", irtest.Field("id", b.Named("uuid"))))

	resp := generate(t, b)
	compile(t, resp)
	if path := resp.GetFiles()[0].GetPath(); path != "acme/finance/account/v1/v1.proto" {
		t.Errorf("without file, path = %q, want %q", path, "acme/finance/account/v1/v1.proto")
	}

	b.Model.Targets = []*ir.TargetBlock{{
		Meta: &ir.Meta{Name: protobuf.Name},
		Directives: []*ir.Directive{{
			Name: "file", Target: protobuf.Name, Args: []*ir.Literal{irtest.Text("account.proto")},
			Position: &ir.Position{Filename: "account.tdl", Line: 2},
		}},
	}}
	if problems := host.CheckDirectives(protobuf.Name, b.Model, protobuf.Backend{}.Describe()); len(problems) != 0 {
		t.Errorf("file directive problems = %+v", problems)
	}
	resp = generate(t, b)
	if len(uncoded(resp.GetDiagnostics())) != 0 {
		t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
	}
	compile(t, resp)
	if path := resp.GetFiles()[0].GetPath(); path != "acme/finance/account/v1/account.proto" {
		t.Errorf("with file, path = %q, want %q", path, "acme/finance/account/v1/account.proto")
	}
}

// A file directive that is a path, is empty, or is not a .proto file is an
// error at the directive.
func TestFileDirectiveRefusesWhatIsNotAFileName(t *testing.T) {
	for _, name := range []string{"sub/account.proto", "", "account.txt"} {
		t.Run(strconv.Quote(name), func(t *testing.T) {
			b := irtest.New("acme.finance.account.v1")
			b.Own(value("Account", irtest.Field("id", b.Named("uuid"))))
			b.Model.Targets = []*ir.TargetBlock{{
				Meta: &ir.Meta{Name: protobuf.Name},
				Directives: []*ir.Directive{{
					Name: "file", Target: protobuf.Name, Args: []*ir.Literal{irtest.Text(name)},
					Position: &ir.Position{Filename: "account.tdl", Line: 2},
				}},
			}}

			resp := generate(t, b)
			if len(resp.GetFiles()) != 0 {
				t.Errorf("files = %+v, want none", resp.GetFiles())
			}
			if len(uncoded(resp.GetDiagnostics())) != 1 {
				t.Fatalf("diagnostics = %+v, want one error", uncoded(resp.GetDiagnostics()))
			}
			d := uncoded(resp.GetDiagnostics())[0]
			if d.GetSeverity() != plugin.Severity_SEVERITY_ERROR {
				t.Errorf("severity = %v, want %v", d.GetSeverity(), plugin.Severity_SEVERITY_ERROR)
			}
			if pos := d.GetPosition(); pos.GetFilename() != "account.tdl" || pos.GetLine() != 2 {
				t.Errorf("position = %v, want account.tdl:2", pos)
			}
			if !strings.Contains(d.GetMessage(), strconv.Quote(name)) {
				t.Errorf("message = %q, want it to quote %q", d.GetMessage(), name)
			}
		})
	}
}

func TestDocsAndDeprecation(t *testing.T) {
	b := irtest.New("shop")
	old := irtest.Field("fax", b.Named("string"))
	old.Meta.Deprecated = &ir.Deprecation{Reason: "nobody has one"}
	b.Own(&ir.Decl{
		Meta: &ir.Meta{Name: "Contact", Doc: []string{"How to reach someone."}, Deprecated: &ir.Deprecation{}},
		Node: &ir.Decl_Structure{Structure: &ir.Struct{Fields: []*ir.Field{old}}},
	})

	contains(t, compile(t, generate(t, b)),
		"// How to reach someone.",
		"message Contact { option deprecated = true;",
		"// Deprecated: nobody has one",
		"string fax = 1 [deprecated = true];",
	)
}

// Every conformance case generates something protobuf accepts.
func TestConformance(t *testing.T) {
	for _, c := range []string{
		"aliases", "collections", "comments", "constraints", "deprecated", "entity",
		"enum_variants", "mixin_include", "newtype", "targets", "targets_variants", "value",
		"union", "union-alias", "union-list", "union-nullable", "union-optional", "union-shared",
	} {
		t.Run(c, func(t *testing.T) {
			model := irtest.Conformance(t, filepath.Join("..", "..", "testdata", "conformance", c))
			resp, err := protobuf.Backend{}.Generate(context.Background(), &plugin.Request{Target: protobuf.Name, Model: model})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range uncoded(resp.GetDiagnostics()) {
				if d.GetSeverity() == plugin.Severity_SEVERITY_ERROR {
					t.Errorf("error: %s", d.GetMessage())
				}
			}
			if len(resp.GetFiles()) > 0 {
				compile(t, resp)
			}
		})
	}
}

// A `oneof` field inlines its sum type's single-field variants as a oneof
// named for the field.
func TestOneofField(t *testing.T) {
	declared := false
	for _, spec := range (protobuf.Backend{}).Describe().Directives {
		if spec.GetName() == "oneof" {
			declared = true
		}
	}
	if !declared {
		t.Errorf("directive %q is not declared", "oneof")
	}

	b := irtest.New("shop")
	contact := variant("Contact", irtest.Field("contact", b.Named("string")))
	contact.Directives = []*ir.Directive{number("4")}
	system := variant("SystemActor", irtest.Field("system_actor", b.Named("string")))
	system.Directives = []*ir.Directive{number("5")}
	b.Own(enum("TriggerActor", contact, system))

	kind := irtest.Field("kind", b.Named("string"))
	kind.Directives = []*ir.Directive{number("1")}
	actor := irtest.Field("actor", b.Named("TriggerActor"))
	actor.Directives = []*ir.Directive{{Name: "oneof", Target: protobuf.Name}}
	b.Own(value("Trigger", kind, actor))

	src := compile(t, generate(t, b))
	contains(t, src,
		"message Trigger { string kind = 1; oneof actor { string contact = 4; string system_actor = 5; } }",
	)
	absent(t, src, "TriggerActor actor")
}

// An inlined oneof's members share the message's number space, and the
// oneof takes no number.
func TestOneofSharesNumbers(t *testing.T) {
	b := irtest.New("shop")
	b.Own(enum("TriggerActor",
		variant("Contact", irtest.Field("contact", b.Named("string"))),
		variant("SystemActor", irtest.Field("system_actor", b.Named("string"))),
	))
	actor := irtest.Field("actor", b.Named("TriggerActor"))
	actor.Directives = []*ir.Directive{{Name: "oneof", Target: protobuf.Name}}
	b.Own(value("Trigger",
		irtest.Field("kind", b.Named("string")),
		actor,
		irtest.Field("note", b.Named("string")),
	))

	resp := generate(t, b)
	if len(uncoded(resp.GetDiagnostics())) != 0 {
		t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
	}
	contains(t, compile(t, resp),
		"message Trigger { string kind = 1; oneof actor { string contact = 2; string system_actor = 3; } string note = 4; }",
	)
}

// An inlined oneof keeps its field's doc comment, written above the oneof
// the same way a regular field's doc is written above the field.
func TestOneofKeepsFieldDoc(t *testing.T) {
	b := irtest.New("shop")
	b.Own(enum("TriggerActor",
		variant("Contact", irtest.Field("contact", b.Named("string"))),
		variant("SystemActor", irtest.Field("system_actor", b.Named("string"))),
	))
	kind := irtest.Field("kind", b.Named("string"))
	kind.Meta.Doc = []string{"What fired it."}
	actor := irtest.Field("actor", b.Named("TriggerActor"))
	actor.Meta.Doc = []string{"Who started it."}
	actor.Directives = []*ir.Directive{{Name: "oneof", Target: protobuf.Name}}
	b.Own(value("Trigger", kind, actor))

	contains(t, compile(t, generate(t, b)),
		"// What fired it. string kind = 1;",
		"// Who started it. oneof actor { string contact = 2; string system_actor = 3; }",
	)
}

// An inlined oneof member carries its variant's doc, and then its field's doc
// when the variant's field has one of its own.
func TestOneofMemberKeepsVariantDoc(t *testing.T) {
	b := irtest.New("shop")
	contact := variant("Contact", irtest.Field("contact", b.Named("string")))
	contact.Meta.Doc = []string{"A person."}
	systemField := irtest.Field("system_actor", b.Named("string"))
	systemField.Meta.Doc = []string{"Which system."}
	system := variant("System", systemField)
	system.Meta.Doc = []string{"An automated system."}
	b.Own(enum("TriggerActor", contact, system))
	actor := irtest.Field("actor", b.Named("TriggerActor"))
	actor.Directives = []*ir.Directive{{Name: "oneof", Target: protobuf.Name}}
	b.Own(value("Trigger", irtest.Field("kind", b.Named("string")), actor))

	contains(t, compile(t, generate(t, b)),
		"oneof actor { // A person. string contact = 2; // An automated system. // Which system. string system_actor = 3; }",
	)
}

// A oneof member pinned to the number a field of the containing message pins is
// the same error as two colliding fields, and the message is skipped.
func TestOneofMemberCollides(t *testing.T) {
	b := irtest.New("shop")
	contact := variant("Contact", irtest.Field("contact", b.Named("string")))
	contact.Directives = []*ir.Directive{number("1")}
	b.Own(enum("TriggerActor",
		contact,
		variant("SystemActor", irtest.Field("system_actor", b.Named("string"))),
	))
	actor := irtest.Field("actor", b.Named("TriggerActor"))
	actor.Directives = []*ir.Directive{{Name: "oneof", Target: protobuf.Name}}
	kind := irtest.Field("kind", b.Named("string"))
	kind.Directives = []*ir.Directive{number("1")}
	b.Own(value("Trigger", kind, actor))
	b.Own(value("Fine", irtest.Field("a", b.Named("string"))))

	resp := generate(t, b)
	diags := uncoded(resp.GetDiagnostics())
	if len(diags) != 1 {
		t.Fatalf("want one error, for the collision: %+v", diags)
	}
	if diags[0].GetSeverity() != plugin.Severity_SEVERITY_ERROR {
		t.Errorf("severity = %v", diags[0].GetSeverity())
	}
	if !strings.Contains(diags[0].GetMessage(), "both numbered 1") {
		t.Errorf("message = %q", diags[0].GetMessage())
	}
	src := compile(t, resp)
	absent(t, src, "message Trigger {")
	contains(t, src, "message Fine")
}

// A `oneof` that cannot be inlined warns at the directive and skips the
// message.
func TestOneofUninlinable(t *testing.T) {
	for _, tt := range []struct {
		name string
		// typ declares what the field names and returns its type.
		typ func(b *irtest.Builder) *ir.ID
	}{
		{"a variant carrying no fields", func(b *irtest.Builder) *ir.ID {
			b.Own(enum("TriggerActor",
				variant("Contact", irtest.Field("contact", b.Named("string"))),
				variant("Nobody"),
			))
			return b.Named("TriggerActor")
		}},
		{"a variant carrying two fields", func(b *irtest.Builder) *ir.ID {
			b.Own(enum("TriggerActor",
				variant("Contact", irtest.Field("contact", b.Named("string"))),
				variant("System", irtest.Field("name", b.Named("string")), irtest.Field("id", b.Named("int"))),
			))
			return b.Named("TriggerActor")
		}},
		{"a string", func(b *irtest.Builder) *ir.ID { return b.Named("string") }},
		{"a plain enum", func(b *irtest.Builder) *ir.ID {
			b.Own(enum("Status", variant("Open"), variant("Closed")))
			return b.Named("Status")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := irtest.New("shop")
			actor := irtest.Field("actor", tt.typ(b))
			actor.Meta.Position = &ir.Position{Filename: "shop.tdl", Line: 12}
			actor.Directives = []*ir.Directive{{
				Name: "oneof", Target: protobuf.Name,
				Position: &ir.Position{Filename: "shop.tdl", Line: 12},
			}}
			b.Own(value("Trigger", irtest.Field("kind", b.Named("string")), actor))
			b.Own(value("Fine", irtest.Field("a", b.Named("string"))))

			var resp *plugin.Response
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("generate panicked: %v", r)
					}
				}()
				resp = generate(t, b)
			}()

			diags := uncoded(resp.GetDiagnostics())
			if len(diags) != 1 {
				t.Fatalf("want one warning, for the oneof: %+v", diags)
			}
			if diags[0].GetSeverity() != plugin.Severity_SEVERITY_WARNING {
				t.Errorf("severity = %v", diags[0].GetSeverity())
			}
			if pos := diags[0].GetPosition(); pos.GetFilename() != "shop.tdl" || pos.GetLine() != 12 {
				t.Errorf("want the warning at shop.tdl:12, got %+v", pos)
			}
			src := compile(t, resp)
			absent(t, src, "message Trigger {")
			contains(t, src, "message Fine {")
		})
	}
}

func TestOneofOnlySumTypeIsNotEmitted(t *testing.T) {
	for _, tt := range []struct {
		name string
		// also declares the rest of the model.
		also func(b *irtest.Builder)
		want bool
	}{
		{"every use inlined", func(*irtest.Builder) {}, false},
		{"also an ordinary field", func(b *irtest.Builder) {
			b.Own(value("Audit", irtest.Field("actor", b.Named("TriggerActor"))))
		}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := irtest.New("shop")
			b.Own(enum("TriggerActor",
				variant("Contact", irtest.Field("contact", b.Named("string"))),
				variant("SystemActor", irtest.Field("system_actor", b.Named("string"))),
			))
			actor := irtest.Field("actor", b.Named("TriggerActor"))
			actor.Directives = []*ir.Directive{{Name: "oneof", Target: protobuf.Name}}
			b.Own(value("Trigger", irtest.Field("kind", b.Named("string")), actor))
			tt.also(b)

			resp := generate(t, b)
			if len(uncoded(resp.GetDiagnostics())) != 0 {
				t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
			}
			src := compile(t, resp)
			contains(t, src,
				"message Trigger { string kind = 1; oneof actor { string contact = 2; string system_actor = 3; } }",
			)
			if tt.want {
				contains(t, src, "message TriggerActor {", "TriggerActor actor = 1;")
			} else {
				absent(t, src, "message TriggerActor {")
			}
		})
	}
}

func TestSumTypeNotInlinedIsEmitted(t *testing.T) {
	b := irtest.New("shop")
	b.Own(enum("TriggerActor",
		variant("Contact", irtest.Field("contact", b.Named("string"))),
		variant("SystemActor", irtest.Field("system_actor", b.Named("string"))),
	))
	contains(t, compile(t, generate(t, b)), "message TriggerActor {")
}

// compileAll returns the response's files by path, and asserts protobuf
// accepts them compiled together.
func compileAll(t *testing.T, resp *plugin.Response) map[string]string {
	t.Helper()
	files := map[string]string{}
	var paths []string
	for _, f := range resp.GetFiles() {
		files[f.GetPath()] = string(f.GetContent())
		paths = append(paths, f.GetPath())
	}
	compileSources(t, files, paths...)
	return files
}

// A declaration's file directive places it in that file, and a reference
// from another file imports it.
func TestFileDirectiveOnADeclaration(t *testing.T) {
	b := irtest.New("acme.cli.v1")
	token := value("Token", irtest.Field("text", b.Named("string")))
	token.Directives = []*ir.Directive{{
		Name: "file", Target: protobuf.Name, Args: []*ir.Literal{irtest.Text("cst.proto")},
		Position: &ir.Position{Filename: "cli.tdl", Line: 5},
	}}
	b.Own(token)
	b.Own(value("Command", irtest.Field("tokens", b.Named("List", b.Named("Token")))))

	resp := generate(t, b)
	if len(uncoded(resp.GetDiagnostics())) != 0 {
		t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
	}
	if len(resp.GetFiles()) != 2 {
		t.Fatalf("files = %d, want 2: %+v", len(resp.GetFiles()), resp.GetFiles())
	}
	files := compileAll(t, resp)

	main, ok := files["acme/cli/v1/v1.proto"]
	if !ok {
		t.Fatalf("no acme/cli/v1/v1.proto among %v", files)
	}
	cst, ok := files["acme/cli/v1/cst.proto"]
	if !ok {
		t.Fatalf("no acme/cli/v1/cst.proto among %v", files)
	}

	contains(t, main,
		"package acme.cli.v1;",
		`import "acme/cli/v1/cst.proto";`,
		"message Command { repeated Token tokens = 1; }",
	)
	absent(t, main, "message Token")

	contains(t, cst,
		"package acme.cli.v1;",
		"message Token { string text = 1; }",
	)
	absent(t, cst, "message Command", "import")
}

func TestImportDirectiveReachesEveryFile(t *testing.T) {
	b := irtest.New("acme.cli.v1")
	token := value("Token", irtest.Field("text", b.Named("string")))
	token.Directives = []*ir.Directive{{
		Name: "file", Target: protobuf.Name, Args: []*ir.Literal{irtest.Text("cst.proto")},
	}}
	b.Own(token)
	b.Own(value("Command", irtest.Field("name", b.Named("string"))))
	b.Model.Targets = []*ir.TargetBlock{{
		Meta: &ir.Meta{Name: protobuf.Name},
		Directives: []*ir.Directive{
			{Name: "import", Target: protobuf.Name, Args: []*ir.Literal{irtest.Text("google/protobuf/empty.proto")}},
		},
	}}

	resp := generate(t, b)
	if len(uncoded(resp.GetDiagnostics())) != 0 {
		t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
	}
	files := compileAll(t, resp)
	if len(files) != 2 {
		t.Fatalf("files = %d, want 2: %v", len(files), files)
	}
	for path, src := range files {
		if !strings.Contains(src, `import "google/protobuf/empty.proto";`) {
			t.Errorf("%s does not import the target block's import:\n%s", path, src)
		}
	}
}

// coded keeps the warnings carrying one loss code.
func coded(diags []*plugin.Diagnostic, code string) []*plugin.Diagnostic {
	var out []*plugin.Diagnostic
	for _, d := range diags {
		if d.GetCode() == code {
			out = append(out, d)
		}
	}
	return out
}

// uncoded drops the warnings carrying a loss code, which lossy_test.go
// covers, so a test can assert on the rest.
func uncoded(diags []*plugin.Diagnostic) []*plugin.Diagnostic {
	var out []*plugin.Diagnostic
	for _, d := range diags {
		if d.GetCode() == "" {
			out = append(out, d)
		}
	}
	return out
}
