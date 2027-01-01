package golang_test

import (
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/backend/golang"
)

func TestDescribeWritesFunctions(t *testing.T) {
	if !(golang.Backend{}).Describe().Functions {
		t.Error("Describe does not say the backend writes function types, so tdl drops them")
	}
}

func TestFunctionTypes(t *testing.T) {
	resp := generateTDL(t, `package shop

type Widget { id: string }

alias Handler = (req: Widget) -> Widget

type WidgetService {
  getWidget(id: string, locale: string) -> Widget
  notify(w: Widget)
  find: (query: string, limit: int) -> [Widget]
  onChange: Widget -> ()
  filters: [(Widget) -> bool]
  curried: string -> int -> bool
  handle: Handler
  keywords: (type: string, func: int) -> ()
  taken: (type: string, type_: int) -> ()
  sameName: (Widget: Widget) -> Widget?
}
`)
	if w := warnings(resp); len(w) != 0 {
		t.Fatalf("diagnostics = %+v", w)
	}
	contains(t, files(t, resp)["widget_service.go"],
		"GetWidget func(id string, locale string) Widget",
		"Notify func(w Widget)",
		"Find func(query string, limit int64) []Widget",
		"OnChange func(Widget)",
		"Filters []func(Widget) bool",
		"Curried func(string) func(int64) bool",
		"Handle func(req Widget) Widget",
		"Keywords func(type_ string, func_ int64)",
		"Taken func(type__ string, type_ int64)",
		"SameName func(Widget Widget) *Widget",
	)
}

// A function is not comparable in Go, so it cannot be a map key.
func TestFunctionSetIsUnsupported(t *testing.T) {
	resp := generateTDL(t, `package shop

type Hooks { set: {((string) -> bool)} }
`)
	if len(warnings(resp)) == 0 {
		t.Errorf("a set of functions generated without a warning:\n%v", sources(files(t, resp)))
	}
}

// A parameter reaching a map key inside a function type is comparable.
func TestFunctionMarksComparableParams(t *testing.T) {
	resp := generateTDL(t, `package shop

type Box<T> { check: ({T}) -> bool }
`)
	if w := warnings(resp); len(w) != 0 {
		t.Fatalf("diagnostics = %+v", w)
	}
	contains(t, files(t, resp)["box.go"], "type Box[T comparable] struct", "Check func(map[T]struct{}) bool")
}

// encoding/json refuses to marshal a function, so under json a field
// holding one is left out with a warning.
func TestFunctionUnderJSON(t *testing.T) {
	resp := generateTDL(t, `package shop

alias Hook = () -> ()
alias Wrap<T> = [T]

type Box<T> { v: T }
type Hooked: Hook

type Hooks {
  name: string
  onQty: (q: int) -> int
  all: [Hook]
  wrapped: Wrap<Hook>
  boxed: Box<Hook>
  hooked: Hooked
}

enum Event {
  Fired { hook: Hook? }
}

target go for shop { json }
`)
	n := 0
	for _, d := range resp.GetDiagnostics() {
		if strings.Contains(d.GetMessage(), "no JSON form") {
			n++
		}
	}
	if n != 6 {
		t.Errorf("got %d warnings, want one per field holding a function: %v", n, resp.GetDiagnostics())
	}
	got := files(t, resp)
	contains(t, got["hooks.go"], "Name string `json:\"name\"`", "OnQty func(q int64) int64 `json:\"-\"`", "All []func() `json:\"-\"`",
		"Wrapped []func() `json:\"-\"`", "Boxed Box[func()] `json:\"-\"`", "Hooked Hooked `json:\"-\"`")
	contains(t, got["event.go"], "Hook *func() `json:\"-\"`")
}
