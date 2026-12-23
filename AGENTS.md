# AGENTS.md

Guidance for coding agents working in this repository.

## Commands

```shell
go test ./...                      # all tests
go test -race ./...                # what checks.go-test runs; the plugin subprocess needs it
go test -short ./...               # skips every test that runs an external tool
go test ./parser -run TestConformanceCorpusParses   # a single test
go test ./parser -run '^$' -fuzz '^FuzzParse$' -fuzztime 5m   # fuzz one target (FuzzLex in ./lex)
go build ./...
govulncheck ./...                  # in the devShell or .#govulncheck; CI's advisory govulncheck job

command make build            # nix build .#
command make test             # go test ./...
command make cover            # go test -coverpkg=./... -coverprofile=cover.profile ./... + go tool cover -func
command make play             # watch examples/nested.tdl; FILE=scratch.tdl VIEWS=all to override
command make demo             # render docs/demo/demo.tape with VHS into docs/demo/demo.gif
command make lint             # nix flake check + golangci-lint + buf + markdownlint
command make check            # nix flake check alone, the fast subset of lint
command make fmt              # nix fmt (treefmt) + buf format
command make update           # nix flake update
command make tidy             # go mod tidy + regenerate nix/gomod2nix.toml
command make generate         # buf generate: proto/ -> ir/ir.pb.go
command make treesitter       # docs/grammar.ebnf -> tree-sitter/grammar.js -> tree-sitter/src/
command make apex             # ANTLR over the Apex grammar -> backend/salesforce/internal/apex/apex_*.go
command make textmate         # docs/grammar.ebnf -> the TextMate grammar and editors/bat/tdl.sublime-syntax
command make features         # testdata/features -> each backend's feature table in docs/
command make skills           # docs/spec.md, the grammar, the prelude, and the versions -> each skill's references/
command make vscode-install   # package editors/vscode and install it into a running VS Code
command make vscode-check     # npm ci, then typecheck and biome check editors/vscode
command make vscode-test      # in `nix develop .#vscode`: the extension in a headless VSCodium
command make dotnet-test      # dotnet test --solution dotnet/Tdl.slnx: the .NET plugin SDK and the csharp backend
command make dotnet-deps      # restore dotnet/ and rewrite dotnet/deps.json, the NuGet lock Nix builds from
command make rust-test        # cargo test over rust/: the Rust plugin SDK and its debug port
command make js-test          # npm ci, then js/'s tests under node --test and bun test
command make js-check         # npm ci, then build js/ (typecheck) and biome check it
command make mutate           # in the devShell: gremlins over the core packages; PKG=./lex for one
command make test-treesitter  # the conformance corpus, run by tree-sitter
command make check-treesitter # treesitter + a diff + test-treesitter, as checks.treesitter runs
```

Prefix `make` with `command` (see the shell autoload note in the global instructions).

Without `-short`, every test that runs an external tool (`tsc`, `node`, `smithy`, `ghc`, `buf`, `likec4`, `cml-check`, `make`, `go`, `biome`, `tdl-gen-csharp`, `tdl-gen-mermaid`, the zod and TypeScript 5 packages on `NODE_PATH`) requires it: a tool missing from `PATH`, or one too old, such as a `tsc` before 7.1 for the content mapper, fails the test and names the tool.
The devShell has them all, and `checks.go-test` runs the suite with them.
`-short` skips those tests, so it is the fast suite without the devShell.
A test finds a tool through `internal/tooltest` (`Require`, `Lookup`, `Need`, `RequireVersion`), never `exec.LookPath` and a skip of its own.

`generate`, `apex`, `treesitter`, `textmate`, and `skills` are file targets, so each reruns only when its inputs are newer.
`tree-sitter/Makefile`, `editors/vscode/Makefile`, `js/Makefile`, and `backend/salesforce/internal/apex/Makefile` hold the targets for their directories; the root delegates to them.
`check-treesitter` passes `-B`, because a fresh checkout gives every file the same mtime and a file target would skip the regeneration the diff is meant to test.
`mutate` runs `tools/mutate`, which runs gremlins once per package with `GOFLAGS=-short`, merges the reports into `mutate.json`, and prints the survivors `mutation/equivalent.txt` does not list; `internal/mutation` reads both.
It mutates `lex`, `parser`, `ast`, `internal/sema`, and `internal/analysis`, and nothing runs it in CI (see `docs/architecture/mutation-testing.md`).
`go run ./tools/mutate -report mutate.json` reprints a report without running gremlins.
Never combine `-race` with `-coverpkg`: every covered statement becomes an atomic the race detector tracks, and the protocompile tests time out.
`checks.go-test` and `checks.go-cover` are two derivations for this reason.
`vscode-install` regenerates the TextMate grammar first, and `install.sh` refuses to run without a bundle built by `make`.

`nix flake check` runs every check the merge gate does but the Windows jobs and Hercules's package builds, and fails on anything `nix fmt` would change; `treefmt` in `flake.nix` says which files each formatter owns.
`.markdownlint-cli2.yaml` lists which markdown files are linted.

After changing `go.mod`, run `make tidy` so `nix/gomod2nix.toml` stays in sync; otherwise `nix build` fails.
Neither `gomod2nix` nor `protoc-gen-go` is on `PATH`: run generators through the devShell, as `nix develop --command make tidy`.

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

## Docs

A change updates the one doc for its area in the same pull request, plus whatever generated docs its tests hold current, such as the feature tables.
`AGENTS.md` changes only when a command, a convention, or a rule an agent must follow changes; it never describes a feature.
`README.md` changes only for installation and usage; what a backend generates lives in `docs/backends/`, whose tables `make features` writes.

`docs/architecture/` is reference: what a built area is meant to be, and why.
New work goes through the skills and the issue tracker:

- a feature or backend: a spec issue (`/to-spec`), broken into ticket issues with blocked-by links (`/to-tickets`);
- a decision that is hard to reverse: an ADR in `docs/adr/` (`/domain-modeling`);
- a term: `CONTEXT.md`.

A phase's pull request closes its ticket.
A spec issue's sub-issues are its phases, and an open ticket is unbuilt work, so write a plan as tickets, never as a `*-plan.md`.
Wanted work with no spec is a `needs-triage` issue.

## Tests and goldens

After any change to lowering or `ir.Dump`, run `go test ./internal/sema -update` and read the diff.
`testdata/conformance/*/source.tdl` must parse and lower to the sibling `ir.golden`; `testdata/invalid/*/source.tdl` must fail with an error containing the sibling `error.golden`.
Adding a directory adds a case; a case holding a `pending` file is skipped with its text as the reason.
Every `.tdl` file in `testdata/conformance/`, `testdata/gen/`, `prelude/`, and `examples/` is canonical: `tdl fmt` prints it back byte for byte.
`testdata/plugin/` holds recorded protocol exchanges, regenerated with `go test ./internal/gen -record`.
A fuzz crasher is committed with its fix under the package's `testdata/fuzz/<target>/`.

Update `docs/spec.md` and `docs/grammar.ebnf` with any grammar or lexer change, then run `make treesitter` and `make textmate` and read the diffs.
After a change to the spec or the prelude, run `make skills`.

After changing `proto/`, run `make generate` and commit the `.pb.go` files, `dotnet/Tdl.Plugin/Generated/`, `rust/tdl-plugin/src/generated/`, and `js/tdl-plugin/src/generated/`.
Field numbers are a compatibility promise to plugins: add fields, never renumber or reuse.
A pull request that must break the schema carries the `buf skip breaking` label.

## Conventions

Whitespace is insignificant and there are no separators: an item ends where the next begins.
Commas are required inside `<...>`, conformance lists, and list literals, and not permitted inside `{ }`.

`where` introduces a constraint block; `requires` introduces class constraints on parameters.

Declaration keywords are reserved.
Modifiers and constraint names (`owned`, `deprecated`, `min`, `max`, `length`, `matches`, `oneOf`, `unique`) are contextual and usable as field names.
A reserved word or contextual modifier followed by `:` is a field name: `include Foo` is an include, `include: Foo` a field.

Identity is conformance to the prelude's `Entity` class, known to the compiler by name.
Which fields identify an entity is a target directive.

A `<...>` argument is a type or a unit.
A bare name is recorded as a type reference and resolved by kind; only an operator (`*`, `/`, `^`) or parentheses makes it a unit.

In a target block, directive names and path segments may be reserved words, and so may a package path segment after `package` or a target block's `for`.
Directive and constraint arguments are parenthesized and comma separated, since the parser knows no name's arity.

Comments survive formatting.
A `///` doc comment attaches to the next declaration; a `//` comment is collected into `ast.File.Comments` and placed by position.

## Review

Copilot code review reads this file; `.github/skills/code-review/` holds the review procedure and per-area invariants, and `do-not-review.md` lists what CI enforces.
CodeRabbit reviews only the tip of a stack, so a lower pull request with no comments may be unreviewed; check the CodeRabbit check, not the thread count.
Check a DeepSource Go style finding against `.golangci.yml` before acting on it.
Triage each CodeQL alert by fixing it, filing a `needs-triage` issue, or dismissing it with a reason.

`main` requires every review thread resolved and no approval.
Reply with what changed, or why nothing did, then resolve.

The one required check is the `required` job in `.github/workflows/ci.yml`; `docs/architecture/nix.md` lists what it needs.
A new check is a flake check, which Hercules runs; a new CI job goes in `required`'s `needs`, not in the ruleset (declared in Pulumi in `UnstoppableMango/vcs`), unless it is advisory, so a newly published advisory blocks no unrelated work.

Pull requests are stacked, and GitHub rebases the rest of the stack on merge; reset local branches from the remote afterwards.
`gh pr merge` and `PUT /pulls/{n}/merge` refuse a stacked pull request.
Use `PUT /pulls/{n}/merge-async`, which returns `{"status":"pending"}` and merges a few seconds later.

## Releases

release-please owns the version.
Never hand-edit a line carrying an `x-release-please-version` annotation, a version in a file `release-please-config.json` lists, or `CHANGELOG.md`.
Two versions are not release-please's:

- `metadata.version` in `tree-sitter/tree-sitter.json`: `tree-sitter generate` copies it into `parser.c`, so a release bump would fail CI's regeneration diff. Bump it by hand with a regeneration.
- `specVersion`: tracks `docs/spec.md`. Never give it the annotation.

The warning that `version.txt` does not exist is harmless.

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
