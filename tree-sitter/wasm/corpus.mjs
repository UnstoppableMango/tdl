// Run the conformance corpus through the WebAssembly parser, as corpus.sh
// does through the native one: node corpus.mjs tree-sitter-tdl.wasm
//
// testdata/conformance must parse with no ERROR node
// testdata/invalid must produce an ERROR node.

import { glob, readFile } from "node:fs/promises";
import { basename, dirname, resolve } from "node:path";
import { Language, Parser, Query } from "web-tree-sitter";

const here = dirname(new URL(import.meta.url).pathname);
const testdata = resolve(here, "../../testdata");

await Parser.init();
const language = await Language.load(process.argv[2]);
const parser = new Parser();
parser.setLanguage(language);

let status = 0;
const conformance = [];

async function parse(want, pattern) {
	for await (const source of glob(pattern, { cwd: testdata })) {
		const name = basename(dirname(source));
		const tree = parser.parse(await readFile(resolve(testdata, source), "utf8"));
		if (want === "clean") conformance.push(tree);
		if (tree.rootNode.hasError === (want === "error")) {
			console.log(want === "clean" ? `ok    ${name}` : `ok    ${name} rejected`);
		} else {
			console.log(want === "clean" ? `FAIL  ${name}` : `FAIL  ${name} parses clean, and should not`);
			status = 1;
		}
	}
}

await parse("clean", "conformance/*/source.tdl");
await parse("error", "invalid/*/source.tdl");

// The Query constructor throws on a node name the grammar no longer has.
try {
	const query = new Query(language, await readFile(resolve(here, "../queries/highlights.scm"), "utf8"));
	const captures = conformance.reduce((n, tree) => n + query.captures(tree.rootNode).length, 0);
	if (captures === 0) throw new Error("no captures over the conformance corpus");
	console.log("ok    highlights.scm");
} catch (err) {
	console.log(`FAIL  highlights.scm\n      ${err.message}`);
	status = 1;
}

process.exit(status);
