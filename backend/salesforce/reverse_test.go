package salesforce_test

import (
	"context"
	"path"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/backend/internal/irtest"
	"github.com/unstoppablemango/tdl/backend/salesforce"
	"github.com/unstoppablemango/tdl/internal/analysis"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/internal/unlower"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
)

// generateTDL generates src, failing on any diagnostic.
func generateTDL(t *testing.T, src string) []*plugin.File {
	t.Helper()
	resp := generateSource(t, src)
	for _, d := range resp.GetDiagnostics() {
		t.Errorf("generating: %s", d.GetMessage())
	}
	return resp.GetFiles()
}

// generateSource lowers and generates src.
func generateSource(t *testing.T, src string) *plugin.Response {
	t.Helper()
	file, err := parser.Parse("source.tdl", strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	model, diags := sema.Lower(file)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	b := salesforce.Backend{}
	req, problems := analysis.Request(model, b.Describe(), salesforce.Name, "out")
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	resp, err := b.Generate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// readBack imports files and prints the model as TDL.
func readBack(t *testing.T, files []*plugin.File) (string, []*plugin.Diagnostic) {
	t.Helper()
	resp, err := salesforce.Backend{}.Import(context.Background(), &plugin.ImportRequest{Target: salesforce.Name, Files: files, Readback: true})
	if err != nil {
		t.Fatal(err)
	}
	if resp.GetModel() == nil {
		return "", resp.GetDiagnostics()
	}
	return ast.Fprint(unlower.File(resp.GetModel())), resp.GetDiagnostics()
}

// comesBack generates src and holds what it reads back to src.
func comesBack(t *testing.T, src string) {
	t.Helper()
	got, diags := readBack(t, generateTDL(t, src))
	for _, d := range diags {
		t.Errorf("import warns: %s", d.GetMessage())
	}
	if got != src {
		t.Errorf("reads back as\n%s\nwant\n%s", got, src)
	}
}

func hasDiag(diags []*plugin.Diagnostic, code, text string) bool {
	for _, d := range diags {
		if (code == "" || d.GetCode() == code) && strings.Contains(d.GetMessage(), text) {
			return true
		}
	}
	return false
}

// object is an object file as generating writes one for Thing, with extra
// elements.
func object(name, extra string) *plugin.File {
	return &plugin.File{Path: "objects/" + name + "/" + name + ".object-meta.xml", Content: []byte(`<CustomObject>
<deploymentStatus>Deployed</deploymentStatus>
<label>Thing</label>
<nameField><displayFormat>Thing-{0000}</displayFormat><label>Thing Number</label><type>AutoNumber</type></nameField>
<pluralLabel>Things</pluralLabel>
<sharingModel>ReadWrite</sharingModel>
` + extra + `</CustomObject>`)}
}

// field is a field file holding body.
func field(object, name, body string) *plugin.File {
	return &plugin.File{Path: "objects/" + object + "/fields/" + name + ".field-meta.xml",
		Content: []byte("<CustomField><fullName>" + name + "</fullName>" + body + "</CustomField>")}
}

// What generating writes for an object reads back as the source.
func TestObjectsReadBack(t *testing.T) {
	comesBack(t, `package salesforce

/// A customer.
///
/// It has two paragraphs.
type Customer: Entity { }

deprecated("use Customer")
type Client: Entity { }

type LineItem: Entity { }

target salesforce for salesforce {
  LineItem => name("Line_Item")
  LineItem => label("Line")
  LineItem => plural("Line items")
}
`)
}

// What generating writes for fields reads back as the source.
func TestFieldsReadBack(t *testing.T) {
	comesBack(t, `package salesforce

type Customer: Entity {
  name: string
  vip: bool
  since: date?
}

type Order: Entity {
  sku: string
  customer: Customer
  referrer: Customer?
  total: decimal
  units: int64?
  placedAt: instant
  status: Status
  flags: {Flags}
  /// The old code.
  deprecated("use sku") ref: string?
}

enum Status { Open Closed }
enum Flags { Gift Rush }

target salesforce for salesforce {
  Order => key(sku)
  Order.sku => name("SKU")
  Order.sku => label("Stock unit")
  Order.sku => length(40)
  Order.total => scale(2)
}
`)
}

// Fields with no TDL form warn under their codes and are not read.
func TestFieldsWarn(t *testing.T) {
	files := []*plugin.File{
		object("Thing__c", ""),
		field("Thing__c", "Name__c", "<label>Name</label><length>255</length><required>true</required><type>Text</type><unique>true</unique>"),
		field("Thing__c", "Due__c", "<label>Due</label><type>Time</type>"),
		field("Thing__c", "acme__Tier__c", "<label>Tier</label><type>Text</type>"),
		field("Thing__c", "Owner__c", "<label>Owner</label><referenceTo>User</referenceTo><type>Lookup</type>"),
		field("Thing__c", "Done__c", "<defaultValue>NOT(FALSE)</defaultValue><label>Done</label><trackHistory>true</trackHistory><type>Checkbox</type>"),
		field("Thing__c", "Kind__c", "<label>Kind</label><type>Picklist</type><valueSet><restricted>true</restricted><valueSetDefinition><sorted>false</sorted>"+
			"<value><fullName>In Progress</fullName><default>false</default><label>In Progress</label></value></valueSetDefinition></valueSet>"),
	}
	got, diags := readBack(t, files)
	for _, want := range []struct{ code, text string }{
		{"lossy.constraint", "Name__c is unique"},
		{"lossy.unsupported", "Time field"},
		{"lossy.unsupported", "managed package"},
		{"lossy.default", "Done__c defaults to NOT(FALSE)"},
		{"lossy.unsupported", "not a TDL name"},
		{"lossy.unsupported", "no TDL form, which are not read: deleteConstraint, relationshipName, trackHistory"},
	} {
		if !hasDiag(diags, want.code, want.text) {
			t.Errorf("no %q warning containing %q in %v", want.code, want.text, diags)
		}
	}
	if len(diags) != 6 {
		t.Errorf("%d warnings, want 6: %v", len(diags), diags)
	}
	const wantTDL = "package salesforce\n\ntype Thing: Entity {\n  name: string\n  owner: User?\n  done: bool\n}\n\n" +
		"type User: Entity { }\n\ntarget salesforce for salesforce {\n  User => standard(\"User\")\n}\n"
	if got != wantTDL {
		t.Errorf("reads as\n%s\nwant\n%s", got, wantTDL)
	}
}

// A required checkbox is a respelling, reported only under readback.
func TestRequiredCheckboxIsReadBackLoss(t *testing.T) {
	files := []*plugin.File{object("Thing__c", ""), field("Thing__c", "Done__c", "<defaultValue>false</defaultValue><label>Done</label><required>true</required><type>Checkbox</type>")}
	for _, readback := range []bool{false, true} {
		resp, err := salesforce.Backend{}.Import(context.Background(), &plugin.ImportRequest{Target: salesforce.Name, Files: files, Readback: readback})
		if err != nil {
			t.Fatal(err)
		}
		if got := hasDiag(resp.GetDiagnostics(), "lossy.optional", "never empty"); got != readback || len(resp.GetDiagnostics()) > 1 {
			t.Errorf("readback %t: %v", readback, resp.GetDiagnostics())
		}
	}
}

// A master-detail field reads back as a required reference marked master.
func TestMasterDetailReadsBack(t *testing.T) {
	src := `package salesforce

type Order: Entity { }

type LineItem: Entity {
  order: Order
}
`
	files := generateTDL(t, src)
	for _, f := range files {
		s := string(f.GetContent())
		s = strings.Replace(s, "<type>Lookup</type>", "<type>MasterDetail</type>", 1)
		s = strings.Replace(s, "<deleteConstraint>Restrict</deleteConstraint>", "", 1)
		s = strings.Replace(s, "<required>true</required>", "<relationshipOrder>0</relationshipOrder>", 1)
		s = strings.Replace(s, "ReadWrite", "ControlledByParent", 1)
		f.Content = []byte(s)
	}
	got, diags := readBack(t, files)
	if len(diags) > 0 {
		t.Errorf("import warns: %v", diags)
	}
	if want := src + "\ntarget salesforce for salesforce {\n  LineItem.order => master\n}\n"; got != want {
		t.Errorf("reads back as\n%s\nwant\n%s", got, want)
	}
}

// What has no TDL form warns under its code and is not read.
func TestObjectsWarn(t *testing.T) {
	files := []*plugin.File{
		object("Thing__c", "<enableHistory>true</enableHistory>\n<validationRules><fullName>R</fullName></validationRules>\n"),
		field("Account", "Tier__c", "<label>Tier</label><length>255</length><type>Text</type>"),
		field("acme__Thing__c", "Tier__c", "<label>Tier</label><type>Text</type>"),
		field("Lost__c", "Name__c", "<label>Name</label><type>Text</type>"),
		{Path: "objects/Thing__c/validationRules/Positive.validationRule-meta.xml", Content: []byte("<ValidationRule/>")},
		{Path: "objects/Thing__c/listViews/All.listView-meta.xml", Content: []byte("<ListView/>")},
		{Path: "layouts/Thing__c-Layout.layout-meta.xml", Content: []byte("<Layout/>")},
	}
	got, diags := readBack(t, files)
	for _, want := range []struct{ code, text string }{
		{"lossy.constraint", "Thing__c has a validation rule, which"},
		{"lossy.constraint", "Positive.validationRule-meta.xml"},
		{"lossy.unsupported", "enableHistory, listViews"},
		{"lossy.unsupported", "managed package"},
		{"lossy.unsupported", "no object file"},
		{"lossy.unsupported", "is not an object, a field, or a class"},
	} {
		if !hasDiag(diags, want.code, want.text) {
			t.Errorf("no %q warning containing %q in %v", want.code, want.text, diags)
		}
	}
	if len(diags) != 6 {
		t.Errorf("%d warnings, want 6: %v", len(diags), diags)
	}
	if want := "package salesforce\n\ntype Thing: Entity { }\n\ntype Account: Entity {\n  tier: string?\n}\n\n" +
		"target salesforce for salesforce {\n  Account => standard(\"Account\")\n}\n"; got != want {
		t.Errorf("reads as\n%s\nwant\n%s", got, want)
	}
}

// An object file that is not XML fails the import.
func TestObjectsRefuseBrokenXML(t *testing.T) {
	_, diags := readBack(t, []*plugin.File{{Path: "objects/A__c/A__c.object-meta.xml", Content: []byte("<CustomObject>")}})
	if len(diags) != 1 || diags[0].GetSeverity() != plugin.Severity_SEVERITY_ERROR || !strings.Contains(diags[0].GetMessage(), "is not object metadata") {
		t.Errorf("diagnostics = %v, want one error", diags)
	}
}

// Objects reading as one entity, or as a prelude name, warn and skip all
// but the first; a skipped folder warns for each file in it; and the last
// objects/ segment of a path names the object, even with a folder named
// objects above it. A standard object's own object file is not read.
func TestObjectsSkip(t *testing.T) {
	files := []*plugin.File{
		object("Line_Item__c", ""),
		object("LineItem__c", ""),
		object("Entity__c", ""),
		object("Account", ""),
		{Path: "objects/Account/validationRules/R.validationRule-meta.xml", Content: []byte("<ValidationRule/>")},
	}
	files[0].Path = "objects/proj/" + files[0].Path
	got, diags := readBack(t, files)
	for _, text := range []string{"LineItem__c reads as LineItem", "Entity__c reads as Entity", "Account.object-meta.xml is not read"} {
		if !hasDiag(diags, "lossy.unsupported", text) {
			t.Errorf("no warning containing %q in %v", text, diags)
		}
	}
	if len(diags) != 4 {
		t.Errorf("%d warnings, want 4: %v", len(diags), diags)
	}
	if !hasDiag(diags, "lossy.constraint", "R.validationRule-meta.xml, which is not read") {
		t.Errorf("no validation rule warning in %v", diags)
	}
	if !strings.Contains(got, "type LineItem: Entity { }") || !strings.Contains(got, `LineItem => name("Line_Item")`) || !strings.Contains(got, `Account => standard("Account")`) ||
		!strings.Contains(got, `LineItem => autoNumber("Thing-{0000}")`) {
		t.Errorf("reads as\n%s", got)
	}
}

// Fields that cannot regenerate as read warn: a second field reading as
// one name, an enum taking a prelude name, a length or scale generating
// refuses, and an external ID on a type generating never keys.
func TestFieldsRefuseWhatCannotRegenerate(t *testing.T) {
	values := "<valueSet><restricted>true</restricted><valueSetDefinition><sorted>false</sorted>" +
		"<value><fullName>Open</fullName><default>false</default><label>Open</label></value></valueSetDefinition></valueSet>"
	files := []*plugin.File{
		object("Thing__c", ""),
		field("Thing__c", "Code__c", "<label>Code</label><length>255</length><type>Text</type>"),
		field("Thing__c", "code__c", "<label>Code</label><length>255</length><type>Text</type>"),
		field("Thing__c", "Entity__c", "<label>Entity</label><type>Picklist</type>"+values),
		field("Thing__c", "Note__c", "<label>Note</label><type>Text</type>"),
		field("Thing__c", "Rate__c", "<label>Rate</label><precision>18</precision><scale>20</scale><type>Number</type>"),
		field("Thing__c", "Done__c", "<defaultValue>false</defaultValue><externalId>true</externalId><label>Done</label><type>Checkbox</type>"),
	}
	got, diags := readBack(t, files)
	for _, text := range []string{"which another field has", "holds 0 characters", "20 decimal places", "not read as a key"} {
		if !hasDiag(diags, "lossy.unsupported", text) {
			t.Errorf("no warning containing %q in %v", text, diags)
		}
	}
	if strings.Contains(got, "length(") || strings.Contains(got, "scale(") || strings.Contains(got, "key(") || !strings.Contains(got, "entity: ThingEntity") {
		t.Errorf("reads as\n%s", got)
	}
}

// Normalize drops what import does not read from objects and fields, keeps
// every other file as written, and refuses an object that does not parse.
func TestNormalize(t *testing.T) {
	files := []*plugin.File{
		object("A__c", "<enableHistory>true</enableHistory>"),
		field("A__c", "B__c", "<label>B</label><type>Checkbox</type><trackHistory>true</trackHistory>"),
	}
	out, err := salesforce.Normalize(files)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range out {
		if s := string(f.GetContent()); strings.Contains(s, "History") || !strings.Contains(s, "<label>") {
			t.Errorf("%s = %s, want unread elements dropped", f.GetPath(), s)
		}
	}
	// A class's layout and line comments, and its metadata's status, are
	// not read.
	classes, err := salesforce.Normalize([]*plugin.File{
		{Path: "classes/A.cls", Content: []byte("// Code generated by tdl. DO NOT EDIT.\n\n/**\n * A.\n */\npublic class A {\n    public String b;\n}\n")},
		{Path: "classes/A.cls", Content: []byte("/** A. */ public class A { public String b; }")},
		{Path: "classes/A.cls-meta.xml", Content: []byte("<ApexClass><apiVersion>62.0</apiVersion><status>Deleted</status></ApexClass>")},
		{Path: "classes/A.cls-meta.xml", Content: []byte("<ApexClass><apiVersion>62.0</apiVersion><status>Active</status></ApexClass>")},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i += 2 {
		if a, b := string(classes[i].GetContent()), string(classes[i+1].GetContent()); a != b {
			t.Errorf("%s normalizes to\n%s\nand\n%s", classes[i].GetPath(), a, b)
		}
	}
	if _, err := salesforce.Normalize([]*plugin.File{{Path: "classes/A.cls", Content: []byte("public class {")}}); err == nil {
		t.Error("Normalize accepted a class that does not parse")
	}
	private := object("A__c", "")
	private.Content = []byte(strings.Replace(string(private.Content), "ReadWrite", "Private", 1))
	norm, err := salesforce.Normalize([]*plugin.File{private, object("A__c", "")})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := string(norm[0].GetContent()), string(norm[1].GetContent()); a != b {
		t.Errorf("an unread sharingModel normalizes to\n%s\nwant\n%s", a, b)
	}
	if _, err := salesforce.Normalize([]*plugin.File{{Path: "objects/A__c/A__c.object-meta.xml", Content: []byte("<CustomObject>")}}); err == nil {
		t.Error("Normalize accepted broken XML")
	}
}

// A directory hands import its Apex classes and unread folders, so they warn
// as named files do.
func TestImportPatternsReachUnreadFiles(t *testing.T) {
	for _, name := range []string{"A__c.object-meta.xml", "B__c.field-meta.xml", "All.listView-meta.xml", "A.cls", "A.cls-meta.xml"} {
		matched := false
		for _, p := range (salesforce.Backend{}).Describe().ImportPatterns {
			if ok, _ := path.Match(p, name); ok {
				matched = true
			}
		}
		if !matched {
			t.Errorf("no import pattern matches %s", name)
		}
	}
}

// A standard object's custom fields read back as an entity marked standard,
// and a lookup to a standard object no file extends as an empty one.
func TestStandardObjectsReadBack(t *testing.T) {
	comesBack(t, `package salesforce

type Order: Entity {
  customer: Account
  owner: User?
}

type Account: Entity {
  tier: string
}

type User: Entity { }

target salesforce for salesforce {
  Account => standard("Account")
  User => standard("User")
}
`)
}

// A field standing for a standard field writes nothing, so it does not read
// back, and an entity reads back named for its standard object: read-back
// loss.
func TestStandardFieldIsReadBackLoss(t *testing.T) {
	b := irtest.New("shop")
	name := irtest.Field("name", b.Named("string"))
	name.Directives = []*ir.Directive{directive("standard", irtest.Text("Name"))}
	customer := entity("Customer", name)
	customer.Directives = []*ir.Directive{directive("standard", irtest.Text("Account"))}
	b.Own(customer)
	b.Model.Targets = []*ir.TargetBlock{{Meta: &ir.Meta{Name: salesforce.Name}, Directives: []*ir.Directive{directive("readback")}}}
	diags := generate(t, b).GetDiagnostics()
	if !hasDiag(diags, "lossy.unsupported", "Customer.name stands for Account.Name") {
		t.Error("no read-back loss for a standard field")
	}
	if !hasDiag(diags, "lossy.name", "Customer stands for Account, which reads back as Account") {
		t.Error("no read-back loss for the entity's name")
	}
}

// Each field type import does not read warns at its type, or its formula,
// and the object is still read without it.
func TestUnsupportedFieldTypesWarn(t *testing.T) {
	got, diags := readBack(t, []*plugin.File{
		object("Thing__c", ""),
		field("Thing__c", "At__c", "\n<label>At</label>\n<type>Time</type>"),
		field("Thing__c", "Seq__c", "\n<displayFormat>{0}</displayFormat>\n<label>Seq</label>\n<type>AutoNumber</type>"),
		field("Thing__c", "Total__c", "\n<formula>1 + 2</formula>\n<label>Total</label>\n<precision>18</precision>\n<scale>0</scale>\n<type>Number</type>"),
		field("Thing__c", "Lines__c", "\n<label>Lines</label>\n<summaryOperation>count</summaryOperation>\n<type>Summary</type>"),
		field("Thing__c", "Site__c", "\n<label>Site</label>\n<scale>4</scale>\n<type>Location</type>"),
		field("Thing__c", "Code__c", "\n<label>Code</label>\n<length>255</length>\n<type>Text</type>"),
	})
	for _, want := range []struct {
		text string
		line int32
	}{
		{"At__c is a Time field", 3},
		{"Seq__c is an AutoNumber field", 4},
		{"Total__c is a formula field", 2},
		{"Lines__c is a Summary field", 4},
		{"Site__c is a Location field", 4},
	} {
		found := false
		for _, d := range diags {
			found = found || d.GetCode() == "lossy.unsupported" && strings.Contains(d.GetMessage(), want.text) && d.GetPosition().GetLine() == want.line
		}
		if !found {
			t.Errorf("no lossy.unsupported warning %q on line %d: %v", want.text, want.line, diags)
		}
	}
	if len(diags) != 5 {
		t.Errorf("%d warnings: %v", len(diags), diags)
	}
	if want := "package salesforce\n\ntype Thing: Entity {\n  code: string?\n}\n"; got != want {
		t.Errorf("reads as\n%s\nwant\n%s", got, want)
	}
}
