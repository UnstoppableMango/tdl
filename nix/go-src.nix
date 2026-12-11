# The sources the Go derivations read, so a change to a file nothing compiles
# or tests rebuilds none of them (#1690).
{ lib }:
let
  fs = lib.fileset;
  root = ../.;
in
{
  # go build: the module, its Go files, every go:embed target, and extra.
  build =
    extra:
    fs.toSource {
      inherit root;
      fileset = fs.unions (
        [
          ../go.mod
          ../go.sum
          (fs.fileFilter (f: f.hasExt "go") root)
          ../prelude/std.tdl
          ../backend/protobuf/tdl/annotations.proto
          ../backend/typescript/outline.js
          ../docs/spec.md
          ../docs/grammar.ebnf
        ]
        ++ extra
      );
    };

  # go test and the linters: the repository but the files no test reads.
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
        ../CHANGELOG.md
        ../CLAUDE.md
        ../CONTEXT.md
        ../CONTRIBUTING.md
        ../SECURITY.md
        ../codecov.yml
        ../flake.lock
        ../flake.nix
      ]
    );
  };
}
