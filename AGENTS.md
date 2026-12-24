# AGENTS.md

Guidance for coding agents working in this repository.

TDL is a language for describing domain models; this repository holds its specification (`docs/spec.md`), its reference implementation in Go, and plugin SDKs in .NET, Rust, and TypeScript.

## Build and test

```shell
go build ./...
go test -race ./...   # what checks.go-test runs; the plugin subprocess needs it
go test -short ./...  # skips every test that runs an external tool
command make lint     # nix flake check + golangci-lint + buf + markdownlint
command make fmt      # nix fmt (treefmt) + buf format
```

Prefix `make` with `command`: zsh with Prezto shadows it with an autoload stub that fails in an agent's subprocess.

## Every change

- A change updates the one doc for its area in the same pull request, plus whatever generated docs its tests hold current; [workflow.md](docs/agents/workflow.md) says where new work goes.
- `AGENTS.md` and `docs/agents/` change only when a command, a convention, or a rule an agent must follow changes; they never describe a feature.
- A generated file changes only through its input and generator; `.github/skills/code-review/generated.md` lists them.
- release-please owns every version number; [releases.md](docs/agents/releases.md) lists the two exceptions.

## Agent guides

| Task | File |
| --- | --- |
| The full command list, `make` targets, external tools in tests, mutation testing, formatters | [commands.md](docs/agents/commands.md) |
| Goldens, the conformance and invalid corpora, recorded exchanges, fuzz crashers | [testing.md](docs/agents/testing.md) |
| TDL syntax rules, and a grammar or spec change | [language.md](docs/agents/language.md) |
| `proto/` and generated protobuf code | [protobuf.md](docs/agents/protobuf.md) |
| Specs, tickets, ADRs, review, CI, stacked pull requests | [workflow.md](docs/agents/workflow.md) |
| Releases and versions | [releases.md](docs/agents/releases.md) |

## Where things are

TDL is a language for describing domain models: entities, values, enums, newtypes, classes, and collections.
It has no expressions, control flow, or runtime.
`docs/spec.md` is canonical and `docs/grammar.ebnf` is the formal grammar; `CONTEXT.md` is the glossary.

| Path | What | Read |
| --- | --- | --- |
| `lex`, `parser`, `ast` | Hand-written lexer, recursive descent parser, parse tree; `ast.Fprint` is `tdl fmt` | `docs/spec.md` |
| `internal/sema` | ast to ir: names, imports, units, sugar, recursion rules | `docs/architecture/ir.md` |
| `ir`, `proto/` | The resolved model backends consume, the public compatibility surface | `docs/architecture/ir.md` |
| `prelude` | The standard prelude, in TDL | `prelude/README.md` |
| `plugin`, `internal/gen`, `internal/host`, `internal/output` | The plugin protocol, its host, and the output directory | `docs/architecture/plugins.md` |
| `internal/analysis` | Facts every backend for one target shares, sent in the request | `docs/architecture/plugin-sdk.md` |
| `internal/unlower` | ir to ast, for import | `docs/architecture/reverse.md` |
| `backend/` | Every Go backend and what they share | `docs/architecture/backends.md` |
| `dotnet/`, `rust/`, `js/` | The plugin SDKs, and the backends built on them | `docs/architecture/plugin-sdk.md` |
| `internal/cli`, `cmd/` | The `tdl` commands and the plugin binaries | `docs/architecture/cli.md` |
| `internal/lsp` | The language server | `docs/architecture/lsp.md` |
| `internal/ebnf`, `internal/treesitter`, `internal/textmate`, `tree-sitter/`, `editors/` | Grammar lint and the derived grammars | `docs/architecture/editors.md`, `docs/architecture/treesitter.md` |
| `skills/` | The skill library for agents in other projects | `docs/architecture/skill-library.md` |
| `nix/`, `flake.nix` | Packages, checks, and modules | `docs/architecture/nix.md` |
| `docs/backends/` | A page per backend for model authors, with a measured feature table | `docs/architecture/backends.md` |

Read the doc for an area before changing it.

## Agent skills

### Issue tracker

Issues are tracked in this repository's GitHub Issues. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default triage labels, each named for its role. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one root `CONTEXT.md` and `docs/adr/`, whose records start at ADR-0001 with no backfill. See `docs/agents/domain.md`.

### Weekly routines

Code reduction (Mondays) and mutation testing (Thursdays) file `needs-triage` issues with a `Kind:` line and build the `ready-for-agent` ones of their kinds.
Code reduction opens a pull request only when it shrinks the code not marked `linguist-generated` in `.gitattributes`, and keeps its ranked targets in the pinned `routine:targets` issue. See `docs/agents/routines.md`.

<!-- graphify-rules-start (managed by `graphify init`) -->

## Use Graphify before grep

This repository is indexed by Graphify: a code graph over its call, dependency, and test structure, exposed through a connected Graphify MCP server.
Before reaching for grep or reading files, use the Graphify tools your MCP client lists (their exact names and descriptions are in the server's tool list) for what the graph knows and a text search does not:

- find where a symbol, function, or class is defined (instead of grepping for it)
- understand how something works, or where a behavior is handled
- find who calls a function, or what it calls
- see what a change affects (its blast radius) and which tests cover it
- map a file's dependencies and dependents

Fall back to grep or file reads only for what the graph does not model: literal string or comment matches, non-indexed files, or reading a file you have already located.
If no Graphify tools are listed, check the MCP server connection; if it stays unavailable, fall back to grep and file reads.

<!-- graphify-rules-end -->
