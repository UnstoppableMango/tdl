package zod_test

import (
	"testing"

	"github.com/unstoppablemango/tdl/plugin"
)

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
		`byInstant: z.record(instant.in, bytes),`)
	typecheck(t, map[string]string{"use.ts": `import type { Upload, Stamp } from "./shop.zod.js";
declare const u: Upload;
const at: Date = u.at;
const data: Uint8Array = u.data;
const s: Stamp | undefined = u.stamp;
const d: Date | undefined = s;
const raw: Uint8Array | undefined = u.byInstant["2026-10-22T13:12:46.000Z"];
export { at, data, d, raw };
`}, resp)
	rejects(t, `import { Upload } from "./shop.zod.js";
const plain: Date = new Date();
export const u: Upload = { at: plain, data: new Uint8Array(), stamp: plain, byInstant: {} };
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
}

target zod for shop {
  codec
}
`)
	if !warned(resp, "lossy.default", "Defaults.fine", "millisecond") {
		t.Errorf("diagnostics = %v", resp.GetDiagnostics())
	}
	contains(t, src, `at: instant.prefault("2026-10-22T13:12:46Z"),`, `fine: instant,`)
	codecScript(t, `import * as m from "./shop.zod.js";

const d = m.Defaults.decode({ fine: "2026-10-22T13:12:46.123Z" });
if (!(d.at instanceof Date && d.raw instanceof Uint8Array)) {
  throw new Error("decodes the defaults to " + JSON.stringify(d));
}
`, resp)
}
