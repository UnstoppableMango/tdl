package salesforce_test

import (
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/plugin"
)

// Values and both kinds of enum read back as the source.
func TestClassesReadBack(t *testing.T) {
	comesBack(t, `package salesforce

type Order: Entity { }

/// A line of an order.
///
/// Spans lines.
type Line {
  text: string
  count: int32
  total: int64
  ratio: float64
  price: decimal
  done: bool
  data: bytes
  at: instant
  day: date
  tags: [string]
  ids: {int64}
  extra: {string -> Line}
  order: Order
  /// Old.
  deprecated("use status") state: Status
  status: Status
  payment: Payment
}

enum Status {
  /// Not yet shipped.
  Open
  Closed
}

/// How a line is paid.
deprecated
enum Payment {
  Cash
  Card { digits: string last4: string }
  Wire { iban: string }
}
`)
}

// A member's T? reads back as T, without a warning.
func TestOptionalMemberReadsAsT(t *testing.T) {
	got, diags := readBack(t, generateTDL(t, "package salesforce\n\ntype Line { note: string? }\n"))
	if len(diags) > 0 {
		t.Errorf("import warns: %v", diags)
	}
	if want := "package salesforce\n\ntype Line {\n  note: string\n}\n"; got != want {
		t.Errorf("reads as\n%s\nwant\n%s", got, want)
	}
}

// A class an object's entity has the name of reads as <Name>Class.
func TestClassNamedLikeAnObject(t *testing.T) {
	files := []*plugin.File{object("Thing__c", ""), class("Thing", "public class Thing { public Thing__c thing; }")}
	got, diags := readBack(t, files)
	if len(diags) > 0 {
		t.Errorf("import warns: %v", diags)
	}
	want := "package salesforce\n\ntype Thing: Entity { }\n\ntype ThingClass {\n  thing: Thing\n}\n\ntarget salesforce for salesforce {\n  ThingClass => name(\"Thing\")\n}\n"
	if got != want {
		t.Errorf("reads as\n%s\nwant\n%s", got, want)
	}
}

// The classes' apiVersion is the target block's, and the highest when they
// disagree.
func TestAPIVersion(t *testing.T) {
	for _, c := range []struct {
		versions []string
		want     string
		warns    bool
	}{
		{[]string{"66.0", "66.0"}, "", false},
		{[]string{"62.0", "62.0"}, `apiVersion("62.0")`, false},
		{[]string{"9.0", "62.0"}, `apiVersion("62.0")`, true},
		{[]string{"62.0", "x"}, `apiVersion("62.0")`, false},
	} {
		var files []*plugin.File
		for i, v := range c.versions {
			n := string(rune('A' + i))
			files = append(files, class(n, "public class "+n+" { }"), &plugin.File{
				Path:    "classes/" + n + ".cls-meta.xml",
				Content: []byte("<ApexClass><apiVersion>" + v + "</apiVersion><status>Active</status></ApexClass>"),
			})
		}
		got, diags := readBack(t, files)
		if c.want != "" && !strings.Contains(got, c.want) || c.want == "" && strings.Contains(got, "apiVersion") {
			t.Errorf("%v reads as\n%s\nwant %q", c.versions, got, c.want)
		}
		if warned := hasDiag(diags, "lossy.unsupported", "read as the highest, 62.0"); warned != c.warns || len(diags) > 1 ||
			c.versions[1] == "x" && !hasDiag(diags, "lossy.unsupported", "names no API version") {
			t.Errorf("%v warns %v", c.versions, diags)
		}
	}
}

// A class or member in a shape generating never writes warns and is
// skipped, and the rest reads.
func TestClassesWarn(t *testing.T) {
	files := []*plugin.File{
		class("Dto", `public class Dto {
    public Id id;
    public Time at;
    public String[] names;
    public Other other;
    public static String shared;
    public String name = 'x';
    public String label;
    public Dto() {}
}`),
		class("Shape", "public interface Shape { }"),
		class("Child", "public class Child extends Dto { }"),
	}
	got, diags := readBack(t, files)
	for _, want := range []struct{ code, text string }{
		{"lossy.unsupported", "type Id is a standard type"},
		{"lossy.unsupported", "type Time is a standard type"},
		{"lossy.unsupported", "type Other is a standard type or one not imported"},
		{"lossy.unsupported", "type String[] is not one generating writes"},
		{"lossy.unsupported", "Dto has a static field shared"},
		{"lossy.unsupported", "Dto has a constructor"},
		{"lossy.default", "Dto.name has an initializer"},
		{"lossy.unsupported", "Shape.cls is an interface"},
		{"lossy.unsupported", "Child.cls extends or implements"},
	} {
		if !hasDiag(diags, want.code, want.text) {
			t.Errorf("no %q warning containing %q in %v", want.code, want.text, diags)
		}
	}
	if len(diags) != 9 {
		t.Errorf("%d warnings, want 9: %v", len(diags), diags)
	}
	if want := "package salesforce\n\ntype Dto {\n  name: string\n  label: string\n}\n"; got != want {
		t.Errorf("reads as\n%s\nwant\n%s", got, want)
	}
}

// A class or Apex enum named like a picklist's enum, with other values,
// warns and is skipped, and a member naming it is skipped too.
func TestClassesNamedLikeAPicklist(t *testing.T) {
	files := []*plugin.File{
		object("Thing__c", ""),
		field("Thing__c", "Status__c", `<label>Status</label><type>Picklist</type><valueSet><restricted>true</restricted><valueSetDefinition><sorted>false</sorted>
<value><fullName>Open</fullName><default>false</default><label>Open</label></value></valueSetDefinition></valueSet>`),
		class("Status", "public enum Status { Open, Closed }"),
		class("Line", "public class Line { public Status status; public String sku; }"),
	}
	got, diags := readBack(t, files)
	if !hasDiag(diags, "lossy.unsupported", "Status.cls reads as Status, which a picklist declares") ||
		!hasDiag(diags, "lossy.unsupported", "type Status is a standard type or one not imported") || len(diags) != 2 {
		t.Errorf("warns %v", diags)
	}
	if !strings.Contains(got, "type Line {\n  sku: string\n}") {
		t.Errorf("reads as\n%s", got)
	}
}

// A class that does not parse fails the import where it fails.
func TestClassesRefuseSyntaxErrors(t *testing.T) {
	_, diags := readBack(t, []*plugin.File{class("A", "public class A {\n    public String;\n}")})
	if len(diags) != 1 || diags[0].GetSeverity() != plugin.Severity_SEVERITY_ERROR || diags[0].GetPosition().GetLine() != 2 {
		t.Errorf("got %v, want one error on line 2", diags)
	}
}

func class(name, src string) *plugin.File {
	return &plugin.File{Path: "classes/" + name + ".cls", Content: []byte(src)}
}

// A member closing a cycle of classes reads as T?, since a value holding
// itself has no finite value, and a multi-line deprecation reads whole.
func TestClassesCycleAndDeprecation(t *testing.T) {
	comesBack(t, `package salesforce

type Node {
  next: Node?
  /// Old.
  deprecated("use next\nor nothing") prev: string
}
`)
}

// A member skipped as a keyword closes no cycle, so the member it would
// close one with stays T.
func TestClassesSkippedMemberClosesNoCycle(t *testing.T) {
	got, _ := readBack(t, []*plugin.File{
		class("A", "public class A { public B b; }"),
		class("B", "public class B { public A alias; }"),
	})
	if !strings.Contains(got, "  b: B\n") {
		t.Errorf("reads as\n%s", got)
	}
}

// Two classes reading as one name or sharing one Apex name, and an enum holding a keyword, warn
// and are skipped.
func TestClassesClashAndKeywords(t *testing.T) {
	got, diags := readBack(t, []*plugin.File{
		class("Foo_Bar", "public class Foo_Bar { public String a; }"),
		class("FooBar", "public class FooBar { public String b; }"),
		class("Status", "public enum Status { alias, Open }"),
		class("userID", "public class userID { public String c; }"),
		class("userid", "public class userid { public String d; }"),
	})
	if !hasDiag(diags, "lossy.unsupported", "reads as FooBar") ||
		!hasDiag(diags, "lossy.unsupported", "alias, that is a TDL keyword") ||
		!hasDiag(diags, "lossy.unsupported", "userid.cls reads as") || len(diags) != 3 {
		t.Errorf("warns %v", diags)
	}
	if strings.Count(got, "type FooBar") != 1 || strings.Contains(got, "Status") {
		t.Errorf("reads as\n%s", got)
	}
}

// An @InvocableVariable is T only with required=true, whatever the case
// of its names, and its description is the doc comment when ApexDoc is
// missing.
func TestInvocableClassReadBack(t *testing.T) {
	src := `public class Ask {
    @invocablevariable(Label='Total' Description='What it\'s owed.\nIn full.' Required=TRUE) public Decimal total;
    @InvocableVariable(label='Memo' required=false) public String note;
    @InvocableVariable public String sku;
    @InvocableVariable(label='\u0041\\u0041') public String code;
}`
	got, diags := readBack(t, []*plugin.File{class("Ask", src)})
	if len(diags) > 0 {
		t.Errorf("import warns: %v", diags)
	}
	want := `package salesforce

type Ask {
  /// What it's owed.
  /// In full.
  total: decimal
  note: string?
  sku: string?
  code: string?
}

target salesforce for salesforce {
  Ask => invocable
  Ask.note => label("Memo")
  Ask.code => label("A\\u0041")
}
`
	if got != want {
		t.Errorf("reads as\n%s\nwant\n%s", got, want)
	}
}

// A deprecated invocable member comes back without its description as a
// doc comment.
func TestInvocableDeprecatedComesBack(t *testing.T) {
	comesBack(t, `package salesforce

type Ask {
  deprecated("use next") note: string
}

target salesforce for salesforce {
  Ask => invocable
}
`)
}

// A variant's label directive names the variant, and a member of an
// invocable class without @InvocableVariable is read-back loss.
func TestInvocableVariantAndUnannotated(t *testing.T) {
	src := `public class Pay {
    public enum Kind { CARD }
    public Kind kind;
    public Card card;
    public class Card { @InvocableVariable(label='Number') public String digits; }
}`
	got, diags := readBack(t, []*plugin.File{class("Pay", src), class("Ask", "public class Ask { @InvocableVariable public String a; public String b; }")})
	if !strings.Contains(got, `Pay.CARD.digits => label("Number")`) {
		t.Errorf("reads as\n%s\nwant a label on Pay.CARD.digits", got)
	}
	if len(diags) != 1 || !strings.Contains(diags[0].GetMessage(), "Ask.b has no @InvocableVariable") {
		t.Errorf("import warns %v, want Ask.b's missing annotation", diags)
	}
}

// Under readback, generating warns about each fact import would not read
// back, and without it only about the newtype, which the output itself loses.
func TestReadBackLoss(t *testing.T) {
	const src = `package shop

type Cents: int64

alias Note = string

mixin Stamped {
  at: instant
}

type Node {
  label: Note?
  count: int
  next: Node?
}

type Item: Entity {
  missing: date | null
  price: decimal
}
`
	if diags := generateSource(t, src).GetDiagnostics(); len(diags) != 1 || !hasDiag(diags, "lossy.newtype", "newtype Cents") {
		t.Errorf("without readback: %v", diags)
	}
	// A Currency field holds a decimal, and reads back as one.
	diags := generateSource(t, src+"\ntarget salesforce for shop {\n  readback\n  Item.price => fieldType(\"Currency\")\n}\n").GetDiagnostics()
	for _, want := range []struct{ code, text string }{
		{"lossy.newtype", "newtype Cents"},
		{"lossy.alias", "alias Note"},
		{"lossy.struct-kind", "Stamped is a mixin"},
		{"lossy.optional", "Option<Note> reads back as T"},
		{"lossy.primitive", "int is an Apex Long"},
		{"lossy.optional", "Item.missing is null or absent"},
	} {
		if !hasDiag(diags, want.code, want.text) {
			t.Errorf("no %s warning mentioning %q: %v", want.code, want.text, diags)
		}
	}
	// next closes a cycle, which import reads as T?, so it adds no warning.
	if len(diags) != 6 {
		t.Errorf("%d diagnostics, want 6: %v", len(diags), diags)
	}
}

// A hand-written DTO imports its fields and auto properties, and warns once
// for each member it skips; a class generating never writes is skipped,
// with every member naming it.
func TestHandWrittenClass(t *testing.T) {
	files := []*plugin.File{
		class("Dto", `public with sharing class Dto {
    public String name { get; set; }
    public Integer count { get; private set; }
    public Decimal total;
    public Base base;
    public Shape shape;
    {
        total = 0;
    }
    static {
        System.debug('loaded');
    }
    public Dto(String name) { this.name = name; }
    public String label() { return name; }
    public static Dto make() { return new Dto('x'); }
    public String upper { get { return name.toUpperCase(); } }
    ;
}`),
		class("Base", "public abstract class Base { public String id; }"),
		class("Shape", "public virtual class Shape { public String id; }"),
		{Path: "triggers/OnOrder.trigger", Content: []byte("trigger OnOrder on Order (before insert) { }")},
		{Path: "triggers/OnOrder.trigger-meta.xml", Content: []byte("<ApexTrigger/>")},
	}
	got, diags := readBack(t, files)
	for _, want := range []string{
		"Dto.count's accessors are not read",
		"Dto has an initializer",
		"Dto has a static initializer",
		"Dto has a constructor",
		"Dto has a method label",
		"Dto has a static method make",
		"Dto has a property upper",
		"classes/Base.cls is abstract or virtual",
		"classes/Shape.cls is abstract or virtual",
		"type Base is a standard type or one not imported",
		"type Shape is a standard type or one not imported",
		"triggers/OnOrder.trigger is a trigger",
	} {
		if !hasDiag(diags, "lossy.unsupported", want) {
			t.Errorf("no warning containing %q in %v", want, diags)
		}
	}
	if len(diags) != 12 {
		t.Errorf("%d warnings, want 12: %v", len(diags), diags)
	}
	if want := "package salesforce\n\ntype Dto {\n  name: string\n  count: int32\n  total: decimal\n}\n"; got != want {
		t.Errorf("reads as\n%s\nwant\n%s", got, want)
	}
}

// An inner class or enum reads as a declaration of its own, named by its
// outer class's members first, and elsewhere as Outer.Inner.
func TestInnerTypes(t *testing.T) {
	got, diags := readBack(t, []*plugin.File{
		class("Order", `public class Order {
    public Line line;
    public class Line { public Status status; public Order.Line next; }
    public enum Status { Open, Closed }
    public interface Shape { }
}`),
		class("Cart", "public class Cart { public Order.Line line; }"),
	})
	if !hasDiag(diags, "lossy.unsupported", "Order has an interface, Shape") ||
		!hasDiag(diags, "lossy.name", "Order.Status regenerates as a class of its own, Status") ||
		!hasDiag(diags, "lossy.name", "Order.Line regenerates") || len(diags) != 3 {
		t.Errorf("warns %v", diags)
	}
	want := "package salesforce\n\ntype Order {\n  line: Line\n}\n\ntype Line {\n  status: Status\n  next: Line?\n}\n\nenum Status { Open Closed }\n\ntype Cart {\n  line: Line\n}\n"
	if got != want {
		t.Errorf("reads as\n%s\nwant\n%s", got, want)
	}
}

// An inner type named like another declaration is skipped, and a bare name
// in its outer class still names it, so the member is skipped too.
func TestInnerTypeClash(t *testing.T) {
	got, diags := readBack(t, []*plugin.File{
		class("Line", "public class Line { public String sku; }"),
		class("Order", "public class Order { public Line line; public Integer count; public class Line { } }"),
	})
	if !hasDiag(diags, "lossy.unsupported", "Order.Line reads as Line, which another declaration has") ||
		!hasDiag(diags, "lossy.unsupported", "type Line is a standard type or one not imported") || len(diags) != 2 {
		t.Errorf("warns %v", diags)
	}
	if !strings.Contains(got, "type Order {\n  count: int32\n}") {
		t.Errorf("reads as\n%s", got)
	}
}
