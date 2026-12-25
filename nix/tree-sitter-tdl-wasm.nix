# The tree-sitter grammar as WebAssembly, for web-tree-sitter.
{
  lib,
  stdenvNoCC,
  symlinkJoin,
  pkgsCross,
  tree-sitter,
  binaryen,
  llvmPackages,
}:
let
  inherit (lib.importJSON ../tree-sitter/tree-sitter.json) metadata;
  # tree-sitter build --wasm looks for bin/clang under TREE_SITTER_WASI_SDK_PATH
  # and downloads wasi-sdk without it.
  wasiCC = pkgsCross.wasi32.stdenv.cc;
  wasiSdk = symlinkJoin {
    name = "wasi-sdk";
    paths = [ wasiCC ];
    postBuild = "ln -s ${wasiCC.targetPrefix}clang $out/bin/clang";
  };
in
stdenvNoCC.mkDerivation {
  pname = "tree-sitter-tdl-wasm";
  inherit (metadata) version;

  src = lib.fileset.toSource {
    root = ../tree-sitter;
    fileset = lib.fileset.unions [
      ../tree-sitter/tree-sitter.json
      ../tree-sitter/src
    ];
  };

  nativeBuildInputs = [
    tree-sitter
    llvmPackages.lld # wasm-ld, which the wasi clang links with
  ];

  TREE_SITTER_WASI_SDK_PATH = wasiSdk;
  TREE_SITTER_BINARYEN_PATH = binaryen;

  buildPhase = ''
    runHook preBuild
    HOME=$TMPDIR tree-sitter build --wasm -o tree-sitter-tdl.wasm .
    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall
    install -Dm644 tree-sitter-tdl.wasm -t $out
    runHook postInstall
  '';

  meta = {
    description = "TDL grammar for tree-sitter, as WebAssembly";
    homepage = "https://github.com/UnstoppableMango/tdl";
    license = lib.licenses.mit;
  };
}
