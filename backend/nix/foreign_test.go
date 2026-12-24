package nix_test

import (
	"strings"
	"testing"
)

const foreign = `package shop
import "catalog.tdl" as catalog
type Port: int
type Page<T> { items: [T] }
type Host {
  port: Port
  id: uuid
  sku: catalog.Sku
  ports: [Port]
}
target nix for shop {
  Port => foreign("lib.types.port")
  Page => foreign("lib.types.listOf")
  uuid => foreign("types.str")
}
`

func TestForeign(t *testing.T) {
	resp := generate(t, "shop.tdl", foreign, deps{"catalog.tdl": `package shop.catalog
type Sku: string
target nix for shop.catalog { Sku => foreign("types.strMatching \"[A-Z]+\"") }
`})
	if len(resp.GetFiles()) != 1 || len(resp.GetDiagnostics()) > 0 {
		t.Fatalf("files = %d, diagnostics = %v", len(resp.GetFiles()), resp.GetDiagnostics())
	}
	out := string(resp.GetFiles()[0].GetContent())
	contains(t, out,
		"Port = lib.types.port;",
		"Page = lib.types.listOf;",
		"port = mkOption { type = Port; };",
		"id = mkOption { type = types.str; };",
		`sku = mkOption { type = types.strMatching "[A-Z]+"; };`,
	)
	got := evaluate(t, out, `[
  (eval m.Host { port = 80; id = "x"; sku = "AB"; ports = [ ]; })
  (ok m.Host { port = 70000; id = "x"; sku = "AB"; ports = [ ]; })
  (ok m.Host { port = 80; id = "x"; sku = "ab"; ports = [ ]; })
]`)
	if want := `["{\"id\":\"x\",\"port\":80,\"ports\":[],\"sku\":\"AB\"}",false,false]`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestForeignConstraintsWarn(t *testing.T) {
	resp, _ := gen(t, `package shop
type Port: int where { min(1) }
type Host { port: Port }
target nix for shop { Port => foreign("lib.types.port") }
`)
	warns(t, resp, [2]string{"lossy.constraint", "Port is foreign, so min(1) is not checked"})
	for _, d := range resp.GetDiagnostics() {
		if strings.Contains(d.GetMessage(), "not generated yet") {
			t.Errorf("stale warning: %s", d.GetMessage())
		}
	}
}
