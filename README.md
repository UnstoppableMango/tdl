# tdl

[![CI](https://github.com/UnstoppableMango/tdl/actions/workflows/ci.yml/badge.svg)](https://github.com/UnstoppableMango/tdl/actions/workflows/ci.yml)
[![Codecov](https://img.shields.io/codecov/c/github/UnstoppableMango/tdl)](https://app.codecov.io/gh/UnstoppableMango/tdl)
[![Built with Nix](https://img.shields.io/badge/Built%20with-Nix-5277C3?logo=nixos&logoColor=white)](https://nixos.org)
[![Go Reference](https://pkg.go.dev/badge/github.com/unstoppablemango/tdl.svg)](https://pkg.go.dev/github.com/unstoppablemango/tdl)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Last commit](https://img.shields.io/github/last-commit/UnstoppableMango/tdl)](https://github.com/UnstoppableMango/tdl/commits/main)
[![Hercules CI](https://hercules-ci.com/api/v1/site/github/account/UnstoppableMango/project/tdl/badge)](https://hercules-ci.com/github/UnstoppableMango/tdl)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/UnstoppableMango/tdl/badge)](https://scorecard.dev/viewer/?uri=github.com/UnstoppableMango/tdl)

TDL is a language for describing domain models: what things are, what identifies them, how they relate, and what values they may hold.
It compiles a model into equivalent definitions in other formats, such as Go, protobuf, or GraphQL.
It has no expressions, control flow, or runtime.

![tdl generating Go and TypeScript from a model](docs/demo/demo.gif)

Made with [VHS](https://github.com/charmbracelet/vhs) ([view source](docs/demo/demo.tape)).

This repository holds the [language specification](docs/spec.md) and its reference implementation in Go.

## Status

Early, incomplete, and changing.

- **Front end: done.** The lexer and parser read the whole [grammar](docs/grammar.ebnf).
- **Resolved model: nearly done.** `tdl ir` resolves names, imports, mixins, class satisfaction, constraints, defaults, units, and target directives. Merging a dependency's target blocks is partial.
- **Code generation:** Go, GraphQL, Java, JSON Schema, OpenAPI, protobuf, Salesforce, Smithy, Thrift, TypeScript, and Zod. `tdl gen` also runs any `tdl-gen-<name>` plugin on `PATH`.
- **Editors:** a language server, a tree-sitter grammar for Neovim, a VS Code extension, and highlighting in bat.

## Documents

| Document | Covers |
| --- | --- |
| [spec.md](docs/spec.md) | The language. Canonical. |
| [grammar.ebnf](docs/grammar.ebnf) | The formal grammar. |
| [architecture/identity.md](docs/architecture/identity.md) | Identity and the `Entity` class. |
| [architecture/ir.md](docs/architecture/ir.md) | The resolved model backends consume. |
| [architecture/plugins.md](docs/architecture/plugins.md) | The backend plugin protocol. |
| [architecture/go-backend.md](docs/architecture/go-backend.md) | The Go backend. |
| [architecture/schema-backends.md](docs/architecture/schema-backends.md) | The protobuf, Thrift, Smithy, GraphQL, TypeScript, JSON Schema, and OpenAPI backends. |
| [architecture/salesforce-backend.md](docs/architecture/salesforce-backend.md) | The Salesforce backend. |
| [architecture/lsp.md](docs/architecture/lsp.md) | The language server. |
| [architecture/treesitter.md](docs/architecture/treesitter.md) | Deriving the tree-sitter grammar from the EBNF. |
| [architecture/editors.md](docs/architecture/editors.md) | Highlighting in Neovim, VS Code, Zed, bat, and on GitHub. |
| [backends/](docs/backends/README.md) | What each backend generates, feature by feature. |
| [Issues](https://github.com/UnstoppableMango/tdl/issues) | Planned and wanted work: a spec issue per feature, with its phases as sub-issues. |

`docs/architecture/` describes what is built; `docs/adr/` records decisions from ADR-0001 on.

## Example

```tdl
package shop

type Order: Entity {
  id: OrderId
  customer: Customer
  shipping: Address?
  items: [LineItem] owned where { length(1..) }
  status: Status = Draft
  total: Money
}

type Customer: Entity {
  email: Email
  name: string?
}

type Address {
  line1: string
  line2: string?
  city: string
  postcode: string
  country: string
}

type Money {
  amount: decimal
  currency: Currency
}

type OrderId: uuid

type Email: string where {
  matches(/^[^@]+@[^@]+$/)
  length(3..254)
}

enum Currency { USD EUR GBP }

enum Status { Draft Placed Shipped Cancelled }
```

`Order` conforms to `Entity`, so it has identity that survives its contents changing; `Address` does not.
How one language writes the model goes in a separate `target` block; the model names no target.

## Install

Run it without installing:

```shell
nix run github:UnstoppableMango/tdl
```

Or install it with `nix profile install github:UnstoppableMango/tdl`.

### Release assets

Each release carries `tdl_<version>_<os>_<arch>.tar.gz` for `linux` and `darwin`, `tdl_<version>_windows_<arch>.zip` for `windows`, each for `amd64` and `arm64`, `tdl_<version>.cdx.json`, a CycloneDX SBOM of the Go modules `tdl` and `tdl-gen-typescript` link, and `SHA256SUMS`.
A tarball holds `tdl`, `tdl-gen-typescript` for the TypeScript content mapper, `tdl-gen-mermaid` for the `mermaid` backend, `LICENSE`, `README.md`, and bash, zsh, and fish completion in `completions/`.
A zip holds the same, the binaries ending in `.exe`, and PowerShell completion as `completions/tdl.ps1` too.
Nothing in a tarball needs Nix: `tdl` and `tdl-gen-typescript` are static on linux, and `tdl-gen-mermaid`, a Bun single executable, needs glibc there.
`tdl` runs `tdl-gen-mermaid` from `PATH`, so install both to use the `mermaid` target.
Every other file is attested, so `gh attestation verify` checks it was built by this repository's release workflow; `tdl_<version>.intoto.jsonl` is the attestation bundle.

```shell
version=0.6.5 # x-release-please-version
asset=tdl_${version}_linux_amd64.tar.gz
curl -fsSLO "https://github.com/UnstoppableMango/tdl/releases/download/v$version/$asset"
curl -fsSLO "https://github.com/UnstoppableMango/tdl/releases/download/v$version/SHA256SUMS"
sha256sum --ignore-missing -c SHA256SUMS
gh attestation verify "$asset" --repo UnstoppableMango/tdl
tar -xzf "$asset" tdl && install tdl ~/.local/bin/
```

### npm

`@unmango/tdl` installs `tdl` for linux, darwin, and windows, amd64 and arm64, from the same binaries as the release assets, with no install script:

```shell
npm i -D @unmango/tdl
npx tdl version
```

### .NET tool

The `csharp` backend is a .NET plugin, `tdl-gen-csharp`, which `tdl` runs from `PATH`.
The Nix package ships it; beside a `tdl` from npm, the release assets, or `go install`, install the `Tdl.Gen.CSharp` tool from NuGet, which needs .NET 10 or later:

```shell
dotnet tool install -g Tdl.Gen.CSharp
tdl gen --target csharp -o out model.tdl
```

A local tool manifest's tools are not on `PATH`, so to keep the plugin in a project, install it into a folder there and put that on `PATH`:

```shell
dotnet tool install --tool-path .tools Tdl.Gen.CSharp
PATH="$PWD/.tools:$PATH" tdl gen --target csharp -o out model.tdl
```

Each release publishes the tool at `tdl`'s version.

### go install

With Go 1.27 or later, which `go.mod` requires:

```shell
go install github.com/unstoppablemango/tdl/cmd/tdl@latest
```

This builds `tdl` alone, with every backend but `csharp`, which is a .NET plugin: install it as the [.NET tool](#net-tool).

### NixOS or home-manager

`overlays.default` adds `pkgs.tdl`, `pkgs.tdl-gmk`, and `pkgs.vscode-tdl`, and includes the [gomod2nix](https://github.com/nix-community/gomod2nix) overlay it builds with.
It builds `tdl` with `go_1_27`, so the nixpkgs it is applied to has to provide that attribute.
On an older nixpkgs, use `inputs.tdl.packages.${system}.default`, which builds against the nixpkgs tdl's lock file pins, and do not set `inputs.tdl.inputs.nixpkgs.follows`.

```nix
{
  inputs.tdl.url = "github:UnstoppableMango/tdl";

  # ... in a NixOS or home-manager configuration:
  nixpkgs.overlays = [ inputs.tdl.overlays.default ];
  environment.systemPackages = [ pkgs.tdl ];
}
```

The home-manager module (`homeModules.default`, also `homeManagerModules.default`) adds `programs.tdl.enable` for the CLI, `programs.tdl.vscode.enable` for the VS Code extension, and `programs.tdl.bat.enable` for highlighting in bat; the last two default to on when their editor or `programs.bat` is enabled.

```nix
{
  imports = [ inputs.tdl.homeModules.default ];

  nixpkgs.overlays = [ inputs.tdl.overlays.default ];
  programs.tdl.enable = true;
}
```

### In a project

`flakeModules.default` is a [flake-parts](https://flake.parts) module for a project that contains `.tdl` files.
It adds checks that each model parses and lowers, is canonically formatted, and, for `gen.files`, that generated output on disk is current.
`files` are strings relative to `src`, so `include` paths keep resolving.
Setting `src` turns the module on; `tdl.enable = false` turns it off.
`tdl.devShell.enable = true` also adds `devShells.tdl`, a shell holding the CLI and `gen.backends` to pull into your own with `inputsFrom`.
It is off by default, because its make support names `pkgs.tdl-gmk`, which only tdl's overlay provides.

```nix
{
  imports = [ inputs.tdl.flakeModules.default ];

  perSystem = { system, ... }: {
    _module.args.pkgs = import inputs.nixpkgs {
      inherit system;
      overlays = [ inputs.tdl.overlays.default ];
    };

    tdl = {
      src = ./model;
      files = [ "orders.tdl" "billing.tdl" ];
      gen.files = [ "orders.tdl" ];
    };
  };
}
```

Set `tdl.fmt.enable = false` to skip the formatting check.

### In a Makefile

`tdl-gmk` is a [GNU make loadable object](https://www.gnu.org/software/make/manual/html_node/Loading-Objects.html), `lib/tdl.so`, that defines two functions:

- `$(tdl-files dir...)`: the `.tdl` files under each dir.
- `$(tdl-imports file...)`: each file and every file it imports, transitively.

Both return sorted paths relative to the directory of the Makefile that loaded the object, wherever make runs from.
A failure, such as an import that does not exist, stops make with the error.

With `tdl.devShell.enable = true`, `devShells.tdl` sets `TDL_GMK` to the object and puts nixpkgs' `gnumake` on `PATH`, since the object links against nixpkgs' libc and a system make cannot load it.
Set `tdl.make.enable = false` to leave both out.
The object comes from `pkgs.tdl-gmk`, so this needs tdl's overlay, as in the example above.

```nix
perSystem = { config, pkgs, ... }: {
  tdl = {
    src = ./model;
    devShell.enable = true;
  };

  devShells.default = pkgs.mkShell {
    inputsFrom = [ config.devShells.tdl ];
  };
};
```

```make
load $(TDL_GMK)

MODEL := $(tdl-files model)

proto/.stamp: $(tdl-imports $(MODEL))
	tdl gen $(MODEL)
	touch $@
```

`tdl gen --make $@` writes the stamp itself, as a make dependency file in the style of `gcc -MD -MP`: a rule naming the target and every file the run read, imports and `tdl.toml` included, then an empty rule for each, so deleting an import rebuilds rather than fails.
It is written only after every file has generated, or verified, with no error, so a failed run leaves it stale and make retries.
A Makefile that includes it needs no list of imports:

```make
load $(TDL_GMK)

MODEL := $(tdl-files model)

proto/.stamp: $(MODEL)
	tdl gen $(MODEL) --make $@

-include proto/.stamp
```

Without Nix, build it with `go build -tags makeplugin -buildmode=c-shared -o tdl.so ./cmd/tdl-gmk` from a checkout, with `gnumake.h` on the include path.
make derives the setup function from the file's name, so keep it `tdl.so`.

### Shell completion

The Nix package installs completion for bash, zsh, and fish, unless it was cross-compiled on a machine that cannot run it.
fish, and bash with bash-completion, load them from the Nix profile with nothing more.
zsh loads them when `fpath` holds the profile's `share/zsh/site-functions` before `compinit`, as NixOS and home-manager's zsh module arrange.
It completes targets, loss codes, and other flag values, and `.tdl` files where a command reads them.

A release tarball carries the same scripts in `completions/`.
Otherwise, load the script from `tdl completion`:

```shell
source <(tdl completion bash)       # bash with bash-completion, in ~/.bashrc
source <(tdl completion zsh)        # zsh, in ~/.zshrc after compinit
tdl completion fish | source        # fish, in config.fish
tdl completion powershell | Out-String | Invoke-Expression  # PowerShell, in $PROFILE
```

`tdl completion <shell> --help` says how to install a script once instead.

### Agent skills

[skills](skills) holds Agent Skills for agents writing TDL models in other projects.
In Claude Code, add this repository as a marketplace and install its `tdl-skills` entry:

```text
/plugin marketplace add UnstoppableMango/tdl
/plugin install tdl-skills@tdl
```

Append a release tag, `UnstoppableMango/tdl#v<version>`, to pin the skills to that release; tags before the marketplace existed have none.

## Usage

```shell
tdl check ./types.tdl    # parse and lower, and report every problem
tdl fmt ./types.tdl      # print canonical formatting; -w writes in place
                         # --check lists what is not canonical and exits non-zero
tdl ast ./types.tdl      # print the parse tree
tdl gen ./types.tdl      # run every target block; --target narrows, -o overrides
                         # --verify checks, --clean removes old output, --watch reruns
                         # --make writes a make dependency file for a target
tdl ir ./types.tdl       # print the resolved model; --format json for the plugin view
                         # --prelude lowers against a replacement prelude
tdl tokens ./types.tdl   # print the token stream
tdl version              # tool and spec versions
```

Commands accept several files and report every failing file, not only the first.
With more than one file, output is separated by `==> path <==` banners.
A file named `-` is standard input, so `tdl fmt -` formats an unsaved editor buffer.
`fmt -w` and `gen` reject `-`, since there is nothing to write back to and no directory to resolve imports from.

### Playground

`tdl play` watches a file and re-renders it on every save.

```shell
tdl play                              # scratch.tdl, created from a template if missing
tdl play ./types.tdl --views all      # source, fmt, ast, tokens, stats
tdl play ./types.tdl --once           # render and exit
```

Views are `source`, `fmt`, `ast`, `tokens`, `stats`, or `all`; the default is `fmt,ast`.
Parse errors show below the panes with a caret at the column.

[`examples/`](examples/README.md) has files to start from.

## Editor support

Highlighting comes from two grammars generated from [grammar.ebnf](docs/grammar.ebnf); [architecture/editors.md](docs/architecture/editors.md) explains why there are two.

### Neovim

The parser and queries are in `tree-sitter/`.
On `nvim-treesitter`'s `main` branch, register the parser and start highlighting:

```lua
vim.filetype.add({ extension = { tdl = 'tdl' } })

vim.api.nvim_create_autocmd('User', {
  pattern = 'TSUpdate',
  callback = function()
    require('nvim-treesitter.parsers').tdl = {
      install_info = {
        url = 'https://github.com/UnstoppableMango/tdl',
        location = 'tree-sitter',
        queries = 'tree-sitter/queries',
      },
    }
  end,
})

vim.api.nvim_create_autocmd('FileType', {
  pattern = 'tdl',
  callback = function() vim.treesitter.start() end,
})
```

Then run `:TSInstall tdl` (needs the `tree-sitter` CLI on `PATH`), and `:TSUpdate tdl` to pick up later revisions.

On the `master` branch, enable highlighting with `highlight = { enable = true }` in `setup`, and register the parser through `require('nvim-treesitter.parsers').get_parser_configs().tdl` with `files = { 'src/parser.c', 'src/scanner.c' }` in place of `queries`.
That branch installs no queries for a custom parser, so copy `tree-sitter/queries/highlights.scm` to `queries/tdl/highlights.scm` on your runtimepath.

### VS Code

`nix build .#vscode-tdl` builds the extension in [editors/vscode](editors/vscode).
Install it with `programs.tdl.vscode.enable`, by adding `pkgs.vscode-tdl` to `vscode-with-extensions` or `programs.vscode.profiles.<name>.extensions`, or with `make vscode-install`.

The extension runs `tdl lsp` for diagnostics, hover, go to definition, formatting, and the outline.
The nix build points it at its own `tdl`; otherwise it runs `tdl` from `PATH`, or the `tdl.server.path` setting.
Without a server, highlighting still works.

### Claude Code

The `tdl-lsp` entry of this repository's marketplace gives Claude Code the language server's diagnostics, hover, and go to definition while it edits a model.
It runs the `tdl` on `PATH`, so [install](#install) that first:

```text
/plugin marketplace add UnstoppableMango/tdl
/plugin install tdl-lsp@tdl
```

### bat

`programs.tdl.bat.enable` gives bat the syntax, and is on whenever `programs.bat.enable` is.
Without home-manager, copy `share/bat/syntaxes/tdl.sublime-syntax` from the `tdl` package (or [editors/bat](editors/bat)) into `$(bat --config-dir)/syntaxes` and run `bat cache --build`.
Sublime Text reads the same file.

## Support matrix

`Front end` is the lexer, parser, and `tdl fmt`; `IR` is `tdl ir`, the resolved model a backend consumes.

| Construct | Front end | IR |
| --- | --- | --- |
| `package`, `import` | Yes | Yes, resolved across packages without inlining |
| `primitive` | Yes | Yes |
| `alias` | Yes | Yes |
| `type` (newtype chains) | Yes | Yes, constraints accumulate down the chain |
| `type` with a body, `: Entity` | Yes | Yes, the kind computed from conformance |
| `mixin`, `include` | Yes | Yes, expanded |
| `enum`, variants with fields | Yes | Yes |
| `class`, functional dependencies, associated types | Yes | Yes |
| `instance`, including conditional instances | Yes | Yes |
| Type parameters and kinds | Yes | Yes, parameters stay parameters |
| Collection and option sugar (`[T]`, `{T}`, `{K -> V}`, `T?`, `T \| null`) | Yes | Yes, lowered to whatever the prelude declares |
| `where` constraints | Yes | Yes, open set: standard names checked, others passed through |
| Field defaults | Yes | Yes, resolved against the field's type |
| `deprecated` | Yes | Yes |
| `unit` | Yes | Yes, reduced to base dimensions |
| `target` blocks | Yes | Partial: a dependency's declaration-level directives are not merged |

`tdl fmt` keeps both comment forms: a `///` doc comment attaches to the next declaration, and a `//` comment stays on its own line or at the end of its line.
Inside a body, the formatter decides blank lines.

### Backends

Each built-in backend also ships as a `tdl-gen-<name>` plugin.
[docs/backends/](docs/backends/README.md) has a page per backend saying what it does with each feature of the language.

| Backend | Generates |
| --- | --- |
| [`go`](docs/backends/go.md) | Structs, entity keys, both enum shapes, newtypes, generics, classes as interfaces, `Validate` methods, foreign types |
| [`graphql`](docs/backends/graphql.md) | Output types, both enum shapes, custom scalars, lists; no maps |
| [`jsonschema`](docs/backends/jsonschema.md) | A JSON Schema document: definitions, both enum shapes, constraints as keywords |
| [`openapi`](docs/backends/openapi.md) | An OpenAPI 3.1, 3.0, or 2.0 document of schemas in YAML or JSON: both enum shapes (no fielded enums in 2.0), constraints as keywords; no paths |
| [`protobuf`](docs/backends/protobuf.md) | Messages, both enum shapes, newtypes, collections, `number` pins, services |
| [`salesforce`](docs/backends/salesforce.md) | Salesforce DX source: a custom object per entity, Apex for values and enums |
| [`smithy`](docs/backends/smithy.md) | Structures, both enum shapes, named collection shapes |
| [`thrift`](docs/backends/thrift.md) | Structs, both enum shapes, newtypes as typedefs, collections, `number` pins |
| [`typescript`](docs/backends/typescript.md) | JSON wire types: interfaces, both enum shapes, newtypes as aliases |
| [`yolo`](docs/backends/yolo.md) | Whatever a language model writes for the `language` you name, reused until the request changes |
| `debug` | A description of the model it was given |
| Anything else | `tdl-gen-<name>` on `PATH`, over the [plugin protocol](docs/architecture/plugins.md) |

What each backend generates from each feature of the language, measured by `make features`.
Yes generates it, Warns loses part of it under a loss code that `tdl.toml` can allow, No skips it or refuses the model, and Planned names a phase that will generate it.
Depends is `yolo`'s, whose output is whatever the language model answering it writes.
A backend's page names the codes and phases.
Warns counts only what the output loses: what a later `tdl import` would not read back is reported with a bare `readback` directive in the target block.

<!-- tdl:features generate -->

| Feature | `csharp` | `go` | `graphql` | `haskell` | `jsonschema` | `likec4` | `mermaid` | `nix` | `openapi` | `protobuf` | `salesforce` | `smithy` | `thrift` | `typescript` | `yolo` | `zod` |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Entity, value, and mixin | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Depends | Yes |
| Mixin `include` | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Depends | Yes |
| Fieldless enum | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Depends | Yes |
| Fielded enum | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Planned | Yes | Yes | Yes | Yes | Yes | Yes | Depends | Yes |
| Newtype | Yes | Yes | Warns | Yes | Yes | Yes | Yes | Planned | Yes | Warns | Yes | Yes | Yes | Yes | Depends | Yes |
| Alias | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Depends | Yes |
| Optional and nullable | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Depends | Yes |
| List, set, and map | Yes | Yes | No | Yes | Yes | Yes | Yes | Yes | Yes | Warns | Yes | Yes | Yes | Warns | Depends | Yes |
| `min` | Planned | Yes | Warns | Planned | Yes | Yes | Yes | Planned | Yes | Warns | Warns | Warns | Warns | Warns | Depends | Yes |
| `max` | Planned | Yes | Warns | Planned | Yes | Yes | Yes | Planned | Yes | Warns | Warns | Warns | Warns | Warns | Depends | Yes |
| `length` | Planned | Yes | Warns | Planned | Yes | Yes | Yes | Planned | Yes | Warns | Warns | Warns | Warns | Warns | Depends | Yes |
| `matches` | Planned | Yes | Warns | Warns | Yes | Yes | Yes | Planned | Yes | Warns | Warns | Warns | Warns | Warns | Depends | Yes |
| `oneOf` | Planned | Yes | Warns | Planned | Yes | Yes | Yes | Planned | Yes | Warns | Warns | Warns | Warns | Yes | Depends | Yes |
| `unique` | Planned | Yes | Warns | Planned | Yes | Yes | Yes | Planned | Yes | Warns | Warns | Warns | Warns | Warns | Depends | Yes |
| `owned` | Yes | Warns | Warns | Yes | Yes | Yes | Yes | Yes | Yes | Warns | Warns | Warns | Warns | Warns | Depends | Yes |
| Field default | Yes | Warns | Warns | Yes | Yes | Yes | Yes | Planned | Yes | Warns | Yes | Warns | Warns | Warns | Depends | Yes |
| `key` directive | Yes | Yes | No | Yes | No | No | No | No | No | No | Yes | No | No | No | Depends | No |
| `name` directive | Yes | Yes | Yes | Yes | Yes | No | No | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Depends | Yes |
| `number` directive | No | No | No | No | No | No | No | No | No | Yes | No | No | Yes | No | Depends | No |
| Doc comment | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Yes | Depends | Yes |
| Type parameters | Planned | Yes | No | Yes | No | Yes | Yes | Planned | No | No | No | No | No | No | Depends | Planned |
| Class | Planned | Warns | Warns | Yes | No | Yes | Yes | Warns | No | Warns | No | Warns | Warns | Warns | Depends | Planned |
| Unit | Warns | Planned | Warns | Planned | No | Yes | Yes | Warns | No | Warns | No | Warns | Warns | Warns | Depends | Planned |
| Import and extern | Yes | Yes | No | Yes | No | Yes | Yes | Planned | No | Yes | No | No | No | Yes | Depends | Yes |

<!-- /tdl:features -->

## Development

```shell
command make build   # nix build .#
command make test    # go test ./...
command make lint    # nix flake check + golangci-lint + buf + markdownlint
command make fmt     # nix fmt + buf format
```

Without Nix, `go build ./...` and `go test ./...` work directly.
[AGENTS.md](AGENTS.md) has the full command list and architecture.
[CONTRIBUTING.md](CONTRIBUTING.md) covers issues, pull requests, and the test policy, and [SECURITY.md](SECURITY.md) how to report a vulnerability.

Releases come from [release-please](https://github.com/googleapis/release-please); never edit a version or `CHANGELOG.md` by hand.

## Design principles

- The core is small. Most of what looks like a type system is TDL code in a replaceable prelude.
- Identity is first class, and the model is pure: what a backend needs lives in a `target` block.
- Constraints are syntax. The compiler parses and resolves them; backends decide what they mean.
- The grammar is small and strict, with a hand-written lexer and parser.
- The spec and the plain-text `testdata/conformance` and `testdata/invalid` corpora are the contract another implementation would satisfy.
