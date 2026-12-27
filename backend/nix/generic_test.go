package nix_test

import "testing"

const generic = `package shop
type Page<T> {
  items: [T]
  next: Page<T>?
}
type Pair<K, V> { key: K value: V }
type Cart { total: int }
type Carts {
  page: Page<Cart>
  names: Page<string>
  pair: Pair<string, Page<int>>
}
`

func TestGeneric(t *testing.T) {
	_, out := gen(t, generic)
	contains(t, out,
		"Page = T: struct { items = mkOption { type = types.listOf T; };",
		"next = optional { type = opaque (Page T); };",
		"Pair = K: V: struct {",
		"page = mkOption { type = Page Cart; };",
		"names = mkOption { type = Page types.str; };",
		"pair = mkOption { type = Pair types.str (Page types.int); };",
	)
}

func TestGenericEvaluates(t *testing.T) {
	_, out := gen(t, generic)
	got := evaluate(t, out, `[
  (eval m.Carts { page.items = [ { total = 1; } ]; names.items = [ "a" ]; pair = { key = "k"; value.items = [ 2 ]; }; })
  (ok m.Carts { page.items = [ { total = "1"; } ]; names.items = [ ]; pair = { key = "k"; value.items = [ ]; }; })
  (ok m.Carts { page.items = [ ]; names.items = [ 1 ]; pair = { key = "k"; value.items = [ ]; }; })
]`)
	if want := `["{\"names\":{\"items\":[\"a\"]},\"page\":{\"items\":[{\"total\":1}]},\"pair\":{\"key\":\"k\",\"value\":{\"items\":[2]}}}",false,false]`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestGenericWarns(t *testing.T) {
	resp, out := gen(t, `package shop
class Audited { }
type Box<T> { item: T }
type Page<f, T> { items: f<T> }
type Envelope<T> requires Audited<T> { body: T }
type Boxes { page: Page<Box, int> }
type lib<let> { x: let }
`)
	contains(t, out,
		"Page = f: T: struct { items = mkOption { type = f T; };",
		"page = mkOption { type = Page Box types.int; };",
		"Envelope = T: struct {",
	)
	warns(t, resp,
		[2]string{"lossy.generic", "type parameter f"},
		[2]string{"lossy.class", "Envelope"},
		[2]string{"", "lib"},
	)
}

func TestGenericAliasSkipped(t *testing.T) {
	resp, out := gen(t, `package shop
type Page<T> { items: [T] }
alias Pages<T> = [Page<T>]
alias Identity<T> = T
alias Concrete = Identity<int>
alias Maybe<T> = T?
type Uses { p: Pages<int> }
type Chained { c: Concrete }
type Wrapped { w: Maybe<int> }
type Kept { k: int }
`)
	contains(t, out, "inherit Page Kept ;")
	warns(t, resp, [2]string{"lossy.generic", "Pages"}, [2]string{"lossy.generic", "Identity"}, [2]string{"lossy.generic", "Maybe"})
}

func TestGenericConstrained(t *testing.T) {
	_, out := gen(t, `package shop
type NonEmpty<T>: [T] where { length(1..) }
type Uses { names: NonEmpty<string> }
`)
	got := evaluate(t, out, `[
  (eval m.Uses { names = [ "a" ]; })
  (ok m.Uses { names = [ ]; })
  (ok m.Uses { names = [ 1 ]; })
]`)
	if want := `["{\"names\":[\"a\"]}",false,false]`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestGenericConstructorSkipped(t *testing.T) {
	resp, out := gen(t, `package shop
type Box<T> { item: T }
type Wrap<f, T> { x: f<T> }
type Bare { box: Box }
type Tree<T> { v: T  kids: Wrap<Tree, T>? }
type Kept { w: Wrap<Box, int> }
type Over { b: Box<int, int> }
`)
	contains(t, out, "inherit Box Wrap Kept ;", "type = Wrap Box types.int;")
	warns(t, resp, [2]string{"lossy.generic", "Box takes 1 type arguments and is given 0"}, [2]string{"lossy.generic", "Box takes 1 type arguments and is given 2"}, [2]string{"lossy.generic", "Tree is passed unapplied"})
}
