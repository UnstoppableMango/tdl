package typescript_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/backend/internal/irtest"
	"github.com/unstoppablemango/tdl/backend/typescript"
	"github.com/unstoppablemango/tdl/plugin"
)

// A function type is a TypeScript function type, keeping its parameter
// names and naming an unnamed parameter by its position.
func TestFunctionTypes(t *testing.T) {
	resp := generateSource(t, `package example.functions

type Widget {
  id: string
}

alias Handler = (req: Widget) -> Widget

type WidgetService {
  getWidget(id: string, locale: string) -> Widget
  notify(w: Widget)
  find: (query: string, limit: int) -> [Widget]
  onChange: Widget -> ()
  filters: [(Widget) -> bool]
  fallback: ((string) -> Widget)?
  nullable: ((string) -> Widget) | null
  handler: Handler
  curried: string -> string -> Widget
  reserved: (class: string, new: int, type: string) -> ()
  strict: (eval: string, arguments: int) -> ()
  clash: (class: string, class_: string) -> ()
  nullableResult: [((string) -> Widget?)?]
}
`)
	for _, d := range resp.GetDiagnostics() {
		t.Errorf("diagnostic: %s", d.GetMessage())
	}
	contains(t, check(t, resp),
		"getWidget: (id: string, locale: string) => Widget;",
		"notify: (w: Widget) => void;",
		"find: (query: string, limit: number) => Widget[];",
		"onChange: (arg0: Widget) => void;",
		"filters: ((arg0: Widget) => boolean)[];",
		"fallback?: (arg0: string) => Widget;",
		"nullable: ((arg0: string) => Widget) | null;",
		"handler: (req: Widget) => Widget;",
		"curried: (arg0: string) => (arg0: string) => Widget;",
		"reserved: (class_: string, new_: number, type: string) => void;",
		"strict: (eval_: string, arguments_: number) => void;",
		"clash: (class__: string, class_: string) => void;",
		"nullableResult: (((arg0: string) => Widget | null) | null)[];",
	)
}

func TestDescribeWritesFunctions(t *testing.T) {
	if !(typescript.Backend{}).Describe().Functions {
		t.Error("Describe().Functions = false")
	}
}

// Import reads a TypeScript function type back only under annotate, so
// readback warns at each one.
func TestFunctionTypesUnderReadback(t *testing.T) {
	resp := generateSource(t, `package functions

type Service {
  get(id: string) -> string
}

target typescript for functions {
  readback
}
`)
	if d := resp.GetDiagnostics(); len(d) != 1 || d[0].GetCode() != emit.LossUnsupported || d[0].GetPosition().GetLine() != 4 {
		t.Errorf("diagnostics = %+v", d)
	}
}

// generateSource generates TypeScript from TDL source.
func generateSource(t *testing.T, src string) *plugin.Response {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "source.tdl"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, err := typescript.Backend{}.Generate(context.Background(), &plugin.Request{Target: typescript.Name, Model: irtest.Conformance(t, dir)})
	if err != nil {
		t.Fatal(err)
	}
	return resp
}
