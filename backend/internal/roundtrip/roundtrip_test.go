package roundtrip_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/backend/golang"
	"github.com/unstoppablemango/tdl/backend/graphql"
	"github.com/unstoppablemango/tdl/backend/haskell"
	"github.com/unstoppablemango/tdl/backend/internal/irtest"
	"github.com/unstoppablemango/tdl/backend/internal/roundtrip"
	"github.com/unstoppablemango/tdl/backend/jsonschema"
	"github.com/unstoppablemango/tdl/backend/likec4"
	"github.com/unstoppablemango/tdl/backend/nix"
	"github.com/unstoppablemango/tdl/backend/openapi"
	"github.com/unstoppablemango/tdl/backend/protobuf"
	"github.com/unstoppablemango/tdl/backend/salesforce"
	"github.com/unstoppablemango/tdl/backend/smithy"
	"github.com/unstoppablemango/tdl/backend/thrift"
	"github.com/unstoppablemango/tdl/backend/typescript"
	"github.com/unstoppablemango/tdl/backend/zod"
	"github.com/unstoppablemango/tdl/internal/analysis"
	"github.com/unstoppablemango/tdl/internal/gen/echo"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/internal/tooltest"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
)

const (
	corpus = "../../../testdata/roundtrip"
	smoke  = "../../../testdata/gen/smoke/source.tdl"
)

// targets is every backend the round-trip goal covers, which is every one
// but those exempt, with its normal form once it has a reader.
var targets = []roundtrip.Target{
	{Backend: golang.Backend{}, Normalize: golang.Normalize},
	{Backend: graphql.Backend{}, Normalize: graphql.Normalize},
	{Backend: haskell.Backend{}},
	{Backend: jsonschema.Backend{}},
	{Backend: likec4.Backend{}},
	{Backend: nix.Backend{}},
	{Backend: openapi.Backend{}},
	{Backend: protobuf.Backend{}, Normalize: protobuf.Normalize},
	{Backend: salesforce.Backend{}, Normalize: salesforce.Normalize},
	{Backend: smithy.Backend{}, Normalize: smithy.Normalize, Needs: func() error {
		_, err := smithy.CLI()
		return err
	}},
	{Backend: thrift.Backend{}, Normalize: thrift.Normalize},
	{Backend: typescript.Backend{}, Normalize: typescript.Normalize, Needs: func() error {
		_, _, err := typescript.Compiler()
		return err
	}},
	{Backend: zod.Backend{}},
}

// exempt is every shipped backend the round-trip goal leaves out: debug,
// which describes a model rather than generating one, and yolo, whose
// output is whatever a language model answers and which never imports.
var exempt = []string{"debug", "yolo"}

// TestCorpus runs every target's cases in testdata/roundtrip/<target>, and
// testdata/gen/smoke as a model-first case for each.
func TestCorpus(t *testing.T) {
	for _, target := range targets {
		name := target.Backend.Describe().Name
		t.Run(name, func(t *testing.T) {
			roundtrip.Run(t, target, filepath.Join(corpus, name), smoke)
		})
	}
}

// Every conformance case that imports nothing comes back from every target
// that imports, with annotations, the way smoke does. An import names a
// file a reverse backend is not given.
func TestConformanceComesBack(t *testing.T) {
	sources, err := filepath.Glob("../../../testdata/conformance/*/source.tdl")
	if err != nil {
		t.Fatal(err)
	}
	var standalone []string
	for _, path := range sources {
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), "pending")); err == nil {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.Parse(path, strings.NewReader(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		// A union or a function comes back once the targets read their
		// native forms.
		unread := false
		ast.Inspect(file, func(n ast.Node) bool {
			ref, ok := n.(*ast.TypeRef)
			unread = unread || ok && (ref.Union != nil || ref.Func != nil)
			return !unread
		})
		if len(file.Imports) == 0 && !unread {
			standalone = append(standalone, path)
		}
	}
	for _, target := range targets {
		if !target.Backend.Describe().Reverse {
			continue
		}
		t.Run(target.Backend.Describe().Name, func(t *testing.T) {
			for _, path := range standalone {
				t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) {
					roundtrip.Run(t, target, filepath.Join(t.TempDir(), "none"), path)
				})
			}
		})
	}
}

// Every target takes a model holding a union without an error. A target
// with no union of its own writes the enum the union lowers to, or warns
// that it cannot.
func TestUnionsGenerate(t *testing.T) {
	cases, err := filepath.Glob("../../../testdata/conformance/union*")
	if err != nil || len(cases) == 0 {
		t.Fatalf("no union cases: %v", err)
	}
	for _, target := range targets {
		desc := target.Backend.Describe()
		t.Run(desc.Name, func(t *testing.T) {
			for _, dir := range cases {
				t.Run(filepath.Base(dir), func(t *testing.T) {
					req, problems := analysis.Request(irtest.Conformance(t, dir), desc, desc.Name, "out")
					if len(problems) > 0 {
						t.Fatal(problems)
					}
					resp, err := target.Backend.Generate(context.Background(), req)
					if err != nil {
						t.Fatal(err)
					}
					for _, d := range resp.GetDiagnostics() {
						if d.GetSeverity() == plugin.Severity_SEVERITY_ERROR {
							t.Error(d.GetMessage())
						}
					}
				})
			}
		})
	}
}

// Generating reports output loss always and read-back loss only under a
// readback directive, for every target that imports. The source loses a
// fact in each kind for each: an entity or a mixin reads back as a value,
// and a uuid or a set is written as a wider type.
func TestLossKinds(t *testing.T) {
	const src = `package kinds

type Tag: Entity {
  id: uuid
  labels: {string}
}

mixin Stamped {
  at: instant
}

target TARGET for kinds {
  DIRECTIVE
}
`
	output := map[string][]string{
		"go":         {"lossy.primitive"},
		"graphql":    {"lossy.collection"},
		"protobuf":   {"lossy.collection", "lossy.primitive"},
		"salesforce": {"lossy.primitive"},
		"smithy":     {"lossy.primitive"},
		"thrift":     {"lossy.primitive"},
		"typescript": {"lossy.collection", "lossy.primitive"},
	}
	for _, target := range targets {
		desc := target.Backend.Describe()
		if !desc.Reverse {
			continue
		}
		t.Run(desc.Name, func(t *testing.T) {
			want, ok := output[desc.Name]
			if !ok {
				t.Fatalf("no output loss listed for %s", desc.Name)
			}
			for _, tt := range []struct {
				directive string
				readBack  bool
			}{
				{"out(\"gen\")", false},
				{"readback", true},
				{"annotate", false},
			} {
				t.Run(tt.directive, func(t *testing.T) {
					text := strings.NewReplacer("TARGET", desc.Name, "DIRECTIVE", tt.directive).Replace(src)
					model := lowerFile(t, "source.tdl", text)
					req, problems := analysis.Request(model, desc, desc.Name, "out")
					if len(problems) > 0 {
						t.Fatal(problems)
					}
					resp, err := target.Backend.Generate(context.Background(), req)
					if err != nil {
						t.Fatal(err)
					}
					codes := map[string]bool{}
					for _, d := range resp.GetDiagnostics() {
						codes[d.GetCode()] = true
					}
					for _, c := range want {
						if !codes[c] {
							t.Errorf("output loss %s not reported: %v", c, resp.GetDiagnostics())
						}
					}
					if codes["lossy.struct-kind"] != tt.readBack {
						t.Errorf("read-back loss lossy.struct-kind reported = %v, want %v", codes["lossy.struct-kind"], tt.readBack)
					}
				})
			}
		})
	}
}

// Every shipped backend is a target or exempt, and every corpus directory
// names a target.
func TestEveryTargetIsCovered(t *testing.T) {
	var names []string
	for _, target := range targets {
		names = append(names, target.Backend.Describe().Name)
	}

	plugins, err := filepath.Glob("../../../cmd/tdl-gen-*")
	if err != nil {
		t.Fatal(err)
	}
	var shipped []string
	for _, p := range plugins {
		if name := strings.TrimPrefix(filepath.Base(p), "tdl-gen-"); !slices.Contains(exempt, name) {
			shipped = append(shipped, name)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, shipped) {
		t.Errorf("targets %v, shipped %v", names, shipped)
	}

	dirs, err := os.ReadDir(corpus)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if d.IsDir() && !slices.Contains(names, d.Name()) {
			t.Errorf("testdata/roundtrip/%s names no target", d.Name())
		}
	}
}

// The harness runs both directions against the echo backend, which imports
// exactly what it generated and warns lossy.order on every import.
func TestHarness(t *testing.T) {
	const src = `package shop

/// An order.
type Order: Entity {
  id: string
  tags: {string}
}

target echo for shop {
  out("gen")
}
`
	dir := t.TempDir()
	write(t, filepath.Join(dir, "model", roundtrip.Source), src)

	// Schema first: the JSON echo writes for src, which imports to src.
	write(t, filepath.Join(dir, "schema", roundtrip.Expected), src)
	write(t, filepath.Join(dir, "schema", roundtrip.Golden), "lossy.order\n")
	model := lowerFile(t, filepath.Join(dir, "schema", roundtrip.Expected), src)
	data, err := protojson.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "schema", echo.File), string(data))

	roundtrip.Run(t, roundtrip.Target{Backend: echo.Backend{}, Normalize: normalizeModel},
		dir, filepath.Join(dir, "model", roundtrip.Source))
}

// normalizeModel is echo's normal form: the model without positions, in
// deterministic binary.
func normalizeModel(files []*plugin.File) ([]*plugin.File, error) {
	out := make([]*plugin.File, len(files))
	for i, f := range files {
		var m ir.Model
		if err := protojson.Unmarshal(f.GetContent(), &m); err != nil {
			return nil, err
		}
		data, err := proto.MarshalOptions{Deterministic: true}.Marshal(ir.WithoutPositions(&m))
		if err != nil {
			return nil, err
		}
		out[i] = &plugin.File{Path: f.GetPath(), Content: data}
	}
	return out, nil
}

func lowerFile(t *testing.T, path, src string) *ir.Model {
	t.Helper()
	file, err := parser.Parse(path, strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	model, diags := sema.Lower(file, sema.WithLoader(sema.FSLoader{}))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	return model
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestImportReadback holds every importer to reporting read-back loss, a
// fact the TDL keeps but regenerating spells differently, only when the
// request sets readback: each schema-first case warns a subset without it,
// and a file holding a respelling warns about it only with it.
func TestImportReadback(t *testing.T) {
	respellings := map[string]*plugin.File{
		"go":         {Path: "shop.go", Content: []byte("package shop\n\ntype Item struct {\n\tid string\n}\n")},
		"graphql":    {Path: "my-shop.graphql", Content: []byte("type Item {\n  id: String!\n}\n")},
		"protobuf":   {Path: "shop.proto", Content: []byte("syntax = \"proto3\";\n\npackage shop;\n\nenum Level {\n  LOW = 0;\n  HIGH = 1;\n}\n")},
		"smithy":     {Path: "shop.smithy", Content: []byte("$version: \"2\"\n\nnamespace shop\n\nunion Either {\n    Left: EitherLeft\n}\n\nstructure EitherLeft {\n    id: String\n}\n")},
		"thrift":     {Path: "shop.thrift", Content: []byte("namespace * shop\n\nstruct Item {\n  1: string id\n}\n\nunion Value {\n  1: Item TheItem\n}\n")},
		"typescript": {Path: "shop.ts", Content: []byte("interface Item {\n  id: string;\n}\n")},
		"salesforce": {Path: "objects/Item__c/fields/Done__c.field-meta.xml", Content: []byte("<CustomField><fullName>Done__c</fullName><defaultValue>false</defaultValue><label>Done</label><required>true</required><type>Checkbox</type></CustomField>")},
	}
	// beside holds the files a respelling needs to be read at all.
	beside := map[string][]*plugin.File{
		"salesforce": {{Path: "objects/Item__c/Item__c.object-meta.xml", Content: []byte("<CustomObject><deploymentStatus>Deployed</deploymentStatus><label>Item</label><nameField><displayFormat>Item-{0000}</displayFormat><label>Item Number</label><type>AutoNumber</type></nameField><pluralLabel>Items</pluralLabel><sharingModel>ReadWrite</sharingModel></CustomObject>")}},
	}
	for _, target := range targets {
		desc := target.Backend.Describe()
		importer, ok := target.Backend.(plugin.Importer)
		if !desc.Reverse || !ok {
			continue
		}
		t.Run(desc.Name, func(t *testing.T) {
			if target.Needs != nil {
				tooltest.Need(t, target.Needs())
			}
			cases, err := filepath.Glob(filepath.Join(corpus, desc.Name, "*", roundtrip.Expected))
			if err != nil {
				t.Fatal(err)
			}
			for _, expected := range cases {
				files := caseFiles(t, filepath.Dir(expected))
				plain := importDiags(t, importer, desc.Name, files, false)
				full := importDiags(t, importer, desc.Name, files, true)
				for _, d := range plain {
					if !slices.ContainsFunc(full, func(f *plugin.Diagnostic) bool { return proto.Equal(d, f) }) {
						t.Errorf("%s: %q warns only without readback", expected, d.GetMessage())
					}
				}
			}

			file, ok := respellings[desc.Name]
			if !ok {
				t.Fatalf("no respelling listed for %s", desc.Name)
			}
			files := append(slices.Clone(beside[desc.Name]), file)
			if plain, full := importDiags(t, importer, desc.Name, files, false), importDiags(t, importer, desc.Name, files, true); len(plain) != 0 || len(full) == 0 {
				t.Errorf("%s warns %v without readback and %v with it; want only with it", file.GetPath(), plain, full)
			}
		})
	}
}

func caseFiles(t *testing.T, dir string) []*plugin.File {
	t.Helper()
	var files []*plugin.File
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil || rel == roundtrip.Expected || rel == roundtrip.Golden {
			return err
		}
		data, err := os.ReadFile(path)
		files = append(files, &plugin.File{Path: filepath.ToSlash(rel), Content: data})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func importDiags(t *testing.T, importer plugin.Importer, name string, files []*plugin.File, readback bool) []*plugin.Diagnostic {
	t.Helper()
	resp, err := importer.Import(context.Background(), &plugin.ImportRequest{Target: name, Files: files, Readback: readback})
	if err != nil {
		t.Fatalf("importing %s: %v", name, err)
	}
	return resp.GetDiagnostics()
}
