# Commands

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
command make blood-test       # blood test over blood/: the Blood plugin SDK and its debug port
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

After changing `go.mod`, run `command make tidy` so `nix/gomod2nix.toml` stays in sync; otherwise `nix build` fails.
Neither `gomod2nix` nor `protoc-gen-go` is on `PATH`: run generators through the devShell, as `nix develop --command make tidy`.
