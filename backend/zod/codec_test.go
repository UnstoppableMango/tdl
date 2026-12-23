package zod_test

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	sjs "github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/unstoppablemango/tdl/backend/internal/irtest"
	"github.com/unstoppablemango/tdl/backend/jsonschema"
	"github.com/unstoppablemango/tdl/backend/typescript"
	"github.com/unstoppablemango/tdl/backend/zod"
	"github.com/unstoppablemango/tdl/internal/schematest"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// smokeValues is a JSON value of every smoke declaration with a schema,
// each written as encoding writes it, so decoding and encoding it again
// gives back equal JSON: an instant in UTC with milliseconds, and a
// fielded enum's variant written as the union.
var smokeValues = map[string]string{
	"Email":      `"a@example.com"`,
	"WorkEmail":  `"a@example.com"`,
	"Sku":        `"A-1"`,
	"Skus":       `["A-1","B-2"]`,
	"Timestamps": `{"createdAt":"2026-10-22T13:12:46.000Z","updatedAt":"2026-10-22T13:12:46.123Z"}`,
	"Order": `{"id":"123e4567-e89b-12d3-a456-426614174000","createdAt":"2026-10-22T13:12:46.000Z",` +
		`"updatedAt":"2026-10-22T13:12:46.123Z","items":[{"sku":"A-1","quantity":2}],"tags":["a","b"],` +
		`"note":"leave at door","shipOn":null,"took":"PT1H","receipt":"aGVsbG8=","paid":true,` +
		`"contact":"a@example.com","skus":["A-1"],"payment":{"kind":"Card","last4":"4242"},"status":"Placed","fax":""}`,
	"LineItem":    `{"sku":"A-1","quantity":1}`,
	"Status":      `"Draft"`,
	"Payment":     `{"kind":"Cash"}`,
	"Totals":      `{"byCurrency":{"USD":"12.50","EUR":"-3"}}`,
	"Counts":      `{"byStatus":{"Draft":1,"Placed":0}}`,
	"Sparse":      `{"values":[1,null,3]}`,
	"Parcel":      `{"carrier":"ups","priority":2,"dims":[1,2.5,3],"stage":"Draft"}`,
	"LegacyOrder": `{"id":"o-1"}`,
}

// exportedTypes finds each type a module exports.
var exportedTypes = regexp.MustCompile(`(?m)^export type (\w+) =`)

// withCodec adds the codec directive to the model's zod target block.
func withCodec(m *ir.Model) *ir.Model {
	for _, block := range m.GetTargets() {
		if block.GetMeta().GetName() == zod.Name {
			block.Directives = append(block.Directives, &ir.Directive{Name: "codec", Target: zod.Name})
		}
	}
	return m
}

// codecHarness declares, for a codec test's script, roundTrips, which
// holds encoding a decoded value to the JSON decoded, compared with keys
// sorted, and refuses, which holds decoding to refusing the JSON.
const codecHarness = `declare const process: { exit(code: number): never };
type Codec = {
  decode(v: unknown): unknown;
  safeDecode(v: unknown): { success: boolean };
  encode(v: never): unknown;
};
const failures: string[] = [];
const sorted = (v: unknown): unknown =>
  Array.isArray(v) ? v.map(sorted)
  : v !== null && typeof v === "object"
    ? Object.fromEntries(Object.keys(v).sort().map((k) => [k, sorted((v as Record<string, unknown>)[k])]))
    : v;
export function roundTrips(what: string, c: Codec, json: string, check?: (decoded: any) => boolean): void {
  try {
    const decoded = c.decode(JSON.parse(json));
    if (check && !check(decoded)) failures.push("decodes " + what + " to the wrong value");
    const back = JSON.stringify(sorted(c.encode(decoded as never)));
    if (back !== JSON.stringify(sorted(JSON.parse(json)))) failures.push("encodes " + what + " as " + back);
  } catch (e) {
    failures.push(what + ": " + e);
  }
}
export function refusesDecode(what: string, c: Codec, json: string): void {
  if (c.safeDecode(JSON.parse(json)).success) failures.push("decodes " + what + ": " + json);
}
export function doneDecoding(): void {
  if (failures.length > 0) {
    console.log(failures.join("\n"));
    process.exit(1);
  }
}
`

// codecScript is a parse test's files with the codec harness.
func codecScript(t *testing.T, script string, resps ...*plugin.Response) {
	t.Helper()
	files := responseFiles(resps...)
	files["codecs.ts"] = codecHarness
	parseFiles(t, files, `import { roundTrips, refusesDecode, doneDecoding } from "./codecs.js";
`+script+"\ndoneDecoding();\n")
}

// Under codec an instant decodes to a Date, refusing a fraction finer
// than a millisecond, bytes to a Uint8Array, and a newtype's brand is on
// the decoded value; a map keyed by an instant keeps the key's string.
func TestCodecScalars(t *testing.T) {
	resp, src := gen(t, `package shop

type Stamp: instant

type Upload {
  at: instant
  data: bytes
  stamp: Stamp?
  byInstant: {instant -> bytes}
}

target zod for shop {
  codec
}
`)
	quiet(t, resp)
	contains(t, src, `at: instant,`, `data: bytes,`, `export const Stamp = instant.brand<"shop.Stamp">();`,
		`byInstant: map(z.record(instant.in, bytes)),`)
	typecheck(t, map[string]string{"use.ts": `import type { Upload, Stamp } from "./shop.zod.js";
declare const u: Upload;
const at: Date = u.at;
const data: Uint8Array = u.data;
const s: Stamp | undefined = u.stamp;
const d: Date | undefined = s;
const raw: Uint8Array | undefined = u.byInstant.get("2026-10-22T13:12:46.000Z");
export { at, data, d, raw };
`}, resp)
	rejects(t, `import { Upload } from "./shop.zod.js";
const plain: Date = new Date();
export const u: Upload = { at: plain, data: new Uint8Array(), stamp: plain, byInstant: new Map() };
`, resp)
	codecScript(t, `import * as m from "./shop.zod.js";

const upload = { at: "2026-10-22T13:12:46.120Z", data: "aGVsbG8=", stamp: "2026-10-22T13:12:46.000Z", byInstant: { "2026-10-22T13:12:46Z": "aGk=" } };
const json = (o: object) => JSON.stringify(o);
roundTrips("Upload", m.Upload, json(upload), (u) =>
  u.at instanceof Date && u.at.getUTCMilliseconds() === 120 && new TextDecoder().decode(u.data) === "hello" && u.stamp instanceof Date);
refusesDecode("an instant with microseconds", m.Upload, json({ ...upload, at: "2026-10-22T13:12:46.123456Z" }));
refusesDecode("an instant with microseconds and an offset", m.Upload, json({ ...upload, at: "2026-10-22T13:12:46.1234+02:00" }));
refusesDecode("bad bytes", m.Upload, json({ ...upload, data: "%%%" }));
`, resp)
}

// Under codec a default is decoded too, and an instant finer than a
// millisecond, which the codec would refuse, warns and is dropped.
func TestCodecDefaults(t *testing.T) {
	resp, src := gen(t, `package shop

type Defaults {
  at: instant = "2026-10-22T13:12:46Z"
  fine: instant = "2026-10-22T13:12:46.1234Z"
  raw: bytes = "aGk="
  tags: {string} = ["a", "b"]
}

target zod for shop {
  codec
}
`)
	if !warned(resp, "lossy.default", "Defaults.fine", "millisecond") {
		t.Errorf("diagnostics = %v", resp.GetDiagnostics())
	}
	contains(t, src, `at: instant.prefault("2026-10-22T13:12:46Z"),`, `fine: instant,`, `tags: set(z.array(z.string())).prefault(["a", "b"]),`)
	codecScript(t, `import * as m from "./shop.zod.js";

const d = m.Defaults.decode({ fine: "2026-10-22T13:12:46.123Z" });
if (!(d.at instanceof Date && d.raw instanceof Uint8Array && d.tags instanceof Set && d.tags.has("b"))) {
  throw new Error("decodes the defaults to " + JSON.stringify(d));
}
`, resp)
}

// Under codec, a value of every smoke declaration that the jsonschema
// backend's schema accepts decodes into the richer types and encodes back
// to equal JSON, and decoding refuses a duplicate in a set and an instant
// finer than a millisecond.
func TestCodecSmoke(t *testing.T) {
	m := irtest.Conformance(t, smoke)
	doc := smokeSchema(t, m)
	resp := generate(t, zod.Backend{}, zod.Name, withCodec(m))
	quiet(t, resp)
	src := string(resp.GetFiles()[0].GetContent())
	contains(t, src, `createdAt: instant,`, `receipt: bytes,`, `tags: set(z.array(z.string())),`,
		`byCurrency: map(z.record(z.string(), decimal)),`, `byStatus: map(z.partialRecord(Status, z.int())),`)

	declared := map[string]bool{}
	for _, n := range exportedTypes.FindAllStringSubmatch(src, -1) {
		declared[n[1]] = true
	}
	var b strings.Builder
	b.WriteString("import * as m from \"./smoke.zod.js\";\n")
	for _, name := range slices.Sorted(maps.Keys(smokeValues)) {
		if !declared[name] {
			t.Errorf("the module declares no %s", name)
		}
		if err := doc.schema(name).Validate(doc.value(smokeValues[name])); err != nil {
			t.Errorf("jsonschema refuses %s: %v", name, err)
		}
		fmt.Fprintf(&b, "roundTrips(%q, m.%s, %s);\n", name, name, strconv.Quote(smokeValues[name]))
	}
	for name := range declared {
		if _, ok := smokeValues[name]; !ok && !strings.HasPrefix(name, "Payment") && name != "LineItemQuantity" {
			t.Errorf("no smoke value for %s", name)
		}
	}
	b.WriteString(`roundTrips("Order's richer types", m.Order, ` + strconv.Quote(smokeValues["Order"]) + `, (o) =>
  o.createdAt instanceof Date && o.createdAt.getTime() === Date.UTC(2026, 9, 22, 13, 12, 46) &&
  o.receipt instanceof Uint8Array && new TextDecoder().decode(o.receipt) === "hello" &&
  o.tags instanceof Set && o.tags.has("b"));
roundTrips("Totals' map", m.Totals, ` + strconv.Quote(smokeValues["Totals"]) + `, (t) => t.byCurrency instanceof Map && t.byCurrency.get("USD") === "12.50");
const order = JSON.parse(` + strconv.Quote(smokeValues["Order"]) + `);
const json = (o: object) => JSON.stringify(o);
refusesDecode("a duplicate tag", m.Order, json({ ...order, tags: ["a", "a"] }));
refusesDecode("an instant with microseconds", m.Order, json({ ...order, createdAt: "2026-10-22T13:12:46.123456Z" }));
refusesDecode("an instant with microseconds and an offset", m.Timestamps, json({ createdAt: "2026-10-22T13:12:46.123456+02:00", updatedAt: "2026-10-22T13:12:46Z" }));
refusesDecode("bad bytes", m.Order, json({ ...order, receipt: "%%%" }));
`)
	codecScript(t, b.String(), resp)
}

// smokeSchema is the jsonschema backend's document for the smoke model.
func smokeSchema(t *testing.T, m *ir.Model) *schemaDoc {
	t.Helper()
	resp := generate(t, jsonschema.Backend{}, jsonschema.Name, m)
	if len(resp.GetFiles()) != 1 {
		t.Fatalf("jsonschema files = %v, diagnostics = %v", resp.GetFiles(), resp.GetDiagnostics())
	}
	v, err := sjs.UnmarshalJSON(strings.NewReader(string(resp.GetFiles()[0].GetContent())))
	if err != nil {
		t.Fatal(err)
	}
	c := sjs.NewCompiler()
	c.UseRegexpEngine(schematest.Engine)
	c.AssertFormat()
	if err := c.AddResource(schemaLoc, v); err != nil {
		t.Fatal(err)
	}
	return &schemaDoc{t: t, c: c}
}

const schemaLoc = "file:///smoke.schema.json"

type schemaDoc struct {
	t *testing.T
	c *sjs.Compiler
}

func (d *schemaDoc) schema(def string) *sjs.Schema {
	d.t.Helper()
	s, err := d.c.Compile(schemaLoc + "#/$defs/" + def)
	if err != nil {
		d.t.Fatalf("compile %s: %v", def, err)
	}
	return s
}

func (d *schemaDoc) value(in string) any {
	d.t.Helper()
	v, err := sjs.UnmarshalJSON(strings.NewReader(in))
	if err != nil {
		d.t.Fatal(err)
	}
	return v
}

// Under codec, the type each schema parses, z.input, is the type the
// typescript backend writes.
func TestCodecAgreesWithTypeScript(t *testing.T) {
	m := irtest.Conformance(t, smoke)
	tsResp := generate(t, typescript.Backend{}, typescript.Name, m)
	z := generate(t, zod.Backend{}, zod.Name, withCodec(m))
	declared := string(tsResp.GetFiles()[0].GetContent())
	var b strings.Builder
	b.WriteString(`import type * as z from "zod";
import type * as T from "./smoke.js";
import type * as Z from "./smoke.zod.js";

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false;
`)
	for _, n := range exportedTypes.FindAllStringSubmatch(string(z.GetFiles()[0].GetContent()), -1) {
		if n[1] == "LineItemQuantity" {
			continue
		}
		if !strings.Contains(declared, "export interface "+n[1]+" ") && !strings.Contains(declared, "export type "+n[1]+" ") {
			t.Errorf("typescript declares no %s", n[1])
			continue
		}
		b.WriteString("export const same" + n[1] + ": Same<T." + n[1] + ", z.input<typeof Z." + n[1] + ">> = true;\n")
	}
	typecheck(t, map[string]string{"agree.ts": b.String()}, z, tsResp)
}

// A set's and a map's checks run on the wire value inside the codec, a
// map keyed by a number decodes its keys to numbers, one keyed by an
// instant keeps the key's wire string, and a cycle through a set infers.
func TestCodecCollections(t *testing.T) {
	resp, src := gen(t, `package shop

type Tags: {string}

type Node {
  at: instant
  kids: {Node}
  tags: {string} where { length(1..2) }
  byNumber: {int -> instant} where { length(..3) }
  byInstant: {instant -> bytes}
  history: [{instant}]
  stamps: {Stamp}?
  labels: Tags
}

type Stamp: instant

target zod for shop {
  codec
}
`)
	quiet(t, resp)
	contains(t, src,
		`get kids(): z.ZodCodec<z.ZodArray<typeof Node>, z.ZodSet<typeof Node>> { return set(z.array(Node)); },`,
		`tags: NodeTags,`,
		`set(z.array(z.string()).min(1, "Node.tags: length(1..2)").max(2, "Node.tags: length(1..2)")).brand<"shop.Node.tags">()`,
		`map(z.record(z.int(), instant).refine(size(0, 3), "Node.byNumber: length(..3)"), Number).brand<"shop.Node.byNumber">()`,
		`byInstant: map(z.record(instant.in, bytes)),`,
		`history: z.array(set(z.array(instant))),`,
		`get stamps(): z.ZodExactOptional<z.ZodCodec<z.ZodArray<typeof Stamp>, z.ZodSet<typeof Stamp>>> { return set(z.array(Stamp)).exactOptional(); },`,
		`export const Stamp = instant.brand<"shop.Stamp">();`,
	)
	typecheck(t, map[string]string{"use.ts": `import type { Node, Stamp } from "./shop.zod.js";
declare const n: Node;
const kid: Node | undefined = [...n.kids][0];
const at: Date = n.at;
const at2: Date | undefined = n.byNumber.get(1);
const raw: Uint8Array | undefined = n.byInstant.get("2026-10-22T13:12:46.000Z");
const s: Stamp | undefined = n.stamps === undefined ? undefined : [...n.stamps][0];
const d: Date | undefined = s;
export { kid, at, at2, raw, d };
`}, resp)
	codecScript(t, `import * as m from "./shop.zod.js";

const node = {
  at: "2026-10-22T13:12:46.000Z",
  kids: [{ at: "2026-10-22T13:12:46.001Z", kids: [], tags: ["x"], byNumber: {}, byInstant: {}, history: [], labels: [] }],
  tags: ["a", "b"],
  byNumber: { "7": "2026-10-22T13:12:46.000Z" },
  byInstant: { "2026-10-22T13:12:46Z": "aGVsbG8=" },
  history: [["2026-10-22T13:12:46.000Z"]],
  stamps: ["2026-10-22T13:12:46.000Z"],
  labels: ["l"],
};
const json = (o: object) => JSON.stringify(o);
roundTrips("Node", m.Node, json(node), (n) => n.byNumber.get(7) instanceof Date && [...n.kids][0].at.getUTCMilliseconds() === 1);
refusesDecode("Node with three tags", m.Node, json({ ...node, tags: ["a", "b", "c"] }));
refusesDecode("Node with no tags", m.Node, json({ ...node, tags: [] }));
refusesDecode("Node with four numbers", m.Node, json({ ...node, byNumber: { "1": node.at, "2": node.at, "3": node.at, "4": node.at } }));
refusesDecode("Node with one instant twice", m.Node, json({ ...node, history: [["2026-10-22T13:12:46Z", "2026-10-22T13:12:46.000Z"]] }));
refusesDecode("Node with a duplicate kid", m.Node, json({ ...node, kids: [node.kids[0], node.kids[0]] }));
`, resp)
}

// A check on a newtype naming a set or a map has no codec method to
// call, so it warns and is not written.
func TestCodecNamedCollectionChecks(t *testing.T) {
	resp, src := gen(t, `package shop

type Tags: {string}

type Post {
  tags: Tags where { length(1..) }
}

target zod for shop {
  codec
}
`)
	if !warned(resp, "lossy.constraint", "Post.tags: length(1..)", "codec") {
		t.Errorf("diagnostics = %v", resp.GetDiagnostics())
	}
	contains(t, src, `tags: Tags,`)
	typecheck(t, nil, resp)
}
