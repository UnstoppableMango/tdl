package haskell_test

import (
	"testing"

	"github.com/unstoppablemango/tdl/backend/haskell"
)

func TestFunctionsDescribed(t *testing.T) {
	if !(haskell.Backend{}).Describe().Functions {
		t.Error("Describe().Functions = false")
	}
}

// A function type is curried, no result is (), and a record holding one,
// directly or through another declaration, derives only Generic.
func TestFunctions(t *testing.T) {
	m := lowerSource(t, "shop.tdl", `package shop

type Widget { name: string }

alias Handler = (id: string, locale: string) -> Widget

type WidgetService {
  getWidget(id: string, locale: string) -> Widget
  notify(w: Widget)
  find: (query: string, limit: int) -> [Widget]
  filters: [(Widget) -> bool]
  compose: ((Widget) -> bool) -> Widget -> ()
  matcher: ((Widget) -> bool)?
  ping: () -> bool
}

type Callback: (Widget) -> ()

type Registry { service: WidgetService }

type Box<T> { item: T }

type Boxed { box: Box<(Widget) -> bool> }
`, nil)
	resp := generate(t, m)
	src := check(t, resp)
	contains(t, src,
		"type Handler = Text -> Text -> Widget\n",
		"getWidget :: Text -> Text -> Widget",
		"notify :: Widget -> ()",
		"find :: Text -> Int64 -> [Widget]",
		"filters :: [Widget -> Bool]",
		"compose :: (Widget -> Bool) -> Widget -> ()",
		"matcher :: Maybe (Widget -> Bool)",
		"ping :: () -> Bool",
		"newtype Callback = Callback (Widget -> ())\n  deriving stock (Generic)\n",
		"data Registry = Registry\n  { service :: WidgetService\n  }\n  deriving stock (Generic)\n",
		"data Boxed = Boxed\n  { box :: Box (Widget -> Bool)\n  }\n  deriving stock (Generic)\n",
		"data Widget = Widget\n  { name :: Text\n  }\n  deriving stock (Eq, Ord, Show, Generic)\n",
		"data Box t = Box\n  { item :: t\n  }\n  deriving stock (Eq, Ord, Show, Generic, Functor",
	)
	for _, name := range []string{"WidgetService", "Callback", "Registry", "Boxed"} {
		if !warned(resp, name, "function", "Eq, Ord, Show") {
			t.Errorf("no warning that %s leaves out its instances: %+v", name, resp.GetDiagnostics())
		}
	}
	if warned(resp, "Widget holds") || warned(resp, "Box holds") {
		t.Errorf("a record holding no function warned: %+v", resp.GetDiagnostics())
	}
}

// A derive directive on a record holding a function is left out too, since
// nothing can derive an instance over a function for it.
func TestFunctionsDropDerive(t *testing.T) {
	m := lowerSource(t, "shop.tdl", `package shop

target haskell for shop {
  derive("Control.DeepSeq", "NFData")
}

type Hooks { onSave: (id: string) -> () }
`, nil)
	resp := generate(t, m)
	src := check(t, resp)
	contains(t, src, "data Hooks = Hooks\n  { onSave :: Text -> ()\n  }\n  deriving stock (Generic)\n")
	absent(t, src, "NFData", "DeriveAnyClass")
	if !warned(resp, "Hooks", "Eq, Ord, Show, NFData") {
		t.Errorf("no warning naming NFData: %+v", resp.GetDiagnostics())
	}
}
