# The sources the Go derivations read, so a change to a file nothing compiles
# or tests rebuilds none of them.
{ lib }:
let
  fs = lib.fileset;
  root = ../.;
  source =
    files:
    fs.toSource {
      inherit root;
      fileset = fs.unions files;
    };
  goFiles = keep: fs.fileFilter (f: f.hasExt "go" && keep f) root;
  # go.mod and every go:embed target.
  module = [
    ../go.mod
    ../go.sum
    ../prelude/std.tdl
    ../backend/protobuf/tdl/annotations.proto
    ../backend/typescript/outline.js
    ../docs/spec.md
    ../docs/grammar.ebnf
    ../skills
  ];
in
{
  # go build: the module's non-test Go files outside tools/, and extra.
  build =
    extra:
    source (
      [
        (fs.difference (goFiles (f: !lib.hasSuffix "_test.go" f.name)) (
          fs.unions [
            ../tools
            ../testdata
          ]
        ))
      ]
      ++ module
      ++ extra
    );

  # golangci-lint: every Go file and its configuration.
  lint = source (
    [
      (goFiles (_: true))
      ../.golangci.yml
    ]
    ++ module
  );

  # go test: the repository but the files no test reads.
  test = fs.toSource {
    inherit root;
    fileset = fs.difference (fs.fromSource (lib.cleanSource root)) (
      fs.unions [
        ../.github
        ../.deepsource.toml
        ../.graphifyignore
        ../.mcp.json
        ../.out-of-scope
        ../.vscode
        ../AGENTS.md
        ../docs/agents
        ../CHANGELOG.md
        ../CLAUDE.md
        ../CONTEXT.md
        ../CONTRIBUTING.md
        ../SECURITY.md
        ../codecov.yml
        ../flake.lock
        ../flake.nix
        ../rust
        (fs.difference ../dotnet (
          fs.unions [
            ../dotnet/deps.json
            ../dotnet/Tdl.Gen.CSharp/features.toml
          ]
        ))
        (fs.difference ../js ../js/tdl-gen-mermaid/features.toml)
        (fs.difference ../editors/vscode ../editors/vscode/syntaxes)
        (fs.difference ../tree-sitter (
          fs.unions [
            ../tree-sitter/grammar.js
            ../tree-sitter/queries
            ../tree-sitter/tree-sitter.json
          ]
        ))
      ]
    );
  };
}
