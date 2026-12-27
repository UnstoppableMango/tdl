package nix_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/backend/nix"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
)

// deps is an in-memory [sema.Loader] keyed by import path.
type deps map[string]string

func (d deps) Load(_, path string) (string, string, error) {
	src, ok := d[path]
	if !ok {
		return path, "", os.ErrNotExist
	}
	return path, src, nil
}

func generate(t *testing.T, name, src string, d deps) *plugin.Response {
	t.Helper()
	file, err := parser.Parse(name, strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	m, diags := sema.Lower(file, sema.WithLoader(d))
	if len(diags) > 0 {
		t.Fatal(diags.Error())
	}
	resp, err := nix.Backend{}.Generate(context.Background(), &plugin.Request{Target: nix.Name, Model: m})
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

const catalog = `package shop.catalog
type Sku: string
alias Codes = [Sku]
type Box<T> { item: T }
enum Size { S M }
target nix for shop.catalog {
  out("gen/catalog")
  Size => name("Sizes")
}
`

const order = `package shop.order
import "catalog.tdl" as catalog
type Order {
  sku: catalog.Sku
  codes: catalog.Codes
  size: catalog.Size
  box: catalog.Box<int>
}
target nix for shop.order { out("gen/order") }
`

func TestExtern(t *testing.T) {
	cat := generate(t, "catalog.tdl", catalog, nil)
	resp := generate(t, "order.tdl", order, deps{"catalog.tdl": catalog})
	if len(resp.GetFiles()) != 1 || len(resp.GetDiagnostics()) > 0 {
		t.Fatalf("files = %d, diagnostics = %v", len(resp.GetFiles()), resp.GetDiagnostics())
	}
	out := string(resp.GetFiles()[0].GetContent())
	contains(t, out,
		"sku = mkOption { type = (import ../../catalog/shop/catalog.nix { inherit lib; }).Sku; };",
		"codes = mkOption { type = (import ../../catalog/shop/catalog.nix { inherit lib; }).Codes; };",
		"size = mkOption { type = (import ../../catalog/shop/catalog.nix { inherit lib; }).Sizes; };",
		"box = mkOption { type = (import ../../catalog/shop/catalog.nix { inherit lib; }).Box types.int; };",
	)
	formatted(t, out)
	dir := t.TempDir()
	for out, r := range map[string]*plugin.Response{"gen/catalog": cat, "gen/order": resp} {
		f := r.GetFiles()[0]
		path := filepath.Join(dir, out, f.GetPath())
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, f.GetContent(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := runFile(t, filepath.Join(dir, "gen/order/shop/order.nix"), `[
  (eval m.Order { sku = "a"; codes = [ "b" ]; size = "M"; box.item = 1; })
  (ok m.Order { sku = "a"; codes = [ "b" ]; size = "L"; box.item = 1; })
]`)
	if err != nil {
		t.Fatalf("nix-instantiate: %v\n%s", err, got)
	}
	if want := `["{\"box\":{\"item\":1},\"codes\":[\"b\"],\"size\":\"M\",\"sku\":\"a\"}",false]`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestExternSkipped(t *testing.T) {
	for name, dep := range map[string]string{
		"no block": "package shop.catalog\ntype Sku: string\n",
		"no out":   "package shop.catalog\ntype Sku: string\ntarget nix for shop.catalog { file(\"c.nix\") }\n",
		"bad path": "package shop.catalog\ntype Sku: string\ntarget nix for shop.catalog { out(\"gen dir\") }\n",
	} {
		t.Run(name, func(t *testing.T) {
			resp := generate(t, "order.tdl", `package shop.order
import "catalog.tdl" as catalog
type Order { sku: catalog.Sku }
type Kept { k: int }
target nix for shop.order { out("gen/order") }
`, deps{"catalog.tdl": dep})
			if out := string(resp.GetFiles()[0].GetContent()); strings.Contains(out, "Order") {
				t.Errorf("output has Order:\n%s", out)
			}
			warns(t, resp, [2]string{"", "Sku is"})
		})
	}
}

func TestExternRenamedByImporter(t *testing.T) {
	resp := generate(t, "order.tdl", `package shop.order
import "catalog.tdl" as _
type Order { sku: Sku }
type Kept { k: int }
target nix for shop.order {
  out("gen/order")
  Sku => name("OtherSku")
}
`, deps{"catalog.tdl": catalog})
	if out := string(resp.GetFiles()[0].GetContent()); strings.Contains(out, "OtherSku") {
		t.Errorf("output names OtherSku:\n%s", out)
	}
	warns(t, resp, [2]string{"", "Sku is renamed outside its own file"})
}
