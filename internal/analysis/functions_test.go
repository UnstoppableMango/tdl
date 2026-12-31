package analysis_test

import (
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/internal/analysis"
	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
)

const functions = `package shop

alias Handler = (id: string) -> string
type Pred: (string) -> bool

type Service {
  name: string
  get(id: string) -> string
  handlers: [Handler]
  check: Pred
  pick: [string -> int] | string
}

enum Event {
  Changed { at: string notify: string -> () }
}

target go for shop { annotate }
`

// A backend that writes no function types gets every field holding one
// left out, with a warning at the field.
func TestRequestDropsFunctionFields(t *testing.T) {
	file, err := parser.Parse("shop.tdl", strings.NewReader(functions))
	if err != nil {
		t.Fatal(err)
	}
	m, problems := sema.Lower(file)
	if len(problems) > 0 {
		t.Fatal(problems)
	}

	req, diags := analysis.Request(m, plugin.Description{Name: "go"}, "go", "")
	var warned []string
	for _, d := range diags {
		if d.GetCode() == host.LossUnsupported {
			warned = append(warned, d.GetMessage())
		}
	}
	if len(warned) != 5 {
		t.Fatalf("warnings = %v, want one for each of get, handlers, check, pick, and notify", warned)
	}
	if !strings.Contains(warned[0], "Service.get holds a function type, which the go backend does not write yet") {
		t.Errorf("warning = %s", warned[0])
	}
	_, svc, _ := req.GetModel().FindDecl("Service")
	if fields := req.GetModel().Decl(svc).Fields(); len(fields) != 1 || fields[0].GetMeta().GetName() != "name" {
		t.Errorf("Service fields = %v, want only name", fields)
	}
	if got := diags[0].GetPosition().GetLine(); got != 8 {
		t.Errorf("warning on line %d, want the field's line 8", got)
	}

	// The model's TDL keeps them, so annotations carry them.
	if items := req.GetAnalysis().GetSource().GetItems(); !strings.Contains(items[2].GetSource(), "get: (id: string) -> string") {
		t.Errorf("source = %v, want Service with get", items[2].GetSource())
	}

	// A backend that writes them gets the model whole.
	req, _ = analysis.Request(m, plugin.Description{Name: "go", Functions: true}, "go", "")
	_, svc, _ = req.GetModel().FindDecl("Service")
	if fields := req.GetModel().Decl(svc).Fields(); len(fields) != 5 {
		t.Errorf("Service fields = %d, want 5", len(fields))
	}
}
