package gen_test

import (
	"bytes"
	"context"
	"encoding/xml"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bufbuild/protocompile"
	thriftparser "github.com/cloudwego/thriftgo/parser"
	"github.com/cloudwego/thriftgo/semantic"
	sjs "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/vektah/gqlparser/v2"
	gqlast "github.com/vektah/gqlparser/v2/ast"
	"go.yaml.in/yaml/v3"
	"google.golang.org/protobuf/proto"

	"github.com/unstoppablemango/tdl/backend/debug"
	"github.com/unstoppablemango/tdl/backend/golang"
	"github.com/unstoppablemango/tdl/backend/graphql"
	"github.com/unstoppablemango/tdl/backend/haskell"
	"github.com/unstoppablemango/tdl/backend/java"
	"github.com/unstoppablemango/tdl/backend/jsonschema"
	"github.com/unstoppablemango/tdl/backend/likec4"
	"github.com/unstoppablemango/tdl/backend/nix"
	"github.com/unstoppablemango/tdl/backend/openapi"
	"github.com/unstoppablemango/tdl/backend/protobuf"
	"github.com/unstoppablemango/tdl/backend/salesforce"
	"github.com/unstoppablemango/tdl/backend/smithy"
	"github.com/unstoppablemango/tdl/backend/thrift"
	"github.com/unstoppablemango/tdl/backend/typescript"
	"github.com/unstoppablemango/tdl/backend/yolo"
	"github.com/unstoppablemango/tdl/backend/zod"
	"github.com/unstoppablemango/tdl/internal/analysis"
	"github.com/unstoppablemango/tdl/internal/gen"
	"github.com/unstoppablemango/tdl/internal/schematest"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/ir"
	tdlparser "github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
)

// shipped is every backend tdl compiles in, and every Go backend served
// only as a plugin, with the smallest model each one generates a file
// from. [TestEveryBuiltinHasARow] fails until a backend added to the
// registry has a row here.
var shipped = []struct {
	backend plugin.Backend
	model   func() *ir.Model

	// packaged is whether nix/cmd.nix ships the backend as tdl-gen-<name>.
	packaged bool

	// pluginOnly is a backend tdl does not compile in, served only as
	// tdl-gen-<name>.
	pluginOnly bool

	// setup prepares the environment both hosts run the backend in.
	setup func(t *testing.T)

	// valid checks that a file is something the target language accepts.
	valid func(t *testing.T, f *plugin.File)

	// reverse is the source a backend that imports reads in
	// [TestImportHostsAgree]. It is nil for one that only generates.
	reverse func() []*plugin.File

	// needs reports what the reverse needs that the machine may lack; the
	// import test skips when it returns an error.
	needs func() error
}{
	{backend: debug.Backend{}, model: sampleModel, packaged: true},
	{backend: golang.Backend{}, model: goModel, packaged: true, valid: parseGo, reverse: goSource},
	{backend: graphql.Backend{}, model: orderModel, packaged: true, valid: loadGraphQL, reverse: graphqlSource},
	{backend: haskell.Backend{}, model: orderModel, packaged: true},
	{backend: java.Backend{}, model: orderModel, packaged: true},
	{backend: jsonschema.Backend{}, model: orderModel, packaged: true, valid: compileJSONSchema},
	{backend: likec4.Backend{}, model: orderModel, packaged: true},
	{backend: nix.Backend{}, model: orderModel, packaged: true},
	{backend: openapi.Backend{}, model: orderModel, packaged: true, valid: parseYAML},
	{backend: protobuf.Backend{}, model: orderModel, packaged: true, valid: compileProto, reverse: protoSource},
	{backend: salesforce.Backend{}, model: orderModel, packaged: true, valid: parseXML, reverse: salesforceSource},
	{backend: smithy.Backend{}, model: orderModel, packaged: true, reverse: smithySource, needs: smithyCLI},
	{backend: thrift.Backend{}, model: orderModel, packaged: true, valid: checkThrift, reverse: thriftSource},
	{backend: typescript.Backend{}, model: orderModel, packaged: true, reverse: typescriptSource, needs: typescriptCompiler},
	{backend: zod.Backend{}, model: orderModel, packaged: true},
	{backend: yolo.Backend{}, model: yoloModel, packaged: true, pluginOnly: true, setup: replayYolo},
}

// yoloCase is the recorded conversation the yolo rows replay.
const yoloCase = "../../testdata/yolo/order"

// yoloModel is the model yoloCase recorded a conversation about.
func yoloModel() *ir.Model {
	path := filepath.Join(yoloCase, "source.tdl")
	src, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	file, err := tdlparser.Parse("source.tdl", bytes.NewReader(src))
	if err != nil {
		panic(err)
	}
	m, diags := sema.Lower(file)
	if len(diags) > 0 {
		panic(diags.Error())
	}
	return m
}

// replayYolo has both hosts replay yoloCase rather than call a provider.
func replayYolo(t *testing.T) {
	dir, err := filepath.Abs(yoloCase)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(yolo.ReplayEnv, dir)
}

// protoSource is a schema for the protobuf reverse to read.
func protoSource() []*plugin.File {
	return []*plugin.File{{Path: "shop/shop.proto", Content: []byte(`syntax = "proto3";

package shop;

// An order.
message Order {
  string id = 1;
  repeated string tags = 2;
}
`)}}
}

// graphqlSource is a schema for the graphql reverse to read.
func graphqlSource() []*plugin.File {
	return []*plugin.File{{Path: "shop.graphql", Content: []byte(`"""
An order.
"""
type Order {
  id: String!
  tags: [String!]!
}
`)}}
}

// salesforceSource is an object and a field for the salesforce reverse to
// read.
func salesforceSource() []*plugin.File {
	return []*plugin.File{
		{Path: "objects/Order__c/Order__c.object-meta.xml", Content: []byte(`<CustomObject xmlns="http://soap.sforce.com/2006/04/metadata">
    <deploymentStatus>Deployed</deploymentStatus>
    <description>An order.</description>
    <label>Order</label>
    <nameField>
        <displayFormat>Order-{0000}</displayFormat>
        <label>Order Number</label>
        <type>AutoNumber</type>
    </nameField>
    <pluralLabel>Orders</pluralLabel>
    <sharingModel>ReadWrite</sharingModel>
</CustomObject>
`)},
		{Path: "objects/Order__c/fields/Code__c.field-meta.xml", Content: []byte(`<CustomField xmlns="http://soap.sforce.com/2006/04/metadata">
    <fullName>Code__c</fullName>
    <label>Code</label>
    <length>255</length>
    <required>true</required>
    <type>Text</type>
</CustomField>
`)},
	}
}

// goSource is a package for the go reverse to read.
func goSource() []*plugin.File {
	return []*plugin.File{{Path: "order.go", Content: []byte(`package shop

// An order.
type Order struct {
	Id   string
	Tags []string
}
`)}}
}

// thriftSource is a schema for the thrift reverse to read.
func thriftSource() []*plugin.File {
	return []*plugin.File{{Path: "shop.thrift", Content: []byte(`namespace * shop

/** An order. */
struct Order {
  1: string id
  2: list<string> tags
}
`)}}
}

// smithySource is a model for the smithy reverse to read.
func smithySource() []*plugin.File {
	return []*plugin.File{{Path: "shop.smithy", Content: []byte(`$version: "2"

namespace shop

/// An order.
structure Order {
    @required
    id: String
    @required
    tags: StringList
}

list StringList {
    member: String
}
`)}}
}

// smithyCLI reports whether the Smithy CLI the smithy reverse runs is
// installed.
func smithyCLI() error {
	_, err := smithy.CLI()
	return err
}

// typescriptSource is a file for the typescript reverse to read.
func typescriptSource() []*plugin.File {
	return []*plugin.File{{Path: "shop.ts", Content: []byte(`/** An order. */
export interface Order {
  id: string;
  tags: string[];
}
`)}}
}

// typescriptCompiler reports whether node and the TypeScript compiler the
// typescript reverse runs are installed.
func typescriptCompiler() error {
	_, _, err := typescript.Compiler()
	return err
}

// A compiled-in backend and the same backend as a subprocess produce the
// same bytes.
func TestHostsAgree(t *testing.T) {
	onPath(t, pluginDir(t))

	for _, row := range shipped {
		name := row.backend.Describe().Name
		t.Run(name, func(t *testing.T) {
			if row.setup != nil {
				row.setup(t)
			}
			sub, err := gen.Find(name)
			if err != nil {
				t.Fatalf("find: %v", err)
			}

			req, _ := analysis.Request(row.model(), row.backend.Describe(), name, "out")
			inProcess, err := row.backend.Generate(context.Background(), req)
			if err != nil {
				t.Fatalf("in process: %v", err)
			}
			viaPipe, err := sub.Generate(context.Background(), req)
			if err != nil {
				t.Fatalf("subprocess: %v", err)
			}

			if len(inProcess.GetFiles()) == 0 {
				t.Fatalf("the model generated nothing to compare: %+v", inProcess.GetDiagnostics())
			}
			if len(inProcess.GetFiles()) != len(viaPipe.GetFiles()) {
				t.Fatalf("file counts differ: %d and %d", len(inProcess.GetFiles()), len(viaPipe.GetFiles()))
			}
			for i, a := range inProcess.GetFiles() {
				b := viaPipe.GetFiles()[i]
				if a.GetPath() != b.GetPath() {
					t.Errorf("path %d: %q and %q", i, a.GetPath(), b.GetPath())
				}
				if string(a.GetContent()) != string(b.GetContent()) {
					t.Errorf("content of %s differs between hosts", a.GetPath())
				}
				if row.valid != nil {
					row.valid(t, a)
				}
			}
		})
	}
}

// A description survives the wire.
func TestDescribeOverTheWire(t *testing.T) {
	onPath(t, pluginDir(t))

	for _, row := range shipped {
		want := row.backend.Describe()
		t.Run(want.Name, func(t *testing.T) {
			sub, err := gen.Find(want.Name)
			if err != nil {
				t.Fatalf("find: %v", err)
			}

			got := sub.Describe()
			if got.Name != want.Name || got.Version != want.Version {
				t.Errorf("got %s %s, want %s %s", got.Name, got.Version, want.Name, want.Version)
			}
			if len(got.Directives) != len(want.Directives) {
				t.Fatalf("directives: %d over the wire, %d in process", len(got.Directives), len(want.Directives))
			}
			for i := range want.Directives {
				if !proto.Equal(got.Directives[i], want.Directives[i]) {
					t.Errorf("directive %d: %v over the wire, %v in process", i, got.Directives[i], want.Directives[i])
				}
			}
		})
	}
}

// A compiled-in backend resolves without anything on PATH.
func TestBuiltinsResolveWithoutPath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	for _, row := range shipped {
		if row.pluginOnly {
			continue
		}
		name := row.backend.Describe().Name
		b, err := gen.Resolve(name)
		if err != nil {
			t.Errorf("resolve %s: %v", name, err)
			continue
		}
		if b.Describe().Name != name {
			t.Errorf("resolved %q for %q", b.Describe().Name, name)
		}
	}
}

func TestEveryBuiltinHasARow(t *testing.T) {
	var names []string
	for _, row := range shipped {
		if !row.pluginOnly {
			names = append(names, row.backend.Describe().Name)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, gen.BuiltinNames()) {
		t.Errorf("rows %v, registry %v", names, gen.BuiltinNames())
	}
}

// foreignPlugins are the backends this repository writes in another
// language, which nix/cmd.nix links into its bin beside the Go binaries.
var foreignPlugins = []string{"csharp", "mermaid"}

// Every packaged backend is listed in nix/cmd.nix's subPackages, and every
// foreign plugin is linked into its bin.
func TestPackagedBackendsShip(t *testing.T) {
	src, err := os.ReadFile("../../nix/cmd.nix")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range shipped {
		if !row.packaged {
			continue
		}
		pkg := `"cmd/` + gen.CommandPrefix + row.backend.Describe().Name + `"`
		if !strings.Contains(string(src), pkg) {
			t.Errorf("nix/cmd.nix does not list %s in subPackages", pkg)
		}
	}
	for _, name := range foreignPlugins {
		link := "$out/bin/" + gen.CommandPrefix + name + "\n"
		if !strings.Contains(string(src), link) {
			t.Errorf("nix/cmd.nix does not link %s", strings.TrimSuffix(link, "\n"))
		}
	}
}

// orderModel is a model with one keyed entity.
func orderModel() *ir.Model {
	return &ir.Model{
		Package: "shop",
		Decls: []*ir.Decl{
			{
				Meta: &ir.Meta{Name: "string", Position: &ir.Position{Filename: "/nix/store/x/std.tdl"}},
				Node: &ir.Decl_Primitive{Primitive: &ir.Primitive{}},
			},
			{
				Meta: &ir.Meta{Name: "Order", Position: &ir.Position{Filename: "shop.tdl"}},
				Directives: []*ir.Directive{{
					Name:   "key",
					Target: golang.Name,
					Args:   []*ir.Literal{{Kind: ir.LiteralKind_LITERAL_KIND_NAME, Text: "id"}},
				}},
				Node: &ir.Decl_Structure{Structure: &ir.Struct{
					Kind: ir.StructKind_STRUCT_KIND_ENTITY,
					Fields: []*ir.Field{{
						Meta: &ir.Meta{Name: "id"},
						Type: &ir.ID{Index: 0, Name: "string"},
					}},
				}},
			},
		},
		Types: []*ir.Type{{
			Ctor:  &ir.ID{Index: 0, Name: "string"},
			Wrote: ir.SyntacticForm_SYNTACTIC_FORM_NAMED,
		}},
	}
}

// goModel is [orderModel] with a generic struct, a constraint, and a
// foreign mapping, which only the Go backend generates.
func goModel() *ir.Model {
	m := orderModel()
	m.Decls[1].GetStructure().Fields[0].Constraints = []*ir.Constraint{{
		Name: "matches",
		Args: []*ir.Literal{{Kind: ir.LiteralKind_LITERAL_KIND_REGEX, Text: "^[a-z0-9-]+$"}},
	}}
	m.Decls = append(m.Decls, &ir.Decl{
		Meta: &ir.Meta{Name: "Box", Position: &ir.Position{Filename: "shop.tdl"}},
		Node: &ir.Decl_Structure{Structure: &ir.Struct{
			Params: []*ir.Param{{Name: "T"}},
			Fields: []*ir.Field{{
				Meta: &ir.Meta{Name: "value"},
				Type: &ir.ID{Index: 1, Name: "T"},
			}},
		}},
	})
	m.Types = append(m.Types, &ir.Type{Param: &ir.ParamRef{Name: "T"}})

	m.Decls = append(m.Decls, &ir.Decl{
		Meta: &ir.Meta{Name: "Money", Position: &ir.Position{Filename: "shop.tdl"}},
		Directives: []*ir.Directive{{
			Name:   "foreign",
			Target: golang.Name,
			Args:   []*ir.Literal{irText("math/big"), irText("Int")},
		}},
		Node: &ir.Decl_Newtype{Newtype: &ir.Newtype{Base: &ir.ID{Index: 0, Name: "string"}}},
	})
	m.Types = append(m.Types, &ir.Type{
		Ctor:  &ir.ID{Index: 3, Name: "Money"},
		Wrote: ir.SyntacticForm_SYNTACTIC_FORM_NAMED,
	})
	m.Decls[1].GetStructure().Fields = append(m.Decls[1].GetStructure().Fields, &ir.Field{
		Meta: &ir.Meta{Name: "total"},
		Type: &ir.ID{Index: 2, Name: "Money"},
	})
	return m
}

func parseGo(t *testing.T, f *plugin.File) {
	t.Helper()
	if _, err := parser.ParseFile(token.NewFileSet(), f.GetPath(), f.GetContent(), parser.AllErrors); err != nil {
		t.Errorf("%s is not parseable Go: %v\n%s", f.GetPath(), err, f.GetContent())
	}
}

func compileProto(t *testing.T, f *plugin.File) {
	t.Helper()
	c := protocompile.Compiler{Resolver: protocompile.WithStandardImports(&protocompile.SourceResolver{
		Accessor: protocompile.SourceAccessorFromMap(map[string]string{f.GetPath(): string(f.GetContent())}),
	})}
	if _, err := c.Compile(context.Background(), f.GetPath()); err != nil {
		t.Errorf("%s does not compile: %v\n%s", f.GetPath(), err, f.GetContent())
	}
}

func irText(s string) *ir.Literal {
	return &ir.Literal{Kind: ir.LiteralKind_LITERAL_KIND_STRING, Text: s}
}

func checkThrift(t *testing.T, f *plugin.File) {
	t.Helper()
	ast, err := thriftparser.ParseString(f.GetPath(), string(f.GetContent()))
	if err == nil {
		err = semantic.ResolveSymbols(ast)
	}
	if err != nil {
		t.Errorf("%s is not valid Thrift: %v\n%s", f.GetPath(), err, f.GetContent())
	}
}

// parseXML checks that Salesforce metadata is well formed; Apex is not
// checked.
func parseXML(t *testing.T, f *plugin.File) {
	t.Helper()
	if !strings.HasSuffix(f.GetPath(), ".xml") {
		return
	}
	d := xml.NewDecoder(bytes.NewReader(f.GetContent()))
	for {
		if _, err := d.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Errorf("%s is not well formed: %v\n%s", f.GetPath(), err, f.GetContent())
			return
		}
	}
}

func loadGraphQL(t *testing.T, f *plugin.File) {
	t.Helper()
	if _, err := gqlparser.LoadSchema(&gqlast.Source{Name: f.GetPath(), Input: string(f.GetContent())}); err != nil {
		t.Errorf("%s does not load: %v\n%s", f.GetPath(), err, f.GetContent())
	}
}

func compileJSONSchema(t *testing.T, f *plugin.File) {
	t.Helper()
	doc, err := sjs.UnmarshalJSON(bytes.NewReader(f.GetContent()))
	if err != nil {
		t.Errorf("%s is not JSON: %v\n%s", f.GetPath(), err, f.GetContent())
		return
	}
	c := sjs.NewCompiler()
	c.UseRegexpEngine(schematest.Engine)
	loc := "file:///" + f.GetPath()
	if err := c.AddResource(loc, doc); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Compile(loc); err != nil {
		t.Errorf("%s does not compile: %v\n%s", f.GetPath(), err, f.GetContent())
	}
}

// parseYAML checks an OpenAPI document is YAML; backend/openapi's tests
// validate it against the OpenAPI schema.
func parseYAML(t *testing.T, f *plugin.File) {
	t.Helper()
	var v any
	if err := yaml.Unmarshal(f.GetContent(), &v); err != nil {
		t.Errorf("%s is not YAML: %v\n%s", f.GetPath(), err, f.GetContent())
	}
}
