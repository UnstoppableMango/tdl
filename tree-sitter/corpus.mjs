// Run the conformance corpus through the WebAssembly parser, as corpus.sh
// does through the native one: node corpus.mjs tree-sitter-tdl.wasm
//
// testdata/conformance must parse with no ERROR node
// testdata/invalid must produce an ERROR node.

import { glob, readFile } from "node:fs/promises";
import { basename, dirname, resolve } from "node:path";
import { Language, Parser, Query } from "web-tree-sitter";

const testdata = resolve(import.meta.dirname, "../testdata");

await Parser.init();
const language = await Language.load(process.argv[2]);
const parser = new Parser();
parser.setLanguage(language);

let status = 0;

// parse runs every case under pattern, and fails when there are none, as
// corpus.sh does on a glob that matches nothing.
async function parse(pattern, wantError) {
	const trees = [];
	for await (const source of glob(pattern, { cwd: testdata })) {
		const name = basename(dirname(source));
		const tree = parser.parse(await readFile(resolve(testdata, source), "utf8"));
		trees.push(tree);
		if (tree.rootNode.hasError === wantError) {
			console.log(wantError ? `ok    ${name} rejected` : `ok    ${name}`);
		} else {
			console.log(wantError ? `FAIL  ${name} parses clean, and should not` : `FAIL  ${name}`);
			status = 1;
		}
	}
	if (trees.length === 0) {
		console.log(`FAIL  nothing matches ${pattern}`);
		status = 1;
	}
	return trees;
}

const conformance = await parse("conformance/*/source.tdl", false);
await parse("invalid/*/source.tdl", true);

// The Query constructor throws on a node name the grammar no longer has.
try {
	const query = new Query(language, await readFile(resolve(import.meta.dirname, "queries/highlights.scm"), "utf8"));
	for (const tree of conformance) query.captures(tree.rootNode);
	console.log("ok    highlights.scm");
} catch (err) {
	console.log(`FAIL  highlights.scm\n      ${err.message}`);
	status = 1;
}

process.exit(status);
