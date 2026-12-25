package apex_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/backend/internal/irtest"
	"github.com/unstoppablemango/tdl/backend/salesforce"
	"github.com/unstoppablemango/tdl/backend/salesforce/internal/apex"
	"github.com/unstoppablemango/tdl/plugin"
)

// Every class generating writes for the conformance corpus and the smoke
// model parses.
func TestParsesGeneratedClasses(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "testdata")
	dirs, _ := filepath.Glob(filepath.Join(root, "conformance", "*"))
	dirs = append(dirs, filepath.Join(root, "gen", "smoke"))
	n := 0
	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(dir, "pending")); err == nil {
			continue
		}
		model := irtest.Conformance(t, dir)
		resp, err := salesforce.Backend{}.Generate(context.Background(), &plugin.Request{Target: salesforce.Name, Model: model})
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		for _, f := range resp.GetFiles() {
			if !strings.HasSuffix(f.GetPath(), ".cls") {
				continue
			}
			n++
			if _, err := apex.Parse(string(f.GetContent())); err != nil {
				t.Errorf("%s: %s: %v\n%s", filepath.Base(dir), f.GetPath(), err, f.GetContent())
			}
		}
	}
	if n == 0 {
		t.Fatal("no classes generated")
	}
	t.Logf("%d classes parse", n)
}

// Keywords are read without case, and the grammar's actions report what
// the platform refuses, on the line it is on.
func TestParse(t *testing.T) {
	method := func(body string) string {
		return "PUBLIC Class A {\n    void f() {\n        " + body + "\n    }\n}\n"
	}
	for _, c := range []struct{ src, err string }{
		{method("List<A__c> a = [SELECT Id FROM A__c SET OPTIONS :o];"), ""},
		{method("List<A__c> a = [SELECT Id FROM A__c SET OPTIONS (HONOR_EMPTY_STRINGS = true)];"), "3:"},
		{method(`String s = '\q';`), "3:"},
		{"public class A {\n    public String;\n}\n", "2:"},
	} {
		_, err := apex.Parse(c.src)
		if c.err == "" && err != nil || c.err != "" && (err == nil || !strings.HasPrefix(err.Error(), c.err)) {
			t.Errorf("%s: got %v, want %q", c.src, err, c.err)
		}
	}
}
