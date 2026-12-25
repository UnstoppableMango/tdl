# The WebAssembly parser under web-tree-sitter, over the same corpus and
# highlights query as tree-sitter/corpus.sh.
{
  lib,
  fetchurl,
  runCommand,
  nodejs,
  tree-sitter-tdl-wasm,
}:
let
  # It has no dependencies, so the registry's tarball is the whole package.
  webTreeSitter = fetchurl {
    url = "https://registry.npmjs.org/web-tree-sitter/-/web-tree-sitter-0.27.1.tgz";
    hash = "sha512-qtx0VyUyNRHtL3ze7+v0hCKB/sLcAmY7ZAVp/ZK/bCj0yED8ptvNrr7Vd7DwDyKDWN9baqcUx4uaD2r2ql+6IA==";
  };
  src = lib.fileset.toSource {
    root = ../..;
    fileset = lib.fileset.unions [
      ../../tree-sitter/corpus.mjs
      ../../tree-sitter/queries
      ../../testdata/conformance
      ../../testdata/invalid
    ];
  };
in
runCommand "tdl-tree-sitter-wasm" { nativeBuildInputs = [ nodejs ]; } ''
  cp -r ${src} work
  chmod -R u+w work
  mkdir -p work/node_modules/web-tree-sitter
  tar -xzf ${webTreeSitter} -C work/node_modules/web-tree-sitter --strip-components=1
  node work/tree-sitter/corpus.mjs ${tree-sitter-tdl-wasm}/tree-sitter-tdl.wasm
  touch $out
''
