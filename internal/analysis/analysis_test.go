package analysis_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/internal/analysis"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
)

const source = `package shop

type Email: string
type WorkEmail: Email
alias Tags = {string}

type Order {
  id: string
  userID: int
  tags: Tags
  byName: {string -> Email}
  note: Email?
  shipOn: WorkEmail | null
  pay: Payment
  charge(tags: Tags) -> PayRef
  onDone: Payment -> ()
}

enum Payment {
  Card { last4: string }
  Cash
}

enum Wire {
  Wired { at: string }
}

enum Status {
  Draft
}

enum Maybe<T> {
  Just { value: T }
  Nothing
}

type Boxed {
  maybe: Maybe<string>
}

type PayRef: Payment

type Shelf {
  rows: [Tags]
}

class Named {
  name: string
}

target rust for shop {
  discriminant("tag")
}

target go for shop {
  file("x")
  discriminant("type")
  Wire => discriminant("via")
}
`

func analyze(t *testing.T, target string) (*ir.Model, *plugin.Analysis) {
	t.Helper()
	file, err := parser.Parse("tdl", strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	model, diags := sema.Lower(file)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	return model, analysis.Analyze(model, target)
}

// field returns the view of the type of one of Order's fields.
func field(t *testing.T, m *ir.Model, a *plugin.Analysis, name string) *plugin.TypeView {
	t.Helper()
	d, _, ok := m.FindDecl("Order")
	if !ok {
		t.Fatal("no declaration Order")
	}
	for _, f := range d.Fields() {
		if f.GetMeta().GetName() == name {
			return a.GetTypes()[f.GetType().GetIndex()]
		}
	}
	t.Fatalf("no field Order.%s", name)
	return nil
}

func declName(m *ir.Model, id *ir.ID) string {
	return m.Decl(id).GetMeta().GetName()
}

func TestTypeForms(t *testing.T) {
	m, a := analyze(t, "go")
	typ := func(id *ir.ID) *plugin.TypeView { return a.GetTypes()[id.GetIndex()] }

	if v := field(t, m, a, "id"); v.GetForm() != plugin.Form_FORM_PRIMITIVE || v.GetName() != "string" {
		t.Errorf("id = %v, want the primitive string", v)
	}

	// An alias is described as what it expands to.
	tags := field(t, m, a, "tags")
	if tags.GetForm() != plugin.Form_FORM_SET || typ(tags.GetElem()).GetName() != "string" {
		t.Errorf("tags = %v, want a set of string", tags)
	}
	if m.Type(tags.GetId()).GetCtor().GetName() == "Tags" {
		t.Errorf("tags.id = %v, want the entry Tags expands to", tags.GetId())
	}

	byName := field(t, m, a, "byName")
	if byName.GetForm() != plugin.Form_FORM_MAP ||
		typ(byName.GetKey()).GetName() != "string" ||
		declName(m, typ(byName.GetElem()).GetDecl()) != "Email" {
		t.Errorf("byName = %v, want a map of string to Email", byName)
	}

	if v := field(t, m, a, "note"); v.GetForm() != plugin.Form_FORM_OPTION {
		t.Errorf("note = %v, want an option", v)
	}
	if v := field(t, m, a, "shipOn"); v.GetForm() != plugin.Form_FORM_NULLABLE {
		t.Errorf("shipOn = %v, want a nullable", v)
	}
	if v := field(t, m, a, "pay"); v.GetForm() != plugin.Form_FORM_NAMED || declName(m, v.GetDecl()) != "Payment" {
		t.Errorf("pay = %v, want the declaration Payment", v)
	}

	// An argument naming an alias is described as what it expands to.
	shelf, _, _ := m.FindDecl("Shelf")
	rows := a.GetTypes()[shelf.Fields()[0].GetType().GetIndex()]
	if v := typ(rows.GetElem()); rows.GetForm() != plugin.Form_FORM_LIST || v.GetForm() != plugin.Form_FORM_SET || v.GetId().GetIndex() != rows.GetElem().GetIndex() {
		t.Errorf("rows = %v with element %v, want a list of the entry Tags expands to", rows, v)
	}
}

// An enum applied to one argument is an option only when it is the
// prelude's Option or Nullable.
func TestGenericEnumIsNamed(t *testing.T) {
	m, a := analyze(t, "go")
	d, _, ok := m.FindDecl("Boxed")
	if !ok {
		t.Fatal("no declaration Boxed")
	}
	v := a.GetTypes()[d.Fields()[0].GetType().GetIndex()]
	if v.GetForm() != plugin.Form_FORM_NAMED || declName(m, v.GetDecl()) != "Maybe" {
		t.Errorf("maybe = %v, want the declaration Maybe", v)
	}
}

func TestTypeRefusals(t *testing.T) {
	m, a := analyze(t, "go")
	reasons := map[plugin.Refusal_Reason][]string{}
	for i, v := range a.GetTypes() {
		if r := v.GetRefusal(); r != nil {
			reasons[r.GetReason()] = append(reasons[r.GetReason()], r.GetSubject())
			if r.GetPosition() != m.GetTypes()[i].GetPosition() && r.GetReason() != plugin.Refusal_REASON_UNRESOLVED {
				t.Errorf("type %d: refusal at %v, want the type's position", i, r.GetPosition())
			}
		}
	}
	// The prelude's Option and Nullable are written over a parameter.
	if !slices.Contains(reasons[plugin.Refusal_REASON_PARAM], "T") {
		t.Errorf("refusals = %v, want the prelude's parameter T refused", reasons)
	}

	// A collection missing its arguments is refused, not indexed past.
	byName := m.GetTypes()[field(t, m, a, "byName").GetId().GetIndex()]
	byName.Args = nil
	v := analysis.Analyze(m, "go").GetTypes()[field(t, m, a, "byName").GetId().GetIndex()]
	if r := v.GetRefusal(); r.GetReason() != plugin.Refusal_REASON_MISSING_ARG || r.GetSubject() != "Map" {
		t.Errorf("Map without arguments = %v, want refused for a missing argument", v)
	}
}

// A function is refused, so a backend opts in, and its parts are expanded
// like an element.
func TestFunctionView(t *testing.T) {
	m, a := analyze(t, "go")
	charge := field(t, m, a, "charge")
	if charge.GetForm() != plugin.Form_FORM_FUNCTION || charge.GetRefusal().GetReason() != plugin.Refusal_REASON_FUNCTION {
		t.Fatalf("charge = %v, want a refused function", charge)
	}
	if r := charge.GetRefusal().GetPosition(); r != m.Type(charge.GetId()).GetPosition() {
		t.Errorf("refusal at %v, want the type's position", r)
	}
	params := charge.GetParams()
	if len(params) != 1 || a.GetTypes()[params[0].GetIndex()].GetForm() != plugin.Form_FORM_SET {
		t.Errorf("params = %v, want the alias Tags expanded to a set", params)
	}
	if res := charge.GetResult(); res == nil || declName(m, a.GetTypes()[res.GetIndex()].GetDecl()) != "PayRef" {
		t.Errorf("result = %v, want PayRef", res)
	}
	var refs []string
	for _, id := range charge.GetReferences() {
		refs = append(refs, declName(m, id))
	}
	if !slices.Equal(refs, []string{"string", "Set", "PayRef"}) {
		t.Errorf("references = %v", refs)
	}
	if done := field(t, m, a, "onDone"); done.GetResult() != nil || len(done.GetParams()) != 1 {
		t.Errorf("onDone = %v, want one parameter and no result", done)
	}
}

func TestDeclViews(t *testing.T) {
	m, a := analyze(t, "go")
	view := func(name string) *plugin.DeclView {
		_, id, ok := m.FindDecl(name)
		if !ok {
			t.Fatalf("no declaration %s", name)
		}
		return a.GetDecls()[id.GetIndex()]
	}

	order := view("Order")
	if !order.GetOwn() {
		t.Error("Order is not the model's own")
	}
	if view("string").GetOwn() {
		t.Error("the prelude's string is the model's own")
	}

	var refs []string
	for _, id := range order.GetReferences() {
		refs = append(refs, declName(m, id))
	}
	want := []string{"string", "int", "Set", "Email", "Map", "Option", "WorkEmail", "Nullable", "Payment", "PayRef"}
	if !slices.Equal(refs, want) {
		t.Errorf("Order references %v, want %v", refs, want)
	}

	var words [][]string
	for _, f := range order.GetFields() {
		words = append(words, f.GetWords())
	}
	if !slices.Equal(words[1], []string{"user", "ID"}) || len(words) != 9 {
		t.Errorf("Order's field words = %v", words)
	}

	pay := view("Payment")
	if !pay.GetFielded() || pay.GetDiscriminant() != "type" {
		t.Errorf("Payment fielded %v, discriminant %q; want fielded on the block's \"type\"", pay.GetFielded(), pay.GetDiscriminant())
	}
	if got := pay.GetVariants()[0].GetFields()[0].GetWords(); !slices.Equal(got, []string{"last4"}) {
		t.Errorf("Card.last4 words = %v", got)
	}
	if got := view("Wire").GetDiscriminant(); got != "via" {
		t.Errorf("Wire discriminant = %q, want its own \"via\"", got)
	}
	if view("Status").GetFielded() {
		t.Error("Status is fielded")
	}

	under := view("WorkEmail").GetUnderlying()
	if v := a.GetTypes()[under.GetIndex()]; v.GetForm() != plugin.Form_FORM_PRIMITIVE || v.GetName() != "string" {
		t.Errorf("WorkEmail's underlying type = %v, want string", v)
	}
	// A newtype over a declaration that is not one ends at that declaration.
	under = view("PayRef").GetUnderlying()
	if v := a.GetTypes()[under.GetIndex()]; v.GetForm() != plugin.Form_FORM_NAMED || declName(m, v.GetDecl()) != "Payment" {
		t.Errorf("PayRef's underlying type = %v, want Payment", v)
	}
}

func TestDiscriminantIsPerTarget(t *testing.T) {
	m, a := analyze(t, "typescript")
	_, id, _ := m.FindDecl("Wire")
	if got := a.GetDecls()[id.GetIndex()].GetDiscriminant(); got != analysis.DefaultDiscriminant {
		t.Errorf("Wire discriminant for typescript = %q, want the default", got)
	}
}

func TestWords(t *testing.T) {
	for in, want := range map[string][]string{
		"userID":     {"user", "ID"},
		"HTTPServer": {"HTTP", "Server"},
		"last4":      {"last4"},
		"snake_case": {"snake", "case"},
		"":           nil,
	} {
		if got := analysis.Words(in); !slices.Equal(got, want) {
			t.Errorf("Words(%q) = %q, want %q", in, got, want)
		}
	}
}

// names are the declarations ids name, by name.
func names(m *ir.Model, ids []*ir.ID) []string {
	var out []string
	for _, id := range ids {
		out = append(out, declName(m, id))
	}
	return out
}

func TestMemberReferences(t *testing.T) {
	m, a := analyze(t, "go")
	members := func(decl string) []*plugin.MemberView {
		_, id, ok := m.FindDecl(decl)
		if !ok {
			t.Fatalf("no declaration %s", decl)
		}
		return a.GetDecls()[id.GetIndex()].GetFields()
	}

	order := members("Order")
	for i, want := range [][]string{
		{"string"},
		{"int"},
		{"string", "Set"}, // Tags expands to {string}
		{"string", "Email", "Map"},
		{"Email", "Option"},
		{"WorkEmail", "Nullable"},
		{"Payment"},
	} {
		if got := names(m, order[i].GetReferences()); !slices.Equal(got, want) {
			t.Errorf("Order field %d references %v, want %v", i, got, want)
		}
	}

	// A type argument's declaration comes before its constructor's, as in
	// DeclView.references.
	if got, want := names(m, members("Boxed")[0].GetReferences()), []string{"string", "Maybe"}; !slices.Equal(got, want) {
		t.Errorf("Boxed.maybe references %v, want %v", got, want)
	}

	_, id, _ := m.FindDecl("Payment")
	card := a.GetDecls()[id.GetIndex()].GetVariants()[0]
	if len(card.GetReferences()) != 0 {
		t.Errorf("variant Card references %v, want none", names(m, card.GetReferences()))
	}
	if got := names(m, card.GetFields()[0].GetReferences()); !slices.Equal(got, []string{"string"}) {
		t.Errorf("Card.last4 references %v, want [string]", got)
	}
}

// TestMemberReferencesCoverDecl holds every declaration in the conformance
// corpus to naming, through its members and a newtype's base or an alias's
// target, exactly what DeclView.references lists, in the same order.
func TestMemberReferencesCoverDecl(t *testing.T) {
	dirs, err := filepath.Glob("../../testdata/conformance/*")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no corpus found: %v", err)
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			if reason, err := os.ReadFile(filepath.Join(dir, "pending")); err == nil {
				t.Skip(strings.TrimSpace(string(reason)))
			}
			path := filepath.Join(dir, "source.tdl")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			file, err := parser.Parse(path, strings.NewReader(string(src)))
			if err != nil {
				t.Fatal(err)
			}
			m, diags := sema.Lower(file, sema.WithLoader(sema.FSLoader{}))
			if len(diags) > 0 {
				t.Fatal(diags)
			}
			a := analysis.Analyze(m, "")
			for i, d := range m.GetDecls() {
				v := a.GetDecls()[i]
				var got []*ir.ID
				add := func(ids []*ir.ID) {
					for _, id := range ids {
						if !slices.ContainsFunc(got, func(g *ir.ID) bool { return g.GetIndex() == id.GetIndex() }) {
							got = append(got, id)
						}
					}
				}
				for _, f := range v.GetFields() {
					add(f.GetReferences())
				}
				for _, variant := range v.GetVariants() {
					for _, f := range variant.GetFields() {
						add(f.GetReferences())
					}
				}
				for _, base := range []*ir.ID{d.GetNewtype().GetBase(), d.GetAlias().GetTarget()} {
					if m.Type(base) != nil {
						add(a.GetTypes()[base.GetIndex()].GetReferences())
					}
				}
				if g, w := names(m, got), names(m, v.GetReferences()); !slices.Equal(g, w) {
					t.Errorf("%s: members name %v, DeclView.references %v", d.GetMeta().GetName(), g, w)
				}
			}
		})
	}
}
