package typescript_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/backend/internal/irtest"
	"github.com/unstoppablemango/tdl/backend/typescript"
	"github.com/unstoppablemango/tdl/internal/tooltest"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
	"google.golang.org/protobuf/proto"
)

func generate(t *testing.T, b *irtest.Builder) *plugin.Response {
	t.Helper()
	resp, err := typescript.Backend{}.Generate(context.Background(), &plugin.Request{
		Target: typescript.Name,
		Model:  b.Model,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	resp.Diagnostics = slices.DeleteFunc(resp.Diagnostics, readsBackOtherwise)
	return resp
}

// readsBackOtherwise reports whether a warning says only that import would
// read the output back as another model.
func readsBackOtherwise(d *plugin.Diagnostic) bool {
	switch d.GetCode() {
	case emit.LossPrimitive, emit.LossCollection, emit.LossOptional, emit.LossAlias, emit.LossName,
		emit.LossDoc, emit.LossStructKind, emit.LossInclude, emit.LossOwned, emit.LossDefault, emit.LossNewtype:
		return true
	case emit.LossConstraint:
		return strings.Contains(d.GetMessage(), "narrowed to literals")
	}
	return false
}

// check returns the response's one file, type checked by tsc.
func check(t *testing.T, resp *plugin.Response) string {
	t.Helper()
	if len(resp.GetFiles()) != 1 {
		t.Fatalf("files = %d, diagnostics = %+v", len(resp.GetFiles()), resp.GetDiagnostics())
	}
	f := resp.GetFiles()[0]
	typecheck(t, f)
	return string(f.GetContent())
}

// typecheck runs `tsc --noEmit --strict` over a file; checks.gen-typescript
// runs it over the smoke model too.
func typecheck(t *testing.T, f *plugin.File) {
	t.Helper()
	tsc, ok := tooltest.Lookup(t, "tsc")
	if !ok {
		return
	}
	path := filepath.Join(t.TempDir(), filepath.Base(f.GetPath()))
	if err := os.WriteFile(path, f.GetContent(), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(tsc, "--noEmit", "--strict", path).CombinedOutput(); err != nil {
		t.Errorf("tsc rejects %s: %v\n%s\n%s", f.GetPath(), err, out, f.GetContent())
	}
}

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

func value(name string, fields ...*ir.Field) *ir.Decl {
	return &ir.Decl{
		Meta: &ir.Meta{Name: name},
		Node: &ir.Decl_Structure{Structure: &ir.Struct{Kind: ir.StructKind_STRUCT_KIND_VALUE, Fields: fields}},
	}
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

func newtype(name string, base *ir.ID) *ir.Decl {
	return &ir.Decl{Meta: &ir.Meta{Name: name}, Node: &ir.Decl_Newtype{Newtype: &ir.Newtype{Base: base}}}
}

func directive(name, arg string) *ir.Directive {
	return &ir.Directive{Name: name, Target: typescript.Name, Args: []*ir.Literal{irtest.Text(arg)}}
}

func TestDescribe(t *testing.T) {
	d := typescript.Backend{}.Describe()
	if d.Name != "typescript" || !d.Reuse {
		t.Errorf("description = %+v", d)
	}
	declared := map[string]bool{}
	for _, spec := range d.Directives {
		declared[spec.GetName()] = true
	}
	for _, want := range []string{"name", "discriminant"} {
		if !declared[want] {
			t.Errorf("directive %q is acted on but not declared", want)
		}
	}
}

func TestInterfaces(t *testing.T) {
	b := irtest.New("shop.billing")
	b.Own(value("LineItem", irtest.Field("sku", b.Named("string")), irtest.Field("quantity", b.Named("int"))))
	b.Own(value("Order",
		irtest.Field("id", b.Named("uuid")),
		irtest.Field("items", b.Named("List", b.Named("LineItem"))),
		irtest.Field("tags", b.Named("Set", b.Named("string"))),
		irtest.Field("totals", b.Named("Map", b.Named("string"), b.Named("decimal"))),
		irtest.Field("note", b.Named("Option", b.Named("string"))),
		irtest.Field("shipOn", b.Named("Nullable", b.Named("date"))),
		irtest.Field("either", b.Named("Nullable", b.Named("Option", b.Named("string")))),
		irtest.Field("gaps", b.Named("List", b.Named("Option", b.Named("int")))),
		irtest.Field("grid", b.Named("List", b.Named("List", b.Named("int")))),
		irtest.Field("paid", b.Named("bool")),
		irtest.Field("content-type", b.Named("string")),
	))

	resp := generate(t, b)
	if len(resp.GetDiagnostics()) != 0 {
		t.Errorf("diagnostics = %+v", resp.GetDiagnostics())
	}
	src := check(t, resp)
	if path := resp.GetFiles()[0].GetPath(); path != "billing.ts" {
		t.Errorf("path = %q", path)
	}
	contains(t, src,
		"// Code generated by tdl. DO NOT EDIT.",
		"export interface LineItem { sku: string; quantity: number; }",
		"id: string;",
		"items: LineItem[];",
		"tags: string[];",
		"totals: Record<string, string>;",
		"note?: string;",
		"shipOn: string | null;",
		"either?: string | null;",
		"gaps: (number | null)[];",
		"grid: number[][];",
		"paid: boolean;",
		`"content-type": string;`,
	)
}

// Every fixed-width numeric is a number.
func TestFixedWidthNumerics(t *testing.T) {
	b := irtest.New("shop")
	b.Own(value("Sizes",
		irtest.Field("a", b.Named("int32")),
		irtest.Field("b", b.Named("int64")),
		irtest.Field("c", b.Named("uint32")),
		irtest.Field("d", b.Named("uint64")),
		irtest.Field("e", b.Named("float32")),
		irtest.Field("f", b.Named("float64")),
	))

	resp := generate(t, b)
	if len(resp.GetDiagnostics()) != 0 {
		t.Errorf("diagnostics = %+v", resp.GetDiagnostics())
	}
	contains(t, check(t, resp),
		"export interface Sizes { a: number; b: number; c: number; d: number; e: number; f: number; }",
	)
}

func TestEnums(t *testing.T) {
	b := irtest.New("shop")
	b.Own(enum("Status", variant("Active"), variant("InProgress")))
	b.Own(enum("Payment", variant("Card", irtest.Field("last4", b.Named("string"))), variant("Cash")))
	b.Own(value("Ticket", irtest.Field("status", b.Named("Status")), irtest.Field("payment", b.Named("Payment"))))

	contains(t, check(t, generate(t, b)),
		`export type Status = "Active" | "InProgress";`,
		"export type Payment = PaymentCard | PaymentCash;",
		`export interface PaymentCard { kind: "Card"; last4: string; }`,
		`export interface PaymentCash { kind: "Cash"; }`,
		"status: Status;",
		"payment: Payment;",
	)
}

// A name directive on a fieldless variant has nothing to rename, since the
// variant is written only as its wire value, so it warns at the directive
// and changes nothing. On a fielded variant it renames the interface, and
// the discriminant's value stays the variant's name.
func TestNameOnAVariant(t *testing.T) {
	b := irtest.New("shop")
	live := variant("Live")
	at := &ir.Position{Filename: irtest.OwnFile, Line: 9}
	live.Directives = []*ir.Directive{directive("name", "live")}
	live.Directives[0].Position = at
	b.Own(enum("Status", live, variant("Expired")))
	pr := variant("Pr", irtest.Field("n", b.Named("int32")))
	pr.Directives = []*ir.Directive{directive("name", "pr")}
	b.Own(enum("Key", pr, variant("Other")))

	resp := generate(t, b)
	diags := resp.GetDiagnostics()
	if len(diags) != 1 {
		t.Fatalf("diagnostics = %+v", diags)
	}
	d := diags[0]
	if d.GetSeverity() != plugin.Severity_SEVERITY_WARNING || d.GetCode() != "" || !proto.Equal(d.GetPosition(), at) ||
		!strings.Contains(d.GetMessage(), "Status.Live") {
		t.Errorf("diagnostic = %+v", d)
	}
	src := check(t, resp)
	contains(t, src,
		`export type Status = "Live" | "Expired";`,
		"export type Key = pr | KeyOther;",
		`export interface pr { kind: "Pr"; n: number; }`,
	)
	absent(t, src, `"live"`)
}

// Under readback, the directive also warns that import does not recover it.
func TestNameOnAFieldlessVariantUnderReadback(t *testing.T) {
	b := irtest.New("shop")
	live := variant("Live")
	at := &ir.Position{Filename: irtest.OwnFile, Line: 9}
	live.Directives = []*ir.Directive{directive("name", "live")}
	live.Directives[0].Position = at
	b.Own(enum("Status", live, variant("Expired")))
	b.Model.Targets = []*ir.TargetBlock{{
		Meta:       &ir.Meta{Name: typescript.Name},
		Directives: []*ir.Directive{{Name: "readback", Target: typescript.Name}},
	}}

	resp, err := typescript.Backend{}.Generate(context.Background(), &plugin.Request{Target: typescript.Name, Model: b.Model})
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, d := range resp.GetDiagnostics() {
		if !proto.Equal(d.GetPosition(), at) {
			t.Errorf("diagnostic = %+v", d)
		}
		codes = append(codes, d.GetCode())
	}
	slices.Sort(codes)
	if want := []string{"", emit.LossName}; !slices.Equal(codes, want) {
		t.Errorf("codes = %q, want %q", codes, want)
	}
}

// A wire directive renames a variant's wire value: a fieldless variant's
// string literal, a fielded variant's discriminant value, and a oneOf
// narrowing the enum, but not the interface's name.
func TestWire(t *testing.T) {
	b := irtest.New("shop")
	live := variant("Live")
	live.Directives = []*ir.Directive{directive("wire", "live")}
	b.Own(enum("Status", live, variant("Expired"), variant("Draft")))
	card := variant("Card", irtest.Field("last4", b.Named("string")))
	card.Directives = []*ir.Directive{directive("wire", "card")}
	b.Own(enum("Payment", card, variant("Cash")))
	open := irtest.Field("open", b.Named("Status"))
	open.Constraints = []*ir.Constraint{constraint("oneOf", irtest.Name("Live"), irtest.Name("Draft"))}
	b.Own(value("Ticket", open))

	resp := generate(t, b)
	if len(resp.GetDiagnostics()) != 0 {
		t.Fatalf("diagnostics = %+v", resp.GetDiagnostics())
	}
	contains(t, check(t, resp),
		`export type Status = "live" | "Expired" | "Draft";`,
		`export interface PaymentCard { kind: "card"; last4: string; }`,
		`open: "live" | "Draft";`,
	)
}

// A wire value is read-back loss, since import reads a tag as the
// variant's name.
func TestWireUnderReadback(t *testing.T) {
	b := irtest.New("shop")
	live := variant("Live")
	live.Directives = []*ir.Directive{directive("wire", "live")}
	b.Own(enum("Status", live, variant("Expired")))
	b.Model.Targets = []*ir.TargetBlock{{
		Meta:       &ir.Meta{Name: typescript.Name},
		Directives: []*ir.Directive{{Name: "readback", Target: typescript.Name}},
	}}

	resp, err := typescript.Backend{}.Generate(context.Background(), &plugin.Request{Target: typescript.Name, Model: b.Model})
	if err != nil {
		t.Fatal(err)
	}
	if d := resp.GetDiagnostics(); len(d) != 1 || d[0].GetCode() != emit.LossName || !strings.Contains(d[0].GetMessage(), `Status.Live's wire value "live"`) {
		t.Errorf("diagnostics = %+v", d)
	}
}

// A wire directive on a field renames its property, the JSON key; a name
// directive on a field still does, and warns at the directive, and beside
// wire it has no effect.
func TestWireOnAField(t *testing.T) {
	b := irtest.New("shop")
	org, slug, head := irtest.Field("name", b.Named("string")), irtest.Field("slug", b.Named("string")), irtest.Field("head", b.Named("string"))
	org.Directives = []*ir.Directive{directive("wire", "org-name")}
	at := &ir.Position{Filename: irtest.OwnFile, Line: 9}
	slug.Directives = []*ir.Directive{directive("name", "handle"), directive("wire", "orgSlug")}
	slug.Directives[0].Position = at
	head.Directives = []*ir.Directive{directive("name", "lead")}
	head.Directives[0].Position = at
	b.Own(value("Org", org, slug, head))

	resp := generate(t, b)
	diags := resp.GetDiagnostics()
	if len(diags) != 2 {
		t.Fatalf("diagnostics = %+v", diags)
	}
	for _, d := range diags {
		if d.GetCode() != "" || !proto.Equal(d.GetPosition(), at) {
			t.Errorf("diagnostic = %+v", d)
		}
	}
	contains(t, diags[0].GetMessage(), "Org.slug", `"handle"`, `"orgSlug"`, "name has no effect")
	contains(t, diags[1].GetMessage(), "Org.head", `wire("lead")`)
	contains(t, check(t, resp), `"org-name": string;`, `orgSlug: string;`, `lead: string;`)
}

func TestWireCollisionIsAnError(t *testing.T) {
	b := irtest.New("shop")
	a, c := variant("A"), variant("C")
	a.Directives = []*ir.Directive{directive("wire", "b")}
	c.Directives = []*ir.Directive{directive("wire", "b")}
	b.Own(enum("Status", a, c))

	resp := generate(t, b)
	if d := resp.GetDiagnostics(); len(d) != 1 || d[0].GetSeverity() != plugin.Severity_SEVERITY_ERROR || !strings.Contains(d[0].GetMessage(), `Status.C's wire value "b" is also Status.A's`) {
		t.Errorf("diagnostics = %+v", d)
	}
}

// The discriminant defaults to `kind`, the target block overrides it, and
// an enum's directive overrides the block's.
func TestDiscriminant(t *testing.T) {
	b := irtest.New("shop")
	b.Own(enum("Payment", variant("Card", irtest.Field("last4", b.Named("string"))), variant("Cash")))
	shape := enum("Shape", variant("Circle", irtest.Field("radius", b.Named("int"))), variant("Point"))
	shape.Directives = []*ir.Directive{directive("discriminant", "$type")}
	b.Own(shape)
	b.Model.Targets = []*ir.TargetBlock{{
		Meta:       &ir.Meta{Name: typescript.Name},
		Directives: []*ir.Directive{directive("discriminant", "type")},
	}}

	contains(t, check(t, generate(t, b)),
		`export interface PaymentCard { type: "Card"; last4: string; }`,
		`export interface ShapeCircle { $type: "Circle"; radius: number; }`,
	)
}

func TestAFieldTakingTheDiscriminantIsSkipped(t *testing.T) {
	b := irtest.New("shop")
	b.Own(enum("Broken", variant("A", irtest.Field("kind", b.Named("string"))), variant("B")))
	b.Own(value("Fine", irtest.Field("a", b.Named("string"))))

	resp := generate(t, b)
	if len(resp.GetDiagnostics()) != 1 {
		t.Errorf("diagnostics = %+v", resp.GetDiagnostics())
	}
	src := check(t, resp)
	absent(t, src, "Broken")
	contains(t, src, "export interface Fine")
}

func TestUnions(t *testing.T) {
	b := irtest.New("shop")
	b.Own(value("Card", irtest.Field("last4", b.Named("string"))))
	b.Own(value("Bank", irtest.Field("iban", b.Named("string"))))
	b.Own(enum("Payment", variant("Wire", irtest.Field("ref", b.Named("string"))), variant("Cash")))
	b.Own(value("Order",
		irtest.Field("funds", b.Union(b.Named("Card"), b.Named("Bank"), b.Named("string"))),
		irtest.Field("from", b.Named("Option", b.Union(b.Named("Payment"), b.Named("int")))),
		irtest.Field("refs", b.Named("List", b.Union(b.Named("bool"), b.Named("uuid")))),
	))
	b.Model.Targets = []*ir.TargetBlock{{
		Meta:       &ir.Meta{Name: typescript.Name},
		Directives: []*ir.Directive{directive("discriminant", "type")},
	}}

	src := check(t, generate(t, b))
	contains(t, src,
		`funds: (Bank & { type: "Bank" }) | (Card & { type: "Card" }) | string;`,
		`from?: number | { type: "Payment"; value: Payment };`,
		`refs: (boolean | string)[];`,
	)
	absent(t, src, "BankOrCardOrString")
}

func TestAnAlternativeTakingTheDiscriminantIsSkipped(t *testing.T) {
	b := irtest.New("shop")
	b.Own(value("Card", irtest.Field("kind", b.Named("string"))))
	b.Own(value("Order", irtest.Field("funds", b.Union(b.Named("Card"), b.Named("string")))))

	resp := generate(t, b)
	if got := resp.GetDiagnostics(); len(got) != 2 || !strings.Contains(got[0].GetMessage(), "Card.kind takes the name of the discriminant") {
		t.Errorf("diagnostics = %+v", got)
	}
	src := check(t, resp)
	absent(t, src, "Order")
	contains(t, src, "export interface Card")
}

func TestNewtypes(t *testing.T) {
	b := irtest.New("shop")
	b.Own(newtype("Email", b.Named("string")))
	b.Own(newtype("WorkEmail", b.Named("Email")))
	b.Own(newtype("Skus", b.Named("List", b.Named("WorkEmail"))))
	b.Own(value("Contact", irtest.Field("email", b.Named("WorkEmail")), irtest.Field("all", b.Named("Skus"))))

	contains(t, check(t, generate(t, b)),
		"export type Email = string;",
		"export type WorkEmail = Email;",
		"export type Skus = WorkEmail[];",
		"email: WorkEmail;",
		"all: Skus;",
	)
}

func TestRecordKeys(t *testing.T) {
	b := irtest.New("shop")
	b.Own(enum("Status", variant("Open"), variant("Closed")))
	b.Own(newtype("Sku", b.Named("string")))
	b.Own(value("Counts",
		irtest.Field("byStatus", b.Named("Map", b.Named("Status"), b.Named("int"))),
		irtest.Field("bySku", b.Named("Map", b.Named("Sku"), b.Named("int"))),
		irtest.Field("byNumber", b.Named("Map", b.Named("int"), b.Named("string"))),
	))
	b.Own(value("Broken", irtest.Field("byFlag", b.Named("Map", b.Named("bool"), b.Named("string")))))

	resp := generate(t, b)
	if len(resp.GetDiagnostics()) != 1 {
		t.Errorf("diagnostics = %+v", resp.GetDiagnostics())
	}
	src := check(t, resp)
	contains(t, src,
		"byStatus: Partial<Record<Status, number>>;",
		"bySku: Record<Sku, number>;",
		"byNumber: Record<number, string>;",
	)
	absent(t, src, "Broken")
}

func TestAReservedNameIsSkipped(t *testing.T) {
	b := irtest.New("shop")
	broken := value("Broken", irtest.Field("a", b.Named("string")))
	broken.Directives = []*ir.Directive{directive("name", "interface")}
	b.Own(broken)
	b.Own(value("Fine", irtest.Field("a", b.Named("string"))))

	resp := generate(t, b)
	if len(resp.GetDiagnostics()) != 1 {
		t.Errorf("diagnostics = %+v", resp.GetDiagnostics())
	}
	absent(t, check(t, resp), "interface interface")
}

func TestAwaitIsSkipped(t *testing.T) {
	b := irtest.New("shop")
	broken := value("Broken", irtest.Field("a", b.Named("string")))
	broken.Directives = []*ir.Directive{directive("name", "await")}
	b.Own(broken)
	b.Own(value("Fine", irtest.Field("a", b.Named("string"))))

	resp := generate(t, b)
	if len(resp.GetDiagnostics()) != 1 {
		t.Errorf("diagnostics = %+v", resp.GetDiagnostics())
	}
	absent(t, check(t, resp), "await")
}

func TestTwoVariantsUnderOneNameAreSkipped(t *testing.T) {
	b := irtest.New("shop")
	card := variant("Card", irtest.Field("last4", b.Named("string")))
	card.Directives = []*ir.Directive{directive("name", "Offline")}
	cash := variant("Cash", irtest.Field("note", b.Named("string")))
	cash.Directives = []*ir.Directive{directive("name", "Offline")}
	b.Own(enum("Broken", card, cash))
	b.Own(value("Fine", irtest.Field("a", b.Named("string"))))

	resp := generate(t, b)
	if len(resp.GetDiagnostics()) != 1 {
		t.Errorf("diagnostics = %+v", resp.GetDiagnostics())
	}
	src := check(t, resp)
	absent(t, src, "Offline")
	contains(t, src, "export interface Fine")
}

func TestConstraintsWarn(t *testing.T) {
	b := irtest.New("shop")
	qty := irtest.Field("quantity", b.Named("int"))
	qty.Constraints = []*ir.Constraint{{Name: "min"}}
	b.Own(value("Line", qty))

	resp := generate(t, b)
	if len(resp.GetDiagnostics()) != 1 {
		t.Errorf("diagnostics = %+v", resp.GetDiagnostics())
	}
	contains(t, check(t, resp), "quantity: number;")
}

func TestDocsAndDeprecation(t *testing.T) {
	b := irtest.New("shop")
	old := irtest.Field("fax", b.Named("string"))
	old.Meta.Deprecated = &ir.Deprecation{Reason: "nobody has one"}
	b.Own(&ir.Decl{
		Meta: &ir.Meta{Name: "Contact", Doc: []string{"How to reach someone."}, Deprecated: &ir.Deprecation{}},
		Node: &ir.Decl_Structure{Structure: &ir.Struct{Fields: []*ir.Field{old}}},
	})

	contains(t, check(t, generate(t, b)),
		"/** * How to reach someone. * * @deprecated */ export interface Contact {",
		"/** * @deprecated nobody has one */ fax: string;",
	)
}

// Every conformance case and the smoke fixture generate declarations tsc
// accepts.
func TestConformance(t *testing.T) {
	corpus := filepath.Join("..", "..", "testdata", "conformance")
	dirs := []string{filepath.Join("..", "..", "testdata", "gen", "smoke")}
	for _, c := range []string{
		"aliases", "collections", "comments", "constraints", "deprecated", "entity",
		"enum_variants", "mixin_include", "newtype", "targets", "targets_variants", "value",
		"union", "union-alias", "union-list", "union-nullable", "union-optional", "union-shared", "functions",
	} {
		dirs = append(dirs, filepath.Join(corpus, c))
	}

	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			model := irtest.Conformance(t, dir)
			resp, err := typescript.Backend{}.Generate(context.Background(), &plugin.Request{Target: typescript.Name, Model: model})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range resp.GetDiagnostics() {
				if d.GetSeverity() == plugin.Severity_SEVERITY_ERROR {
					t.Errorf("error: %s", d.GetMessage())
				}
			}
			if len(resp.GetFiles()) > 0 {
				check(t, resp)
			}
		})
	}
}

func constraint(name string, args ...*ir.Literal) *ir.Constraint {
	return &ir.Constraint{Name: name, Args: args}
}

func integer(n string) *ir.Literal {
	return &ir.Literal{Kind: ir.LiteralKind_LITERAL_KIND_INT, Text: n}
}

func lengthRange(lo, hi int64) *ir.Literal {
	return &ir.Literal{Kind: ir.LiteralKind_LITERAL_KIND_RANGE, Range: &ir.Range{Low: &lo, High: &hi}}
}

func float(n string) *ir.Literal {
	return &ir.Literal{Kind: ir.LiteralKind_LITERAL_KIND_FLOAT, Text: n}
}

// A constraint with an exact TypeScript type narrows to a literal union
// and does not warn. Any other still warns.
func TestConstraintsNarrowToLiterals(t *testing.T) {
	b := irtest.New("shop")
	field := func(name string, typ *ir.ID, cs ...*ir.Constraint) *ir.Field {
		f := irtest.Field(name, typ)
		f.Constraints = cs
		return f
	}

	small := newtype("Small", b.Named("int"))
	small.GetNewtype().ValueConstraints = []*ir.Constraint{constraint("min", integer("1")), constraint("max", integer("3"))}
	b.Own(small)
	b.Own(newtype("Grade", b.Named("string")))
	b.Model.Decls[len(b.Model.Decls)-1].GetNewtype().ValueConstraints = []*ir.Constraint{constraint("oneOf", irtest.Text("A"), irtest.Text("B"))}
	b.Own(enum("Size", variant("S"), variant("M"), variant("L")))

	b.Own(value("Heading",
		field("depth", b.Named("int"), constraint("min", integer("1")), constraint("max", integer("6"))),
		field("level", b.Named("Option", b.Named("int")), constraint("min", integer("-1")), constraint("max", integer("1"))),
		field("mode", b.Named("string"), constraint("oneOf", irtest.Text("open"), irtest.Text("closed"))),
		field("ratio", b.Named("float64"), constraint("oneOf", float("0.5"), integer("2"))),
		field("size", b.Named("Size"), constraint("oneOf", irtest.Variant("S", 0), irtest.Variant("M", 1))),
		field("tiny", b.Named("Small")),
		field("tinier", b.Named("Small"), constraint("max", integer("2"))),
		field("grade", b.Named("Grade")),
		field("wide", b.Named("int"), constraint("min", integer("0")), constraint("max", integer("16"))),
		field("floor", b.Named("int"), constraint("min", integer("0"))),
		field("off", b.Named("int"), constraint("oneOf", integer("1"), integer("9")), constraint("max", integer("5"))),
		field("dims", b.Named("List", b.Named("float64")), constraint("length", integer("3"))),
		field("pair", b.Named("Option", b.Named("List", b.Named("Size"))), constraint("length", integer("2"))),
		field("long", b.Named("List", b.Named("int")), constraint("length", integer("17"))),
		field("some", b.Named("List", b.Named("int")), constraint("length", lengthRange(1, 3))),
		field("bounded", b.Named("float64"), constraint("oneOf", float("0.25"), integer("2")), constraint("min", float("0.5"))),
		field("matched", b.Named("Grade"), constraint("matches", &ir.Literal{Kind: ir.LiteralKind_LITERAL_KIND_REGEX, Text: "A"})),
	))

	resp := generate(t, b)
	src := check(t, resp)
	contains(t, src,
		"export type Small = 1 | 2 | 3;",
		`export type Grade = "A" | "B";`,
		"depth: 1 | 2 | 3 | 4 | 5 | 6;",
		"level?: -1 | 0 | 1;",
		`mode: "open" | "closed";`,
		"ratio: 0.5 | 2;",
		`size: "S" | "M";`,
		"tiny: Small;",
		"tinier: 1 | 2;",
		"grade: Grade;",
		"wide: number;",
		"floor: number;",
		"off: 1 | 9;",
		"dims: [number, number, number];",
		"pair?: [Size, Size];",
		"long: number[];",
		"some: number[];",
		"bounded: 0.25 | 2;",
		"matched: Grade;",
	)

	// wide's range has 17 values, floor has no upper bound, and off's max
	// excludes a value of its oneOf.
	var warned []string
	for _, d := range resp.GetDiagnostics() {
		warned = append(warned, d.GetMessage())
	}
	want := []string{
		"Heading.wide carries 2 constraint(s)",
		"Heading.floor carries 1 constraint(s)",
		"Heading.off carries 1 constraint(s)",
		"Heading.long carries 1 constraint(s)",
		"Heading.some carries 1 constraint(s)",
		"Heading.bounded carries 1 constraint(s)",
		"Heading.matched carries 1 constraint(s)",
	}
	if len(warned) != len(want) {
		t.Fatalf("diagnostics = %q, want %q", warned, want)
	}
	for i := range want {
		if !strings.Contains(warned[i], want[i]) {
			t.Errorf("diagnostic %d = %q, want %q", i, warned[i], want[i])
		}
	}
}
