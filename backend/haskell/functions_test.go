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

// A key record derives Eq and Ord, so a key over a field holding a function
// is left out, and a key function of one such field is kept.
func TestFunctionsInKeys(t *testing.T) {
	m := lowerSource(t, "shop.tdl", `package shop

target haskell for shop {
  Doc => key(id, on)
  Hook => key(on)
}

type Doc: Entity {
  id: string
  on: (x: string) -> ()
}

type Hook: Entity {
  on: (x: string) -> ()
}
`, nil)
	resp := generate(t, m)
	src := check(t, resp)
	contains(t, src, "hookKey :: Hook -> Text -> ()\n")
	absent(t, src, "DocKey")
	if !warned(resp, "key", "function") {
		t.Errorf("no warning that Doc's key is left out: %+v", resp.GetDiagnostics())
	}
}

// A function reached through a synonym's parameter renders in the frame
// that bound it.
func TestFunctionsThroughSynonym(t *testing.T) {
	m := lowerSource(t, "shop.tdl", `package shop

alias Id<A> = A

type Wrapper<T> { value: Id<(T) -> ()> }
`, nil)
	src := check(t, generate(t, m))
	contains(t, src, "value :: Id (t -> ())")
}
