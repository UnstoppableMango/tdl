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

`nix flake check` runs every check the merge gate does: `nix/gate.nix` holds the race run, coverage, and the lints as checks (see [Nix](#nix)).
Hercules also builds every package but `demo`, and until the cutover in #1187 the Linux Actions jobs stay required too (see [Review](#review)).

`nix fmt` formats Go, Nix, YAML, JSON, TOML, Markdown, protobuf, and TypeScript, and `nix flake check` fails on anything unformatted.

`editors/vscode/src/` and `js/` are the only TypeScript.
Each `package-lock.json` pins TypeScript 7 and Biome, run through `npm run`.
`editors/vscode/biome.json` configures Biome as formatter and linter; treefmt reads it, so a lint finding fails `nix flake check`.
treefmt also runs it over `js/**/*.ts`, but for the generated code, and `npm/**/*.js`, the npm package's shim.
`js/biome.json` carries the same formatter settings and refuses Bun-only imports.
Biome's JSON formatter is off, because jsonfmt owns JSON.

`.markdownlint-cli2.yaml` lists which markdown files are linted, so a bare `markdownlint-cli2` checks what CI checks.
Files with no formatter: the five Makefiles, the ANTLR grammars in `backend/salesforce/internal/apex/grammar/`, `.editorconfig`, `.gitattributes`, `docs/grammar.ebnf`, `docs/notation.ebnf`, `.github/skills/**/SKILL.md` and `skills/**/SKILL.md` (mdformat would break the frontmatter), `.graphifyignore`, `docs/demo/demo.tape`, `docs/demo/demo.bash`, `tree-sitter/corpus.sh`, `editors/vscode/install.sh`, `nix/vendor-modules.sh`, `nix/sbom.jq`, `backend/typescript/outline.js`, `tree-sitter/src/scanner.c`, and everything in `dotnet/` but `deps.json`.
rustfmt formats `rust/`, but for `Cargo.lock` and the generated code.
`internal/ebnf` lints the two grammars instead, and their column alignment is deliberate.
Also excluded from formatting: `*.tdl` (until `tdl fmt` is wired in, #1308), generated files, and `.claude/`.

After changing `go.mod`, run `make tidy` so `nix/gomod2nix.toml` stays in sync; otherwise `nix build` fails.
Renovate does the same for its own updates through the `gomod2nix` preset in `.github/renovate.json`.

Neither `gomod2nix` nor `protoc-gen-go` is on `PATH`.
Run generators through the devShell: `nix develop --command make tidy`, and `buf generate` inside `nix develop` or with `PATH="$(go env GOPATH)/bin:$PATH"`.

## Nix

`nix/` holds the packaging:

- `cmd.nix`: the CLI. `meta.mainProgram` is what `lib.getExe` reads, since the package installs sixteen binaries and links `tdl-gen-csharp` and `tdl-gen-mermaid` beside them (`TestPackagedBackendsShip`).
  It also installs bat's syntax as `share/bat/syntaxes/tdl.sublime-syntax`.
- `go-src.nix`: the sources the Go derivations read, so a change to a file no Go build or test reads, such as `CONTEXT.md`, `AGENTS.md`, or `.github/`, rebuilds none of them (#1690).
  `build` holds `go.mod`, `go.sum`, every `.go` file but tests, `tools/`, and `testdata/`, and every `go:embed` target, so a new embed outside it fails the build; `lint`, for `checks.golangci-lint`, adds the tests, `tools/`, and `.golangci.yml`; `test`, for `checks/go.nix`, is the repository without the files it lists, so a test reading one of them fails `checks.go-test`.
- `vscode-extension.nix`: the editor extension (see [VS Code](#vs-code)).
- `gmk.nix`: `tdl-gmk`, `cmd/tdl-gmk` built as the GNU make loadable object `lib/tdl.so`, with gnumake's header for cgo; `checks.gmk` loads it into make.
- `portable.nix`: `tdl-portable`, `tdl` and `tdl-gen-typescript` for linux, darwin, and windows, amd64 and arm64, cross-compiled with `CGO_ENABLED=0` into `<goos>-<goarch>/`, `.exe` on windows, for release assets and npm (#1385, #1432).
  The linux binaries are static; the darwin ones link only `libSystem`, as every Go binary on darwin does.
  `vendor-modules.sh` writes the `vendor/modules.txt` gomod2nix leaves out, so each binary's build info names the modules it links.
  `packages.default` links against the store's glibc loader, so it does not run outside Nix.
  `dontFixup` keeps the build platform's `strip` off the darwin/arm64 binaries, which the Go linker signs.
  `checks.tdl-portable` checks each binary's format and static linking, allows only the store paths nixpkgs' Go patches in as zoneinfo and `/etc/protocols` fallbacks, and runs the binary for the checking system over the smoke model.
- `npm.nix`: `packages.npm`, the nine npm packages packed as tarballs: `@unmango/tdl` from `npm/tdl/`, `@unmango/tdl-typescript`, the content mapper's manifest, from `npm/tdl-typescript/`, `@unmango/remark-tdl-mermaid` from `tdl-js`'s build, depending on `@unmango/tdl` at the flake's version, and one `@unmango/tdl-<os>-<cpu>` per `tdl-portable` target, with npm's `win32` for windows, written with `jq` around its two binaries and `tdl-gen-mermaid`'s portable one, with `os` and `cpu` set, which `@unmango/tdl` names in `optionalDependencies` at the flake's version.
  The build fails if any of the three `package.json`s' version, which release-please bumps, is not the flake's.
  `npm/tdl/tdl.js` is the `bin`: it finds the platform package through `lib/resolve.js`, exported as `@unmango/tdl/resolve` for `@unmango/tdl-typescript`, and runs its binary with the package's `bin` first on `PATH`, so `tdl` finds `tdl-gen-mermaid`, passing through arguments, stdio, and the exit status. No package has an install script.
  The shim sits beside `package.json` because `.gitignore` ignores every `bin/`.
  `checks.npm-tdl` installs `@unmango/tdl`, the checking system's platform package, and `@unmango/tdl-typescript` offline with `--ignore-scripts`, then runs `tdl version`, `tdl gen` over the smoke model for `typescript` and `mermaid`, `tdl-gen-typescript` through the resolver, and the remark plugin's transformer, which finds `tdl` the same way, and reads the mapper command from `@unmango/tdl-typescript`.
- `release.nix`: `packages.release`, the release assets: `tdl_<version>_<os>_<arch>.tar.gz` per linux and darwin `tdl-portable` target, and `tdl_<version>_windows_<arch>.zip` per windows one, which adds `completions/tdl.ps1`, each holding both binaries, `tdl-gen-mermaid`'s portable one, `LICENSE`, `README.md`, and `completions/` written by the build platform's `tdl`, plus `SHA256SUMS`.
  It also writes `tdl_<version>.cdx.json`, a CycloneDX SBOM `cyclonedx-gomod bin` reads from each binary's build info, merged across binaries and targets by `sbom.jq`, with no timestamp or serial number, which `SHA256SUMS` names.
  Members are sorted, owned by root, dated `SOURCE_DATE_EPOCH`, and gzipped without a name, so two builds give the same `SHA256SUMS`.
  `checks.tdl-release` holds every tarball to one file list and every zip to another, checks the SBOM names the `tdl` module, verifies the sums, and runs the checking system's `tdl`.
  The `assets` job uploads the provenance bundle beside them as `tdl_<version>.intoto.jsonl`, the suffix Scorecard's Signed-Releases check reads, and `SHA256SUMS` does not name it.
- `dotnet.nix`: the .NET plugins, built with `buildDotnetModule`, which runs their tests only under `withTests`, as `checks.dotnet-sdk` sets it, so a fixture change leaves `tdl` alone (see [.NET SDK](#net-sdk)): `tdl-gen-csharp`, compiled with Native AOT and linked by `stdenv.cc`, and the SDK's debug port, a self-contained single file.
  The same csproj packs as the nuget.org tool in `dotnet-tool.nix`.
  On darwin the AOT link names the Swift runtime and ICU, so `swift` and `darwin.ICU` are build inputs there, as in nixpkgs' own dotnet `aot` test.
- `dotnet-tool.nix`: `tdl-gen-csharp-tool`, `Tdl.Gen.CSharp.<version>.nupkg`, the same project packed as a framework-dependent .NET tool for nuget.org (#1492), with no runtime and `-p:PublishAot=false`, since AOT pins the runtime patch the package asks for.
  `checks.dotnet-tool` installs it with `dotnet tool install --tool-path` from its folder alone, with no network, and holds what `tdl gen` writes for the smoke model through the tool's shim, and every diagnostic, to what the AOT plugin writes.
- `rust.nix`: `tdl-rust`, the Rust workspace built with `rustPlatform` from `rust/Cargo.lock`, which runs its tests (see [Rust SDK](#rust-sdk)); it installs only `tdl-gen-rust_debug`, which `cmd.nix` does not ship.
- `js.nix`: `tdl-js`, the JS workspace built with `buildNpmPackage` and `importNpmLock` from `js/package-lock.json`, which runs its tests under node only under `withTests`, as its checks set it (see [JS SDK](#js-sdk)); it installs `tdl-gen-js_debug` and `tdl-gen-mermaid` as node scripts, which nothing ships, and the remark plugin's build, which `npm.nix` packs.
- `mermaid.nix`: `tdl-gen-mermaid`, the mermaid plugin as a Bun single executable: `bun build --compile` over `tdl-js`'s build, written into nixpkgs' own `bun` so it runs under Nix, which `cmd.nix` ships.
  `passthru.portable` cross-compiles it for the six `tdl-portable` targets into `<goos>-<goarch>/`, each written into that platform's official Bun release, fetched by hash for `bunVersion` and bundled by that version's release for the build platform, so a nixpkgs update leaves them alone.
  The linux ones need the system's glibc, unlike the Go binaries; `dontFixup` keeps strip and patchelf off them, since the bundle is a section of the executable and bun signs the darwin ones.
  `checks.tdl-gen-mermaid` runs the shipped one and this system's portable one, its loader pointed into the store, through `tdl gen` over the smoke model.
- `protoc-gen-buffa.nix`: buffa's protoc plugin, which nixpkgs lacks, fetched from crates.io by hash, for `make generate` and `checks.generate`.
- `tree-sitter-tdl.nix`: the grammar's Python binding in `tree-sitter/bindings/python/`, for graphify (see `docs/architecture/graphify.md`); the overlay adds it to every Python package set, and `checks.tree-sitter-tdl` runs its tests, which parse the prelude.
  The binding, `pyproject.toml`, and `setup.py` are `tree-sitter init` output with the highlights query exposed, the tests extended, and `scanner.c` listed with the sources so a source distribution carries it.
- `zod.nix`: the `zod` npm package, fetched by hash, for `checks.gen-zod` and the devShell's `NODE_PATH`.
- `demo.nix`: renders `docs/demo/demo.tape`, the README's GIF, with VHS. It is a package and not a check, since it runs a browser.
  The tape's `cat`, from `docs/demo/demo.bash`, highlights everything with bat, TDL through the syntax the `tdl` package installs.
- `gate.nix`: the checks that make `nix flake check` the merge gate (#1187).
  Hercules reads a `ci.nix` or `nix/ci.nix` as its non-flake entry point in place of `herculesCI`, so neither name may exist.
  `checks.go-test` runs `go test -race ./...` with every tool the tests run on `PATH`, `packages.plugins` included, and the zod and TypeScript 5 packages on `NODE_PATH`; `checks.go-cover` writes the `-short` coverage profile to `$out/cover.profile`, a separate run, since `-race` with `-coverpkg` timed the protocompile tests out.
  Both, `checks.golangci-lint`, and `checks.treesitter` (the grammar regenerated with the treesitter devShell's CLI must be what is committed, and `tree-sitter/corpus.sh` passes) run through `checks/go.nix`: the module with gomod2nix's vendored modules and no network.
  `checks.biome` runs nixpkgs' Biome over `editors/vscode` and `js` with each one's `biome.json`, since the lock's Biome is a binary linked for a loader the sandbox lacks; building `vscode-tdl` and `tdl-js` typechecks both.
  `checks.markdownlint` reads `.markdownlint-cli2.yaml`, and `checks.tdl-release-reproducible` builds `packages.release` twice and compares `SHA256SUMS`.
- `tsc.nix`: tsc 7.1.0-beta from the registry's platform packages, for the content mapper's test; drop it once nixpkgs' `typescript` reaches 7.1.
- `cml-check.nix`: `backend/contextmapper/testdata/cmlcheck` compiled against `context-mapper-cli`'s jars, from `unmango/pkgs`.
- `hercules.nix`: settings for `flakeModules.ci` from the `mangonix` input (UnstoppableMango/nix), which writes `herculesCI` on `herculesCI.ciSystems` alone (x86_64-linux, from the `systems` input).
  `onPush.default` builds the checks and every package but `demo`, and no devShell.
  `onSchedule.nightly`, at 04:00 UTC, builds `demo` and every devShell, so vhs and the editors stay out of a pull request's fetch, and a Hydra failure in them blocks nothing; its result shows only on Hercules.
  `perSystem.ci.fixup.steps` become `apps.renovate-fixup`, which `.github/workflows/renovate-fixup.yml` runs on each Renovate branch; the first step runs in `devShells.fixup`, which holds only what it runs.
  They regenerate `nix/gomod2nix.toml`, `dotnet/deps.json`, the protobuf code, and both derived grammars.
  It is not `nix/ci.nix`, since Hercules evaluates a file by that name in place of the flake.
- `overlay.nix`: names both packages and composes gomod2nix's overlay, so a consumer adding it also gets `buildGoApplication` and `mkGoEnv`.
- `hm-module.nix`: the home-manager module.
- `flake-module.nix`: the flake-parts module a consuming project imports.
- `default.nix`: the flake-parts module `flake.nix` imports; exports the overlay, the modules, and the packages.

`flake.nix` holds the inputs, the devShell, the treefmt configuration, and `version`.
`perSystem` imports nixpkgs with the overlay and reads `packages.default` and `packages.vscode-tdl` back out of it, so `nix build .#` takes the same path a consumer does.

`hm-module.nix` declares `programs.tdl`.
`enable` adds `package` to `home.packages`; `vscode.enable` (default `programs.vscode.enable`) adds `vscode.package` to the profiles in `vscode.profiles` (default `[ "default" ]`); `bat.enable` (default `programs.bat.enable`) adds the package's syntax to `programs.bat.syntaxes`.
Both packages default to `pkgs.tdl` and `pkgs.vscode-tdl` through `mkPackageOption`, so the module needs no flake input.
It is exported as `homeModules.default` and `homeManagerModules.default`, each with a `tdl` alias.
`checks.hm-module` evaluates a minimal configuration and asserts both packages land where the options say; it uses `allowUnfree` because `programs.vscode.enable` evaluates the editor.

`flake-module.nix` declares `perSystem.tdl`.
`enable` defaults to `src != null`, so setting `src` turns the module on and `enable = false` turns it off.
It defines one check per property a model should hold: `tdl-check` parses and lowers, `tdl-fmt` runs `tdl fmt --check`, and `tdl-gen` runs `tdl gen --verify`.
Under `devShell.enable`, off by default because `make.package` defaults to `pkgs.tdl-gmk`, which only the overlay provides (#1401), it also defines `devShells.tdl` for `inputsFrom`, which under `make.enable` exports `TDL_GMK` from its `shellHook`, since `inputsFrom` drops a shell's variables, and carries nixpkgs' `gnumake`.
Each check is one invocation over all files.
`files` is a list of strings relative to one `src`, because a `path` is copied into the store alone and an `include` would stop resolving.
`gen.files` is separate and empty by default, because `tdl gen` fails on a file with no target block.
It is exported as `flakeModules.default` with a `tdl` alias.
`checks.flake-module` evaluates a consumer flake against `testdata/conformance/entity` that sets `src` but not `enable`, asserts it defines exactly `tdl-check` and `tdl-fmt`, and builds them, without `tdl-gen`, which needs generated output on disk; a second consumer, on nixpkgs without the overlay and with `package` set, defines and builds the same checks; a third sets `devShell.enable` and builds `devShells.tdl` and a shell pulling it in with `inputsFrom`; it also asserts that `enable = false`, or setting nothing, defines no check or shell.
It also asserts that `post.packages`, the commands `tdl.toml`'s `[post]` table names, reach the `PATH` of `tdl-gen` and `devShells.tdl`.

## Architecture

TDL is a language for describing domain models: entities, values, enums, newtypes, classes, and collections.
It has no expressions, control flow, or runtime.
This repository holds the specification and the reference implementation.

The parser reads the whole grammar, and the conformance corpus lowers to `ir` with no diagnostic.
Lowering is complete but for #1215: a dependency's block-scope target directives reach its `ir.Import`, and its declaration-level directives reach the `ir.Extern` naming the declaration; a transitive dependency's do not, and two dependencies are never compared.
The plugin protocol in `docs/architecture/plugins.md` is complete.

### Front end

- `lex`: hand-written lexer.
  Positions start here and flow through the AST as `ast.Position`.
  Regex literals are scanned only on request via `RescanRegexAt`, because `/` is also unit division.
  `table.go` exports `Keywords`, `Punctuation`, `Lookup`, and the `*Pattern` constants so tools derived from the grammar read what the lexer accepts.
- `parser`: recursive descent producing `*ast.File`.
  Errors accumulate in an `ErrorList`; `syncTop` resynchronizes at the next declaration.
- `ast`: parse tree mirroring the source, names unresolved.
  `ast.Fprint` is the canonical formatting used by `tdl fmt`.
  Every node is an `ast.Node`: `Pos` is where its first token starts and `End` is just past its last, from the lexer's `Token.End`; a block's closing brace is `Rbrace`.
  A doc comment and a `deprecated` modifier come before `Pos`.
  `ast.Inspect` walks a tree in source order as `go/ast.Inspect` does, and `TestChildrenCoverEveryField` keeps `ast.Children` in step with the node types.
- `internal/ebnf`: linter for `docs/grammar.ebnf` and `docs/notation.ebnf`, built on `golang.org/x/exp/ebnf`.
  It also checks every quoted terminal against `lex`, and reports unterminated comments and strings itself because the library's scanner prints them to stderr.
- `internal/treesitter`: emits `tree-sitter/grammar.js` from the grammar.
  Rule names are snake_case, a hidden production gets a leading underscore, an inline one is substituted into its callers, and rules keep source order.
  `tools/treesitter` runs it.
  `tree-sitter/src/` is committed output of `tree-sitter generate`, except `scanner.c`, which is hand-written and produces `regex_lit` from `valid_symbols` the way the parser calls `lex.RescanRegexAt`.
- `internal/textmate`: emits `editors/vscode/syntaxes/tdl.tmLanguage.json` from the grammar, since VS Code highlighting is TextMate, and the same rules as `editors/bat/tdl.sublime-syntax` for bat, which reads only sublime-syntax.
  See [TextMate grammar](#textmate-grammar).
  `tools/textmate` runs it.

### Middle

- `internal/sema`: ast to ir.
  Declaration table, interned type and unit tables, sugar lowering, scopes, recursion rules, and the import graph.
  `units.go` runs first, because a unit may be written after one deriving from it and a type argument naming a unit needs its reduction.
  It touches no filesystem: a `Loader` supplies imports, `FSLoader` for real files and `MapLoader` in tests.
  `refs.go` records every name resolution when `WithReferences` is set, for the language server, by hooking the places lowering already resolves names.
  Private.
- `internal/unlower`: ir to ast, the reverse of `sema`, for reverse backends.
  It writes the model's own declarations and leaves to lowering what lowering computes: inherited constraints, mixin fields, struct kinds, and a class directive's expansion.
  `TestCorpusLowersBack` holds it to lowering the printed corpus back to an equal model.
- `ir`: the resolved model backends consume.
  `ir.pb.go` is generated from `proto/tdl/ir/v1/ir.proto`; `model.go` holds hand-written lookups, and `WithoutPositions` clears positions so `proto.Equal` compares two models.
  Three interned tables, each its own ID space: `Decls`, `Types`, `Units`.
  A unit is interned on its base dimensions, so `decimal<N>` and `decimal<kg*m/s^2>` are one entry in `Types`; `UnitDef` is the declaration and `Unit` what it measures.
  `proto/` and `ir/` are the public compatibility surface.
- `prelude`: the standard prelude, in TDL, embedded with `go:embed`.
  `sema` loads it beneath every file and merges its declarations untagged.
  Lowering knows the sugar's spellings (`List`, `Option`, ...) but not their meaning, so the prelude is replaceable.
- `plugin`: the backend wire protocol, generated from `proto/tdl/plugin/v1/plugin.proto`, plus the framing codec.
  Public.
- `internal/analysis`: what every backend serving one target would otherwise compute, sent in `plugin.Request.Analysis`: each type table entry resolved to the prelude's shapes with aliases expanded, or refused with a reason; and per declaration, whether it is the prelude's, what it names, its enum discriminant, its newtype chain's end, and the words of its names.
  `emit` reads it, and derives it when a request carries none.
  `Scope` cuts a model down to one target's block and directives, which is all a request carries.
  It also reads each constraint (`constraints.go`) and, under a backend's declared `Numbering`, numbers every field and variant (`numbers.go`); `emit.Length`, `Pattern`, `ConstraintText`, and `Session.Numbers` share that code, and `Session.NumbersIn` reads the numbers a request carries.
  `Request` builds every request a host sends, returning a length that can never hold or a refused pin as errors to report before the backend runs, and renaming a block directive in a deprecated spelling (`host.Rename`).
  Under an `annotate` directive it also carries the model as TDL (`source.go`), which `emit`'s annotation helpers read; `Imported` lowers an import response that returns TDL source instead of a model.
- `internal/gen`: the compiler side of the plugin protocol: the backend registry, request building, and running a target through `internal/output`.
  `run.go` reuses a nondeterministic backend's output while its request hashes the same (`hash.go`, ADR-0002).
  `deps.go` adds to such a backend's request, before hashing, each extern's declaration and the files each dependency's own block for the target last wrote, so regenerating a dependency regenerates its dependents.
  `post.go` runs the commands a target block's `post` directive names, through `tdl.toml`'s `[post]` table, over each returned file before anything is compared or written.
  It runs `internal/host`'s checks over a temporary copy of the output directory as the run would leave it before anything is cleaned, written, or marked; a verify run or reused output runs none.
  `internal/gen/echo` is a test backend that writes a model as JSON and imports it back; it is not compiled into `tdl`.
- `internal/output`: the output directory (see `CONTEXT.md`'s Output): every path check below it, its marker `.tdl-output`, and the reused output the marker records.
  A `Dirs` per `tdl gen` invocation opens each directory once as an `os.Root`, so `--clean` empties it once and `Orphans` lists, after a verify run, what nothing would write any more.
  `Dir.Plan` refuses a response's bad paths before anything is written; `Dir.Commit` cleans, writes, and replaces the marker in one rename, recording reused output only when every file landed.
  `Dir.Stale` compares digests on disk, for a verify run and for reused output alike.
- `internal/host`: what a host does around a backend, importing none, so a backend hosting itself can use it.
  `loss.go` declares the loss codes, which `emit` re-exports, so `tdl`'s completion lists them too.
  `check.go` holds every directive to its backend's `DirectiveSpec` (arity, kinds, placement, allowed values, repeats) before the backend runs, so a backend need not check them itself; `Directives` holds the specs of those `tdl` reads itself for every target, `post` and `check`, and `out` is never checked.
  `Renamed` maps a deprecated block directive to its new name, `roundtrip` to `annotate` for one release; `CheckDirectives` warns about the old spelling and checks it as the new, unless the backend still declares the old one or does not declare the new.
  `Silence` drops warnings with an allowed loss code.
  `ImportFiles` (`walk.go`) expands a directory argument to `tdl import` into the files a backend's import patterns match.
  `command.go` resolves a `post` or `check` directive's names through their `tdl.toml` table and splits each command line into words; `checks.go` runs the commands `check` names over a temporary copy of the files beside the output directory, which the delegated backend also does between attempts.
- `internal/config`: reads the nearest `tdl.toml` above a file; only its `[lossy]`, `[post]`, and `[check]` tables so far.
- `internal/makefn`: what the make functions in `cmd/tdl-gmk` return, `Files` and `Imports`, kept out of the plugin so they test without make.
  `cmd/tdl-gmk` is behind the `makeplugin` build tag, since a `main` package built with `-buildmode=c-shared` links against symbols only make defines; `go build ./...` and the linters never see it.
- `internal/cli`: cobra commands (`ast`, `check`, `fmt`, `gen`, `import`, `ir`, `lsp`, `play`, `request`, `skills`, `tokens`, `version`). See [CLI](#cli).
- `internal/lsp`: the language server. See [Language server](#language-server).
- `cmd/tdl`: main.

### Backends

`backend/internal/emit` holds what every generator shares, reading `internal/analysis` through the request: which declarations belong to the model, reading one target's directives, positioned warnings, case helpers, `Numbers` for field numbering, `Cascade` (skip every declaration naming a skipped one), and `Resolve`, which expands a type reference to the prelude shape or declaration it names.
It also holds the rules more than one target reads: the JSON wire convention (`Discriminant`, `Tag`, a variant's wire value from the `wire` directive every JSON backend declares, and `CheckTags`, which refuses two variants one wire value; `Key`, a field's JSON key from the same directive, and `Property` and `WarnPropertyName`, for a target whose properties are JSON keys, where a field's `name` still renames the property but warns), `Length` and `Pattern` for the `length` and `matches` constraints, `Narrow`, the narrowed type (a literal union or a tuple) a target with literal and tuple types writes for a `oneOf`, a small integer range, or a list's small exact length, `ECMAScript`, which prints a parsed pattern so a JavaScript engine matches what RE2 does, `ECMAScriptSource`, the same as a RegExp's source for JSON Schema's `pattern`, `NeedsUnicode`, whether that source reads differently without the `u` flag, `Backtracks`, which refuses a pattern shape a backtracking engine takes exponential time on, `Surrogates`, which refuses a pattern naming a code point only JavaScript can see, and `PlanInterfaces`, the class plan for a target that writes a class as a nominal interface.
`Resolve` refuses type parameters and arguments, since only Go generates generics.
`backend/internal/irtest` builds `*ir.Model` values for backend tests, seeded with the prelude and the `Entity` class.

Every backend reports what it cannot generate as a positioned warning rather than emitting something wrong, and skips a declaration that names a skipped one, so its output compiles.

- `backend/golang` (`go`): one file per declaration, or one file for the whole target that a `file` directive in the target block names.
  `types.go` maps IR types to Go and walks types itself, since `Resolve` refuses type parameters.
  `generics.go` maps type parameters and infers `comparable` for map keys; `classes.go` makes a class an interface with one unexported marker method; `validate.go` turns `where` constraints into `Validate`; `json.go` writes the JSON wire convention under a `json` directive, each field's `json` tag holding its `wire` key, and import reads a tag holding only another key back as `wire`; `wire.go` declares, under `json`, a `Duration` type writing a `duration` as the convention's ISO 8601 string; `foreign.go` maps a declaration to another package's type, and an extern to the type its dependency's `go` block generates.
  An enum with no variant fields is a string type with constants holding the variants' wire values; otherwise a sealed interface with a struct per variant.
  `decimal`, `uuid`, and `date` map to placeholders unless a `foreign` directive names a type.
  A `key` directive becomes a `Key()` method, returning a `<Name>Key` struct for several fields.
  It imports: `reverse.go` reads a package with `go/parser`, taking constraints back from `validate`'s messages and keys from `Key`; `annotate.go` writes the loss warnings and, under `annotate`, `//tdl:` comment directives, carrying a declaration whole where reading the unannotated files back misses something.
  `Normalize` is its normal form for the round-trip corpus.
  See `docs/architecture/go-backend.md`; #1191 tracks the remaining phases.
- `backend/protobuf`: `.proto` files in the directories the package spells, named for its last segment unless a `file` directive says otherwise.
  Proto3 unless an `edition` directive names one; under an edition, `T?` carries no `optional`.
  A fielded enum is a message holding a oneof of per-variant messages; a newtype expands to its base.
  A `oneof` field directive inlines its enum's single-field variants, and an enum used only that way is not emitted.
  `number` pins a number and unpinned members take the lowest free one; `reserved` writes a `reserved` statement, and a pin on a reserved number or name is refused.
  Target-block `import` adds an import to every file; `option` writes a field, value, or statement option.
  A type tagged `service` becomes a service; its fields apply primitives tagged `rpc`, with arguments in a `stream`-tagged primitive streamed.
  `format.go` lays out every file with protocompile's printer under its `Legacy` preset, which reproduces `buf format`, so formatting the output changes nothing.
  Tests compile every response with `bufbuild/protocompile`, and `TestOutputIsBufFormatted` runs `buf format -d`.
  It imports: `reverse.go` reads files compiled by `compile.go` into an `ast.File` and lowers it, and `annotate.go` writes the loss warnings and, under `annotate`, the options `tdl/annotations.proto` declares.
  `Normalize` is its normal form for the round-trip corpus.
- `backend/thrift`: one `.thrift` file per model under `namespace *`, in dependency order.
  A fielded enum is a union of per-variant structs; a newtype is a `typedef`; field ids come from `emit.Numbers`.
  Tests parse and resolve every response with thriftgo.
  It imports one file: `reverse.go` reads thriftgo's AST, which has no positions, so `locate` scans the source for each definition's keyword; `annotate.go` writes the loss warnings and, under `annotate`, `tdl.*` annotations, encoding a value so thriftgo's partial unescaping reads it back.
  `Normalize` is its normal form for the round-trip corpus.
- `backend/smithy`: one Smithy IDL 2.0 file per model.
  Each list or map a field holds becomes a named shape (`LineItemList`, `StringLongMap`); a shadowed prelude shape is written `smithy.api#`.
  Non-optional fields are `@required`, and an optional element makes a collection `@sparse`.
  `shapes.go` is the shape model both directions share: generating builds shapes and renders them, and import reads them from the CLI's JSON AST.
  Tests run `smithy validate` unless `-short`; `checks.gen-smithy` always does.
  It imports: `reverse.go` runs `smithy ast` from `PATH` and reads the JSON, which has no positions, so `locate` scans the source for each shape's statement; without the CLI import fails, and its tests skip only under `-short`.
  `annotate.go` writes the loss warnings and, under `annotate`, `metadata tdl` and a `tdl#source` trait on each declaration whose shapes the reader does not read back as it.
  `Normalize` is its normal form for the round-trip corpus.
- `backend/graphql`: one schema per model, output types only.
  Primitives GraphQL lacks, including 64-bit and unsigned integers, become custom scalars declared on use.
  A fielded enum is a union of object types; a fieldless variant gets `_: Boolean`; a map is a warning.
  It imports one file: `reverse.go` reads gqlparser's schema document, taking the package from the file's name; `annotate.go` writes the loss warnings and, under `annotate`, `@tdl` directives, which the schema then defines.
  Tests validate every response with `vektah/gqlparser`.
- `backend/typescript`: one `.ts` file per model of JSON wire types, with no runtime code but a newtype's constructor under `construct` or `brand`.
  A set is an array, a map a `Record`, unrepresentable primitives a string, a newtype a plain alias, or under `brand` one intersected with a brand keyed by its qualified name, which import reads back.
  A fielded enum is a union discriminated on `kind`, renamed by a `discriminant` directive.
  `construct.go` writes the constructor, a function named for the newtype that casts its base and throws a `RangeError` for each constraint the type cannot state, `matches` only under `patterns`; import reads one back as a `construct` directive.
  An extern is imported with `import type`, through `backend/internal/ts`'s `imports.go`: from the module a `foreign` directive names, or from its dependency's file by a path relative to this one, which both blocks' `out` directives place.
  A narrowed type from `emit.Narrow` is written as a literal union, which warns only that it reads back as `oneOf`, or a tuple, which import reads back as a list with its `length`.
  Tests run `tsc --noEmit --strict` unless `-short`; `checks.gen-typescript` always does.
  It imports one file: `reverse.go` runs the embedded `outline.js` under `node` with TypeScript 5's compiler API, `lib/typescript.js`, from `tsc`'s package on `PATH` or a `typescript` package on `NODE_PATH`, since TypeScript 7's native `tsc` has none, and reads the JSON outline it writes; without both, import fails, and its tests skip only under `-short`.
  `annotate.go` writes the loss warnings and, under `annotate`, JSDoc `@tdl` tags, carrying a declaration whole where it loses anything.
  `Normalize` is its normal form for the round-trip corpus.
  `mapper.go` is a TypeScript 7.1 content mapper, served by `tdl-gen-typescript content-mapper`: tsc sends it a `.tdl` file and it lowers the file and returns the module this backend writes, importing an extern from its `.tdl` file; `TestMapperUnderTsc` runs a tsc of 7.1 or later, through `npm/tdl-typescript/` as it ships.
  See `docs/architecture/typescript-content-mapper.md`.
- `backend/zod`: one `<package>.zod.ts` module per model of Zod schemas, each a `const` and a same-named `type` inferred from it, parsing the JSON wire convention `typescript` types.
  It shares the primitive mapping, names, property quoting, and the extern import path with `typescript` through `backend/internal/ts`.
  A struct is a `z.object`, or `z.strictObject` under `closed`; a fieldless enum a `z.enum`, a fielded one a `z.discriminatedUnion` of variant objects; a newtype a schema of its base branded with its qualified name, and an alias is expanded.
  `T?` is `.exactOptional()`, a set an array refusing duplicates through the module's `unique` helper, and `decimal` and `instant` are helpers too, each declared only when used.
  A field naming a declaration written later, its own, or a lazy newtype is a getter with its return type written; a newtype whose base is written later is a `z.lazy` with its type written.
  A default is `.prefault()`, which parses it through the schema, checked in `defaults.go` against the rules Zod would apply and the constraints, so one it would refuse warns and is not written rather than failing every parse.
  A `foreign` directive imports a schema in place of a declaration or an extern, and an extern otherwise comes from its dependency's `zod` block, as in `typescript`.
  A narrowed type from `emit.Narrow` is a `z.enum`, a `z.literal`, an enum's `.extract`, or a `z.tuple`, inferring what `typescript` writes.
  `checks.go` writes every other standard constraint as a check (`.min()`, `.max()`, the `codePoints` and `size` refines, `unique`): on a newtype's own schema, or on a schema of a constrained field's own, `LineItemQuantity`, named for its struct and field or by a `newtype` directive, and branded with both; a `oneOf` argument another constraint excludes warns and is left out.
  The `structural` target-block directive writes no brands and keeps every check and name.
  A `matches` is `.regex()` with a module constant printed by `emit.ECMAScript` (`patterns.go`), only under the `patterns` target-block directive; without it, or for a pattern `emit.Backtracks` or `emit.Surrogates` refuses, it warns.
  Phases 1, 2, and 3 are built, and #1230 tracks the rest: units, generics, and classes warn.
  Tests run `tsc --strict --exactOptionalPropertyTypes` over every response and parse JSON with it under `node`, when `tsc`, `node`, and a `zod` package on `NODE_PATH` are found; the devShell sets `NODE_PATH` from `nix/zod.nix`, and `checks.gen-zod` always runs them on the smoke model.
  An agreement test, under `structural`, holds every inferred type and `typescript`'s type for the same declaration assignable to each other.
- `backend/jsonschema`: one `.schema.json` document per model, every declaration under `$defs`.
  A fielded enum is a `oneOf` discriminated on `kind`, as in TypeScript; a newtype is a definition with its own constraints, and a base newtype is a `$ref`.
  `where` constraints become keywords (`minimum`, `pattern`, `minLength`, ...) chosen by what the constrained type holds, and one with no keyword warns.
  A `matches` is printed by `emit.ECMAScriptSource` for a validator's `u` mode; under a dialect that does not ask for it (draft-07, OpenAPI 3.0 and 2.0) one reading differently without it warns under `lossy.constraint`, and one RE2, `emit.Surrogates`, or `emit.Backtracks` refuses warns and is not written.
  Tests compile documents with `internal/schematest.Engine`, which reads the printer's ECMAScript-only escapes back into RE2.
  `draft` picks 2020-12 or draft-07, `root` names the declaration the document validates, `id` sets `$id`, and `closed` refuses undeclared properties.
  Tests compile every response with `santhosh-tekuri/jsonschema` and validate instances against it; `checks.gen-jsonschema` runs `check-jsonschema`.
  The definitions come from `backend/internal/jsonschema`, shared with `openapi`; a `Dialect` there states what differs between the documents the two write.
- `backend/openapi`: one OpenAPI document per model holding schemas and an empty `paths`, YAML by default or JSON under `format("json")`.
  `openapi` picks the version: `3.1` (the default, JSON Schema 2020-12), `3.0` (`nullable`, no `$ref` siblings), or `2.0` (`definitions`, `x-nullable`).
  A fielded enum is a `oneOf` of one component per variant with a `discriminator`; 2.0 has no `oneOf`, so there it warns and is skipped.
  `title` and `version` set `info`; `name`, `discriminant`, and `closed` mean what they mean in `jsonschema`.
  Tests validate every response against the OpenAPI Initiative's schema for its version, vendored in `backend/openapi/testdata/`; `checks.gen-openapi` runs `vacuum lint` on all three versions.
- `backend/nix` (`nix`): one `<package path>.nix` per model, or the file a `file` directive in the target block names: `{ lib }:` binding every declaration in one `let` and returning the set of all but the aliases, `lib.types` option types whose values are the JSON wire convention.
  A struct is `struct`, a submodule the file declares whose value leaves out an unset `T?`, which `optional` marks, and under `open` it takes undeclared attributes through a `freeformType`; `T | null` is `nullable`, a `nullOr` with no empty value, so it must be set.
  `after` wraps a type's merge, through `merge.v2` and `substSubModules`, for `struct` and `set`; a struct reached from itself is `opaque` where it is named, so option docs end.
  A fieldless enum is `types.enum` of its wire values, a set is `set`, a `listOf` whose merged value refuses duplicates, and a map `attrsOf`, or `keyed` when its key is a string's wire form or a fieldless enum; any other key warns under `lossy.collection`.
  A primitive JSON writes as a string is a `strMatching` its wire form, and `uint64` warns under `lossy.primitive`.
  A newtype is its base under its own `name` and `description` (`lossy.newtype`), and a reference written through an alias names the alias's binding, which `emit.Ref.Alias` carries.
  A fielded enum is `taggedUnion`, which picks a variant's `struct` by the discriminant, renamed by `discriminant`, and delegates the merge to it; each variant's discriminant option is an `enum` of its one wire value.
  A default is the option's `default`, checked in `default.go` against the field's type, so one the type refuses, or one on `T?`, warns under `lossy.default` and is left out.
  Phases 1 and 2 are built, and #1437 tracks the rest: constraints, generics, and externs warn or are skipped.
  Tests run `nixfmt --check` when it is on `PATH`, and evaluate values through `lib.evalModules` when `nix-instantiate` and `<nixpkgs>` are found; `checks.gen-nix` always does both over the smoke model with `testdata/nix/smoke.nix`.
- `backend/salesforce`: Salesforce DX source, one file per component.
  An entity is a custom object, with a warning for each field that has no column; values, mixins, and enums are Apex.
  A `key` directive makes a field a unique external ID.
  `master.go` writes a child's one required reference to the entity owning it as `MasterDetail`, and warns `lossy.owned` for an owned field it cannot; import reads one back as a required reference, with read-back loss.
  A `standard` directive maps an entity to a standard object, writing its fields under `objects/<Object>/fields/` and no object file, and on a field names a standard field, which is not written.
  An `invocable` directive on a value or a mixin writes each member with `@InvocableVariable`, `required` unless optional, leaving out with a loss code a field Flow cannot pass; import reads one back, a member `T` only under `required=true`.
  Tests check the XML is well formed and `checks.gen-salesforce` runs `xmllint`; nothing checks the Apex.
  It imports objects and fields: `reverse.go` reads them with `encoding/xml` into package `salesforce`, each custom object an entity, each standard object's folder of custom fields, or a lookup to a standard object, an entity marked `standard`, and each picklist an enum, and `classes.go` reads the Apex classes generating writes, each a value or an enum; hand-written Apex waits on #1460 and `annotate` annotations on #1461.
  `internal/apex` parses Apex class files: ANTLR's Go target generates it from apex-dev-tools/apex-parser's grammar in `grammar/`, vendored with its license, through `make apex`, which renames what Go cannot compile in a copy first; `checks.generate-apex` regenerates it and fails on any difference.
  `Normalize` is its normal form for the round-trip corpus, whose `Pending` skips smoke, the conformance corpus, and `TestLossKinds` until they land.
  See `docs/architecture/salesforce-backend.md`.
- `backend/haskell`: one module per model, `Shop/Billing.hs` for package `shop.billing` unless a `module` directive names it.
  A struct is a record, an enum a sum type, a newtype a `newtype`, and an alias a `type` synonym; fields keep the model's names under `NoFieldSelectors` and `DuplicateRecordFields`.
  Every import has an explicit list, and one bringing in a name the module declares is qualified instead; references are placeholders until the module is rendered, so that is decided once.
  Constructors share a namespace, so a later declaration taking one is skipped; `prefix` writes variants behind their enum's name.
  `foreign.go` maps a declaration, a primitive, or an extern to another module's type, and an extern to the module its dependency's `haskell` block generates; `key.go` writes a key function, and a key record for several fields; `derive` adds `deriving anyclass`.
  `generics.go` writes type variables and kind signatures, derives a declaration holding an applied type variable through standalone deriving with the context reduced from its fields, and decides `Functor`, `Foldable`, and `Traversable` across the whole model.
  `classes.go` writes a class as a type class with a `HasField` superclass per field, and an instance per conformance and per separate instance, plus each instance a required class implies; `requires` on a type constrains its key function.
  Phases 1 to 4 are built, and #1207 tracks the rest: units and validation warn.
  Tests run `ghc -fno-code -Wall -Werror` unless `-short`; `checks.gen-haskell` always does.
- `dotnet/Tdl.Gen.CSharp` (`csharp`): a .NET plugin on the SDK, not compiled into `tdl`; `tdl` runs `tdl-gen-csharp` from `PATH`, and `nix/cmd.nix` ships it beside the Go binaries.
  Outside Nix it is the `Tdl.Gen.CSharp` .NET tool on nuget.org, whose `PackAsTool` metadata and package README sit beside it.
  It writes one `Order.g.cs` per declaration, or one file for the whole target that a `file` directive in the target block names, in the namespace a `namespace` directive names or the package derives.
  It builds each declaration with Roslyn's `SyntaxFactory` and lays it out with `NormalizeWhitespace`, then `Syntax.cs` decides blank lines and wraps a generated `Equals`; `TdlEquality` is a fixed text.
  A struct is a sealed record with `required` `init` properties, a fieldless enum a C# enum, a fielded enum an abstract record closed by a private constructor with a nested sealed record per variant, and a newtype a readonly record struct; an alias is expanded.
  `T?` is a nullable property that may be left out, `T | null` a nullable `required` one.
  A record holding a collection or bytes writes its own `Equals` and `GetHashCode` through `TdlEquality`, which the namespace declares once, since .NET compares those by reference.
  A `key` directive becomes a `Key()` method, returning a `<Name>Key` record struct for several fields; a default becomes a property initializer, and the property stops being `required`.
  `Foreign.cs` maps a declaration, a primitive, or an extern to a `global::`-qualified type, and an extern to the type its dependency's `csharp` block generates; `attribute` writes an attribute on a declaration, or on every one from the target block.
  `dotnet/Tdl.DotNet` holds what it shares with the planned `fsharp` target: the primitive mapping, the namespace a package derives, and parsing `foreign` and `attribute`.
  Phases 1 and 2 are built, and #1194 tracks the rest: generics, classes, and validation warn.
  Its tests cannot lower TDL, so `internal/gen/plugins_test.go` records requests: one beside each `testdata/csharp/cases/*/*.tdl`, and one per conformance case and the smoke model in `testdata/csharp/corpus/<case>/`, with the files it generates in `want/`.
  `go test ./internal/gen -record` rewrites them, generating through `tdl-gen-csharp` on `PATH`, and without `-record` compares with them, which needs the plugin unless `-short`; `checks.go-test` puts `packages.plugins` on `PATH`.
  The tests compile every response with `CSharpCompilation`, warnings as errors, and run the equality, key, and default checks in process; `checks.gen-csharp` builds the smoke model with `dotnet build` and the SDK's analyzers.
- `backend/likec4`: LikeC4 source for an architecture diagram: `tdl.c4`, the specification of element kinds, the same bytes for every model, and one `<package>.c4` holding a package element and one element per structure, enum, newtype, or class; aliases, primitives, and units have none.
  Only phase 1 is built, and #1210 tracks the rest: no relationships or views yet.
  No Go library parses LikeC4, so tests compare text, and also run `likec4 validate --no-layout` unless `-short`.
- `js/tdl-gen-mermaid` (`mermaid`): a TypeScript plugin on the JS SDK, not compiled into `tdl`; `tdl` runs `tdl-gen-mermaid` from `PATH`, a Bun single executable `nix/mermaid.nix` builds and `nix/cmd.nix`, the release tarballs, and the npm platform packages ship.
  It writes one Mermaid `classDiagram` per package to `<package id>.mmd`, or to `<package id>.md` in a fenced block under `format("markdown")`.
  Each own declaration is a class: a mixin `<<mixin>>`, a fieldless enum `<<enumeration>>`, a fielded enum `<<union>>` with a class per variant joined by `<|--`, a newtype `<<newtype>>`, a class `<<interface>>`, and a structure tagged `service` `<<service>>` with each field applying an `rpc`-tagged primitive a method; an alias is expanded.
  Members use Mermaid's generic spelling (`List~T~`, `Map~K,V~`, `Option~T~`), and constraints, defaults, and docs are left out without a warning.
  Its tests cannot lower TDL, so `internal/gen/plugins_test.go` records its requests in `testdata/mermaid/`, as for `csharp`; the TypeScript tests compare each response with `want/` and run `mermaid.parse` through a `jsdom` window.
  Edges follow the classes: an inheritance edge per included mixin, a realization edge per conformance to a class of the model's, and per field one edge to each drawn declaration or extern its type names, `*--` when `owned`, with the far end's cardinality from its outermost type; an extern is a class in its package's `namespace` block.
  `direction` sets the diagram's direction, `link` writes a class's `click` line, and `hide` leaves out a field, or a declaration, each edge to which is lifted to the drawn declarations its fields reach, following hidden ones transitively.
  See `docs/architecture/mermaid-backend.md`.
- `backend/debug`: describes the model it was given, to exercise the protocol.
- `backend/yolo` (`yolo`): the delegated backend (see `CONTEXT.md`, #1505), served only as `tdl-gen-yolo` and never compiled into `tdl`, so `tdl` links no model client; `nix/cmd.nix` ships it.
  It holds one conversation per request with a language model through a `Provider`, and the model answers with `write_file` and `report_loss` tool calls.
  The `provider` directive picks it: `anthropic`, the default, through `anthropic-sdk-go` with `ANTHROPIC_API_KEY`, or `openai` (`openai.go`), Chat Completions through `openai-go` against `OPENAI_BASE_URL` with `OPENAI_API_KEY`, either alone enough, for OpenAI and the servers speaking its API (#1513).
  The prompt (`prompt.go`) is the model as TDL, the target block's `language` (required), `prompt`, the loss codes, the JSON wire convention, and `docs/spec.md`, which the `docs` package embeds; `model` picks the model, `claude-opus-5-5` by default and required under `openai`, and `effort` the effort it spends, `medium` by default; under `openai` it is sent as `reasoning_effort` only when written, and only `low`, `medium`, or `high`.
  A path that is absolute or holds `..` ends the conversation with an error and nothing written; a `report_loss` with an unknown code or name is refused back to the model, and the rest become positioned warnings under their codes.
  For each import the prompt also shows the dependency's `language` and output directory, the declarations its externs name, their `foreign` mappings, and the files the dependency's own `yolo` block last wrote, which `gen.Depend` sends a nondeterministic backend; an extern with no `foreign` and no such files warns `lossy.unsupported`.
  A missing key is an error before anything is sent, and a conversation is cut off after 50 turns, counted across every try.
  Under the host's `check` directive it reads the same `tdl.toml` the host does, the nearest above the model's file, lists the command lines in the prompt, and runs them through `host.Checks` each time the model ends its turn; `tries(N)` (3 by default) caps its answers, so a failure goes back to the model as a message at most N-1 times, and the last answer's failure is an error that writes nothing, while a command that is not found is an error at once.
  A case holding a `tdl.toml` runs its checks.
  `TDL_YOLO_REPLAY` names a directory whose `conversation.json` a `Replay` answers from instead, refusing a conversation other than the one it recorded; the recorded system prompt holds a marker in place of the spec.
  `testdata/yolo/<case>/` holds a model, its conversation, the files it wants in `want/`, and `diagnostics.golden`; a case with only a `target.tdl` appends it to the smoke model, and `import` holds dependencies beside its model, with one's output under `generated/`.
  `go test ./backend/yolo -record` re-records every case live against the provider its block names, which needs a key; the committed recordings were written by hand, `testdata/yolo/openai` among them.
  `TestHostsAgree` replays `testdata/yolo/order` in both hosts, its `shipped` row is `pluginOnly`, the round-trip `exempt` list holds it beside `debug`, and `checks.gen-yolo` replays `testdata/yolo/smoke` through the packaged binary.
  It declares itself nondeterministic, so `tdl gen` reuses its output while the request is unchanged and `--verify` needs no key.
  Phases 1 and 2 are built, and #1505 tracks the rest: the opt-in `agent`.

`cmd/tdl-gen-<name>` serves each backend as a plugin.
`TestHostsAgree` in `internal/gen` holds each to producing the same bytes in process and over a pipe.
A backend that imports implements `plugin.Importer`, declares `Reverse`, and has a `reverse` column in `shipped`, which `TestImportHostsAgree` runs; `TestReverseIsDeclared` keeps the three in step.
A warning a user can silence carries a loss code; `host.LossCodes`, which `emit.LossCodes` re-exports, must match the table in `reverse.md`.
Output loss, what the output drops, is written with `emit.Session.Lossy` and always reported; read-back loss, what only import would miss, with `emit.Session.Lose`, reported under a bare `readback` directive and never under `annotate` (see `reverse.md`'s Loss codes).
A backend added to the registry needs a row in the `shipped` table in `internal/gen/hosts_test.go` (`TestEveryBuiltinHasARow`) and, if shipped, an entry in `nix/cmd.nix` (`TestPackagedBackendsShip`); a Go backend served only as a plugin has a `pluginOnly` row.

`docs/architecture/schema-backends.md` maps the seven schema backends.
`docs/architecture/reverse.md` is the import direction, target language to TDL, and #972 tracks the remaining importers.
`backend/internal/roundtrip` runs a backend forward and back over `testdata/roundtrip/<target>/<case>/`; its `targets` table holds every backend but those in `exempt` (`debug` and `yolo`), with each one's normal form, and `TestEveryTargetIsCovered` checks it against `cmd/`.
A target whose reader cannot yet read back every model sets `Pending`, which skips smoke, `TestConformanceComesBack`, and `TestLossKinds` for it.
A model-first case's `lossy.golden` holds the codes generating with `readback` reports, and generating with `annotate` must warn exactly what generating with neither does.
`TestConformanceComesBack` also takes every conformance case without an import through each target that imports, and `TestLossKinds` holds each such target to both kinds of loss.
`testdata/gen/smoke/source.tdl` exercises the whole mapping, with a target block for each schema backend and for `salesforce`; the nix checks generate from it and run each language's tool on the output.

### Feature tables

`docs/backends/<target>.md` is a backend's page for model authors, holding a table of what it does with each feature of the language between `<!-- tdl:features <target> -->` and `<!-- /tdl:features -->`.
`internal/features` measures it and `tools/features` (`make features`) writes it; `TestTablesAreCurrent` compares and never writes.
A row is a directory of `testdata/features` holding `source.tdl`; a subdirectory named for a backend holds its own source, for a feature that backend reaches only through its own directives.
A source's target block is written for `feature` and renamed for each backend, in its imports too.
Generate is No on an error or a warning without a loss code, Warns on the loss codes the row owns (`Row.Codes`), and Yes otherwise, since a source cannot use a feature alone.
Generate leaves read-back loss out, as `tdl gen` does.
Import generates with `readback` and without `annotate` and reads the files back, grading only read-back loss: the warnings `readback` adds and those import reports, never the output loss Generate shows.
The same model is Yes, as is a difference output loss alone explains; a difference with no loss code anywhere is No.
`features.toml` beside a backend's source (`backend/<package>/`, `dotnet/Tdl.Gen.CSharp/` for `csharp`, or `js/tdl-gen-mermaid/` for `mermaid`) holds the cells a measurement cannot: `spelling`, `notes`, and `planned`, which shows in place of Generate and fails once the row generates.
A cell may not hold a `|`.
Under `-short`, an Import cell that runs a tool keeps its committed text, and so does every cell of a plugin this repository serves, `csharp` or `mermaid`; otherwise the tool, or `tdl-gen-<name>`, must be on PATH, or the test and `make features` fail naming it.
`go run ./tools/features -short` rewrites the rest without them.
Every target but `debug` is embedded exactly once.
Two matrices set one column of every table side by side, each cell its first word: `generate` in `README.md` and `import` in `docs/backends/README.md`, where a backend that imports nothing has no column.
Each is embedded exactly once, and reads the tables after committed cells fill unmeasured ones.
A table naming no target or matrix belongs to a backend with no code: it is written by hand, holds every row in order with only `Planned (phase N)` or `No` in Generate and Import, and `CheckPlanned` checks it without rewriting it.
When the backend is built and registered, the same table is measured, and its `features.toml` takes the phases.
A delegated backend's table, `yolo`'s (`internal/features/delegated.go`), is written by hand too, every Generate cell `Depends on the model` and every Import cell `No`, since measuring it would grade one recorded answer; `CheckDelegated` checks it, and the `generate` matrix reads it as it reads a measured one.
The tables stay out of `docs/architecture/`, which is for building the backend, not using it.

### Tests and goldens

After any change to lowering or `ir.Dump`, run `go test ./internal/sema -update` and read the diff.
`FuzzLex` and `FuzzParse` are seeded from both corpora, so every `go test` runs the seeds; `.github/workflows/fuzz.yml` fuzzes each weekly, and never on a pull request.
A crasher it uploads is committed with its fix under the package's `testdata/fuzz/<target>/` as a regression seed.
`testdata/plugin/` holds recorded protocol exchanges for other implementations to replay, regenerated with `go test ./internal/gen -record`.
`internal/sema/corpus_test.go` asserts the conformance corpus lowers with no diagnostic.

### Docs

`docs/backends/` holds a page per backend for model authors (see [Feature tables](#feature-tables)).
`docs/architecture/` is reference: what a built area is meant to be, and why.
Read the one covering an area before changing it, and edit it in the same pull request when the code it describes changes.
New work goes through the skills and the issue tracker:

- a feature or backend: a spec issue (`/to-spec`), broken into ticket issues with blocked-by links (`/to-tickets`);
- a decision that is hard to reverse: an ADR in `docs/adr/` (`/domain-modeling`);
- a term: `CONTEXT.md`.

A phase's pull request closes its ticket.
A spec issue's sub-issues are its phases, and an open ticket is unbuilt work, so write a plan as tickets, never as a `*-plan.md`.
Wanted work with no spec is a `needs-triage` issue.
The `tdl.toml` project model (#1307) is the furthest-ahead spec: only its `[lossy]`, `[post]`, and `[check]` tables are built.
`CONTEXT.md` is the glossary: one canonical word per concept, and the words to avoid.

### Skill library

`skills/<name>/` holds the skill library (#1446): Agent Skills for agents working with TDL in other projects, installed with `npx skills add` and, later, Nix.
`.github/skills/` is for reviewing this repository and is never installed.
`.claude-plugin/marketplace.json` is the `tdl` Claude Code marketplace, whose `tdl-skills` entry, sourced from `skills/`, lists each skill; `TestMarketplaceEntry` holds the list to the folders.
The entry is a marketplace entry, never a **Plugin** (`CONTEXT.md`), and carries nothing but the skills.
Its `tdl-lsp` entry, sourced from `editors/claude-code/`, declares `tdl lsp` for `.tdl` files and runs the `tdl` on `PATH`; `TestLSPEntry` holds it to that one server, and `TestMarketplaceVersions` both entries to `tdl`'s version.
Each skill is `tdl-<task>`, with a short hand-written `SKILL.md` whose frontmatter holds only `name` and `description`, and `references/` copied by `make skills` (`tools/skills`).
`internal/skills` lists each skill's references: `tdl-modeling` carries `docs/spec.md`, `docs/grammar.ebnf`, and the prelude, and every skill `references/version.md`, the `toolVersion` and `specVersion` it was copied from, which `SKILL.md` tells the agent to compare with `tdl version` and warn on, never refuse.
release-please rewrites the version line through its annotation, which `make skills` writes too.
Its tests compare every reference with what `make skills` writes and never write, hold the frontmatter to the folder's name, and hold every ```` ```tdl ```` block in a hand-written file to a whole file that parses, lowers with no diagnostic, and is canonical; a fragment goes in a plain block.
After a change to the spec or the prelude, run `make skills`.

### .NET SDK

`dotnet/` holds `Tdl.Plugin`, the SDK a backend written in .NET builds on, its tests, `Tdl.Plugin.Debug`, a port of `backend/debug` served as `tdl-gen-dotnet_debug`, and the `csharp` backend with `Tdl.DotNet` (see [Backends](#backends)).
The SDK holds framing, the handshake, a `Session` over the request and its analysis, `Resolve` and constraint sources, diagnostics and loss codes, the cascade, names and case styles, and the annotation helpers; it computes no fact the analysis carries, and throws on a request without one.
`Tdl.Plugin/Generated/` is `buf generate` output from protoc's C# generator, so `make generate` needs `protoc`, which the devShell carries; its version must match the `Google.Protobuf` package.
`buf.gen.yaml` leaves out the `pb` package, so the generated descriptors drop the Go options and name neither `go_features.proto` nor `descriptor.proto`.
The tests replay `testdata/plugin/*.binpb` byte for byte and check `LossCodes` against `reverse.md`.
`deps.json` pins every NuGet package for `buildDotnetModule` but those the SDK carries; after changing a package reference, run `make dotnet-deps`, which needs `dotnet` and the network but not Nix.
It runs `go run ./tools/nugetdeps`, which restores the solution for each runtime the flake builds into one empty folder and writes what nixpkgs' `nuget-to-json` would, laid out as jsonfmt lays it out; `internal/nugetdeps` lists what the SDK carries.
CI's `dotnet-deps` job runs the same command when a change touches `dotnet/`, `tools/nugetdeps/`, or `internal/nugetdeps/`, and fails if `git diff` shows the lock changed, and Renovate runs it on every NuGet update through the `nuget2nix` preset in `UnstoppableMango/renovate-config`, which the-cluster's Renovate allows in `allowedCommands`.
`.github/renovate.json` pins Renovate's SDK to a release of the major `nix/dotnet.nix` builds with, since another major restores other implicit packages; Renovate reads the constraint as an exact version, so it names one.
`checks.dotnet-sdk` builds and tests every project, and `checks.gen-dotnet-debug` runs the debug port through `tdl gen` beside the Go backend.

### Rust SDK

`rust/` is a Cargo workspace holding `tdl-plugin`, the SDK a backend written in Rust builds on, and `tdl-plugin-debug`, a port of `backend/debug` served as `tdl-gen-rust_debug`.
The `rust` backend (#1273) will join it; the crates are not published.
The SDK holds framing (`Conn`), the handshake answered from a `Description` (`serve`, `run`), a `Session` over the request and its analysis, diagnostics with loss codes, the cascade (`Skipped`), and case styles over name words.
Like the .NET SDK it computes no fact the analysis carries, and `Session::new` returns an error for a request without one.
A session finds a node's view by the node's address in the request, as the .NET SDK compares references, so a node cloned out of the request has none.
`lossy` reports output loss and `lose` read-back loss, which reports only under `readback` and never under `annotate`; annotation and import helpers wait for a Rust backend that imports.
`tdl-plugin/src/generated/` is `buf generate` output from buffa's `protoc-gen-buffa`, one self-contained file per package (`file_per_package`, `strategy: all`) without views, and leaving out `pb` as the C# entry does; prost and rust-protobuf v3 cannot read Editions 2024.
`buffa` is pinned exactly in `rust/Cargo.toml` to the version `nix/protoc-gen-buffa.nix` builds, since the generated code targets one runtime; bump both together and regenerate, since `.github/renovate.json` leaves `buffa` alone.
The SDK's tests check the loss codes against `reverse.md` and the session, the framing, and the handshake; the debug port's replay `testdata/plugin/*.binpb` byte for byte, in process and over a connection.
`checks.rust-sdk` builds and tests the workspace with no network, and `checks.gen-rust-debug` runs the debug port through `tdl gen` beside the Go backend.

### JS SDK

`js/` is an npm workspace holding `@unmango/tdl-plugin` (`js/tdl-plugin`), the SDK a backend written in TypeScript builds on, and `js/tdl-plugin-debug`, a port of `backend/debug` served as `tdl-gen-js_debug` (#1480).
The Mermaid backend, `js/tdl-gen-mermaid`, builds on it (see [Backends](#backends)); the SDK is not published.
`js/remark-tdl-mermaid`, published as `@unmango/remark-tdl-mermaid`, is a remark plugin that replaces each fence whose info string is `tdl mermaid` with the diagram `tdl gen --target mermaid` writes for it (#1538).
It writes the fence to a temporary directory, appending `target mermaid for <package> { }` when the fence has no `target mermaid` block, runs `tdl`, found through `@unmango/tdl/resolve` unless its `tdl` option names one, with that binary's directory first on `PATH`, and maps each diagnostic's line in the fence back to the markdown: an error fails the file and a warning is a message.
Its tests run a real `tdl`, named by `TDL` or found on `PATH`, and skip without one; `checks.remark-tdl-mermaid` runs them under node and bun against the packaged `tdl`.
`@types/mdast` and `vfile` are optional peer dependencies, since only its types name them.
Its `package.json` does not name `@unmango/tdl`, which would pull every platform package into the workspace's lock; `npm.nix` adds the dependency, at the flake's version, when it packs the package.
It is ESM for Node 22 or later and Bun, using only what both have; `js/biome.json` refuses `bun` and `bun:test` imports.
`tsc` compiles each package's `src/` and `test/` into its `dist/`, and the tests, written against `node:test` and `node:assert`, run from there under both `node --test` and `bun test`.
The SDK holds framing (`Conn`, over any async iterable of bytes and a writable), the handshake answered from a `Description` (`serve`, `run`), a `Session` over the request and its analysis, diagnostics with loss codes, the cascade (`Skipped`), and case styles over name words.
Like the other SDKs it computes no fact the analysis carries, and the `Session` constructor throws a `ProtocolError` for a request without one.
A session reaches the model through methods only, so a later transport can sit behind the same API, and finds a node's view by the node's identity in the request, so a node cloned out of it has none.
`lossy` reports output loss and `lose` read-back loss, which reports only under `readback` and never under `annotate`; annotation and import helpers wait for a JS backend that imports.
`tdl-plugin/src/generated/` is `buf generate` output from protobuf-es's `protoc-gen-es`, run from `js/node_modules` (so `make generate` runs `npm ci` there first), leaving out `pb` as the C# and Rust entries do.
`@bufbuild/protobuf` and `@bufbuild/protoc-gen-es` are pinned exactly to one version, since the generated code targets one runtime; bump both together and regenerate, since `.github/renovate.json` leaves them alone.
The SDK's tests check the loss codes against `reverse.md` and the session, the framing, and the handshake; the debug port's replay `testdata/plugin/*.binpb` byte for byte, in process and over a connection.
`checks.js-sdk-node` and `checks.js-sdk-bun` build and test the workspace with no network, and `checks.gen-js-debug` runs the debug port through `tdl gen` beside the Go backend.
`checks.biome` runs its Biome check, and building `tdl-js` typechecks it.

## CLI

The root command silences cobra's error printing; a command returns its error and `cmd/tdl` prints it.

Shell completion is cobra's `completion` command; `complete.go` holds the value completion every command registers, served through `__complete`, and never starts a plugin.

`file.go` is shared by every command that reads files: `loadFile` reads and parses one, and `eachFile` walks the arguments, reporting each failure and continuing.
It prints the error alone, since diagnostics and `os.PathError` already name the file.
With more than one file, output is separated by a `==> path <==` banner; `gen` prints only the paths it wrote.
`play` takes one file, and `gen --watch` rejects more than one.
`fmt --check` lists non-canonical files and writes nothing; `fmt -w` keeps each file's mode.

A file named `-` is standard input, shown as `<stdin>` in positions.
`fmt -w` rejects it, and so does `gen`, because imports resolve relative to the importing file and stdin has no directory.
`ir` and `import` accept it.

`import --from <target>` asks a backend for a model, prints it through `internal/unlower`, and lowers the printed source again, writing nothing when that fails.
A directory argument to `import` stands for the files under it that the backend's `import_patterns` match, walked by `host.ImportFiles` in sorted order, skipping dot-directories.
`gen --make <target>` writes a make dependency file once the whole run succeeds, naming every file it read through a `sema.Recording` loader, and leaves an existing one alone when the run fails.
A target block's `check` directive runs `tdl.toml`'s `[check]` commands over a temporary copy of the output before anything is written, and a failure writes nothing; `--verify` runs none (see `docs/architecture/plugins.md`, Checks).
`gen` and `import` both drop warnings whose loss code `tdl.toml` or `--allow-lossy` allows, and print a code after the message.
Under `--strict`, or `[lossy] strict = true`, a warning that survives exits 1 once every file has run, after writing; `gen --make` then leaves its dependency file alone, as for any failed run.
`import` reports read-back loss, what the TDL keeps but regenerating writes differently, only under `--readback`, which sets `ImportRequest.readback`; an importer writes it with `reverse.Reader.Respell` and everything else with `Warn`.

`request --target <name>` writes, as framed messages, a `Handshake` and one `RequestSet`: the requests `gen` would send that backend, and every diagnostic, a file with an error yielding no request.
It runs no backend and writes nothing to disk, for a host that runs the backend itself, such as the C# source generator.
With `--overlay`, standard input holds one framed `Overlay` whose texts `sema.Overlay` reads in place of the disk; the language server's loader is the same type.

`skills list` prints the skill library embedded from `skills/embed.go`, each skill's name and description, and `skills install` writes it into `.claude/skills/` and `.agents/skills/` at the git root, under the home directory with `--global`, or into `--dir`.
Each folder it writes carries a `.tdl-skill` marker holding `toolVersion`; it replaces a marked folder wholesale and refuses an unmarked one without `--force`.

`examples/` holds files to experiment with and is outside the conformance corpus.
The unist, mdast, and hast models moved to [unmango/treespec](https://github.com/unmango/treespec)'s `defs/`.

## Language server

`internal/lsp` serves `tdl lsp` over `go.lsp.dev/protocol`.
It reuses the front end: `parser.Parse` and `sema.Lower` already report every error in one pass.
An overlay `sema.Loader` serves unsaved text of open documents so imports resolve against the editor's state.

- Text synchronization is full.
- `position.go` converts between `lex.Position` byte columns and the protocol's UTF-16 code units.
- `Server` embeds `protocol.UnimplementedServer`, so a feature is one method.
- A file that does not parse publishes only syntax errors; lowering a broken tree would report spurious undefined names.
- Go to definition reads the `sema.WithReferences` index.
  A name from a `_` import jumps into that file, the one case the server reads a file it has not opened.
- Hover prints the declaration with `ast.PrintDecl`, then its deprecation and doc comment; prelude names hover from the embedded source.
  On a declaration, field, or variant where it is written, it also lists the directives each target block resolves onto it, read from the lowered model.
- Formatting returns `ast.Fprint` as one edit and refuses a file that does not parse.
- The outline reads the tree, so a broken file still outlines what was recovered.

See `docs/architecture/lsp.md`; #1216 tracks the editor clients.

## Specification and conformance

`docs/spec.md` is canonical and `docs/grammar.ebnf` is the formal grammar.
Update both with any grammar or lexer change.

The grammar uses Wirth syntax notation, the Go and Oberon reports' dialect, not ISO 14977: productions end with `.`, sequence items are juxtaposed, and comments are `/* */` and `//`.
`docs/notation.ebnf` defines the notation in itself.
VS Code uses `igochkov.vscode-ebnf` for highlighting only, since ISO tools reject the files.

A lexical name the lexer owns is a production with no expression and a `/*@ token ... */` annotation naming its `lex` symbol.
`reserved_word` is spelled out and checked against `lex.Keywords`.
`ebnf.Read` returns the annotations with the grammar and checks them: a production with no expression needs a `token` binding, and every name an annotation mentions must exist.
`docs/architecture/treesitter.md` defines the annotations.
`TestDocsAreClean` fails when either file stops linting clean.

### Derived grammars

Both derived grammars are committed and checked by tests that compare, never write: `go test ./internal/treesitter` and `go test ./internal/textmate`.
After a grammar change, run `make treesitter` and `make textmate` and read the diffs.
A keyword added to `lex` and `reserved_word` shows up in both.

`make test-treesitter` runs `tree-sitter/corpus.sh`: `testdata/conformance/*/source.tdl` must parse with no ERROR node and `testdata/invalid/*/source.tdl` must produce one.
It also compiles the hand-written `tree-sitter/queries/highlights.scm`; `TestHighlightsCoverKeywords` checks it covers every keyword.
`checks.treesitter` runs the same regeneration, diff, and corpus with the `treesitter` devShell's CLI, since the regeneration diff is only stable against the pinned CLI.
That shell holds only go, gnumake, node, and tree-sitter to keep its closure small; node runs `grammar.js`.

### TextMate grammar

TextMate is regular expressions over lines, so `internal/textmate` colors the lexical layer plus names a neighboring token identifies:

- a declaration name, after the keyword that declares it;
- a field name, before `:`;
- a constraint or directive name, before `(`;
- a type reference, after `:`, `<`, `,`, `[`, `{`, `->`, `=`, `include`, or `requires`.

Keyword sets are read from the productions: a keyword followed by `identifier` declares a name, and one followed by `NamedType` or `ClassRef` uses one.
A reserved word is never colored as a type reference.

An enum body is a region, and a variant with fields opens a nested region that includes the whole grammar.
Every `{` opens a region, because a region ends at the first `}` it sees; `TestEveryOpenBraceIsClosedByItsRegion` checks this.
A target entry is a path followed by `{` or `=>`.
The class name after `instance` stays uncolored.

Three rules depend on position: a regex literal matches only after a constraint argument's `(` or `,`; a word rule ends in `(?!\s*:)` so a reserved word before `:` is a field name; a numeric literal is guarded against a surrounding identifier.
TextMate takes the earliest match and then the first rule listed, so rule order settles ties.

The sublime-syntax (`sublime.go`) shares those semantics, so it is a translation of the same rules: a region is a pushed context whose first rule is its end, and `$self` is `main`.
A sublime-syntax capture cannot hold patterns, so the enum header, the one capture that does, carries a `split`: a head that pushes a header context, and the `{` that sets the body in its place.
`checks.bat-tdl` builds bat's cache with it and highlights the conformance corpus, which compiles every regex.

### VS Code

`editors/vscode/` is the extension.
`src/extension.ts` starts `tdl lsp` through `vscode-languageclient`, running `tdl.server.path` or `tdl` from `PATH`.
It looks the executable up itself, so a missing server is one message rather than a retry loop, and the grammar still colors the file.
esbuild bundles it into `dist/extension.js`.

`nix/vscode-extension.nix` builds it with `buildNpmPackage` and `importNpmLock`, so a lock file update needs no hash change.
It rewrites `tdl.server.path`'s default to `lib.getExe tdl` with `jq`, and a `jq -e` over the source fails the build if the setting is renamed.
`checks.vscode-tdl` builds it, typecheck included.
Install it with `programs.tdl.vscode.enable`, through `vscode-with-extensions` or `programs.vscode.profiles.<name>.extensions`, or with `make vscode-install` while iterating on colors.
A copy placed in an extensions folder registers on a remote server and does nothing locally.
After regenerating the grammar, reinstall and reload the window.

`language-configuration.json` is hand-written.
`<` and `>` are an auto-closing pair but not a bracket pair: as brackets, the `>` in `->` and `=>` would be colored as unmatched.

### Corpora

`testdata/conformance/*/source.tdl` must parse and lower to the sibling `ir.golden`.
`testdata/invalid/*/source.tdl` must fail with an error containing the sibling `error.golden`.
Both are plain text so other implementations can run them, and `parser/conformance_test.go` walks them, so adding a directory adds a case.
A case holding a `pending` file is skipped with its text as the reason; the phase implementing the construct deletes it.

Every `.tdl` file in `testdata/conformance/`, `testdata/gen/`, `prelude/`, and `examples/` is canonical: `tdl fmt <file>` prints it back byte for byte (`TestCorpusIsCanonical`).
`tdl fmt` is idempotent.
At the top level, a blank line between comment groups, or between a comment and the following declaration, survives formatting.
Inside a body, the formatter owns blank lines.

### Protobuf

The protos are Editions 2024.
Each file sets `features.field_presence = IMPLICIT` and `features.(pb.go).api_level = API_OPEN`; a field needing presence sets it itself, as `Range.low` does.
`go_package` lives in `buf.gen.yaml` under managed mode.

After changing `proto/`, run `make generate` and commit the `.pb.go` files, `dotnet/Tdl.Plugin/Generated/`, `rust/tdl-plugin/src/generated/`, and `js/tdl-plugin/src/generated/`.
`checks.generate` runs `buf generate` in the sandbox with the devShell's plugins and fails on any difference from what is committed.
Field numbers are a compatibility promise to plugins: add fields, never renumber or reuse.
`.github/workflows/buf.yml` runs `buf lint`, `buf format`, and `buf breaking` against the base.
It is advisory: it is outside the `required` job, so a reviewer must read it.
A pull request that must break the schema carries the `buf skip breaking` label; toggling it reruns the check.

## Conventions

Whitespace is insignificant and there are no separators: an item ends where the next begins.
Commas are required inside `<...>`, conformance lists, and list literals, and not permitted inside `{ }`.

`where` introduces a constraint block; `requires` introduces class constraints on parameters.

Declaration keywords are reserved.
Modifiers and constraint names (`owned`, `deprecated`, `min`, `max`, `length`, `matches`, `oneOf`, `unique`) are contextual and usable as field names.
A reserved word or contextual modifier followed by `:` is a field name: `include Foo` is an include, `include: Foo` a field.

Identity is conformance to the prelude's `Entity` class, known to the compiler by name.
`ir.StructKind` is computed from that conformance, and the recursion rules read it.
Which fields identify an entity is a target directive.

A `<...>` argument is a type or a unit.
A bare name is recorded as a type reference and resolved by kind; only an operator (`*`, `/`, `^`) or parentheses makes it a unit.

In a target block, directive names and path segments may be reserved words.
A package path segment may be a reserved word after `package` or a target block's `for`, so `package google.type` works.
`Name` in the grammar is that production; every other name is `identifier`.

Directive and constraint arguments are parenthesized and comma separated, since the parser knows no name's arity.

The parser calls `lex.RescanRegexAt` when it wants a regex; nothing else in the lexer takes context.

Comments survive formatting.
A `///` doc comment is a token attached to the next declaration, in `DeclHead.Doc` with each line's position in `DeclHead.DocP`.
A `//` comment is collected on the side into `ast.File.Comments` in source order.
`ast.Fprint` places each by position, on its own line or at the end of the line it was on; a block holding one does not collapse to a line.
Doc and ordinary comments are merged by offset, so they keep their order.

## Knowledge graph

graphify, in the devShell, builds a graph of the code that an agent queries instead of grepping.
`graphify update .` rebuilds it from the syntax tree alone into `graphify-out/`, which is gitignored; it needs no API key.
`graphify query "<question>"`, `graphify path "<A>" "<B>"`, and `graphify explain "<name>"` return a scoped subgraph.
`.graphifyignore` leaves out generated code and fixtures, except the corpora's TDL, which keeps the graph near 6,000 nodes, against the 25,000 the hosted free plan allows.
graphify reads `.tdl` files through an extractor that is not upstream: `pkgs/graphify/tdl.patch` in `unmango/pkgs`, which never pins this repository.
`flake.nix` builds the devShell's graphify with `withGrammars` and the grammar's Python binding, and `checks.graphify` graphs the prelude and two conformance cases and asserts a declaration implements `Entity`.
If the patch fails to apply to two graphify releases in a row, `unmango/pkgs` drops it, and with it TDL in the graph (see `docs/architecture/graphify.md`).
Semantic extraction, `graphify extract` without `--code-only` or `/graphify .` in an assistant, reads the docs through a model and spends tokens; the code graph does not.
`.mcp.json` serves the graph to Claude Code over stdio with `graphify-mcp`, so it needs the devShell on `PATH` and a built graph.
The devShell's graphify comes from `unmango/pkgs`, which runs it from a Python environment, so the interpreter graphify re-executes itself through can import it; nixpkgs' package cannot.
`graphify claude install` and `graphify hook install` write `.claude/settings.json` and `.git/hooks`, which stay local.

## Review

Copilot code review reads this file.
`.github/skills/code-review/` holds the review procedure and per-area invariants; `do-not-review.md` lists what CI enforces.
`.github/copilot-instructions.md` is always loaded and stays short.
Its `@../AGENTS.md` is expanded by Copilot CLI; skill files expand no references and stand alone.

CodeRabbit reviews only the tip of a stack.
A lower pull request with no comments may be unreviewed; check the CodeRabbit check, not the thread count.

DeepSource (`.deepsource.toml`) runs the `go`, `shell`, `secrets`, and `test-coverage` analyzers.
Coverage comes from `checks.go-cover`'s `cover.profile`, the `-short` run, which `ci.yml`'s `coverage` job uploads with OIDC; the shared Hercules jobs have no coverage effect.
Check a Go style finding against `.golangci.yml` before acting on it.

CodeQL (`.github/workflows/codeql.yml`) analyses the Go `go build ./...` compiles, so neither tests nor `cmd/tdl-gmk`, and the workflows, on every pull request, every push to `main`, and weekly.
It overlaps DeepSource, but OpenSSF Scorecard's SAST check counts CodeQL and not DeepSource (#1565).
It is advisory, outside the `required` job's `needs`; triage each alert by fixing it, filing a `needs-triage` issue, or dismissing it with a reason.

`main` requires every review thread resolved and no approval.
Reply with what changed, or why nothing did, then resolve.

The one required check is the `required` job in `.github/workflows/ci.yml`.
It needs `nix`, which calls `unmango/ci`'s `nix-ci.yml`: a wait for Hercules's `onPush.default` status, which builds every check and every package but `demo` on x86_64-linux.
No job runs the checks natively on darwin, since macOS runners spend Actions minutes; `checks.tdl-portable` still cross-compiles the darwin binaries.
It also needs `windows`, which runs `go test -short ./...` without Nix on `windows-latest` and `windows-11-arm`, `windows-npm`, which installs the npm packages `npm` packed on both and runs `tdl version`, and three jobs on `ubuntu-latest`: `npm`, which packs those npm packages, `coverage`, which uploads `checks.go-cover`'s profile, and `dotnet-deps`, which runs the NuGet lock drift check (see [.NET SDK](#net-sdk)).
A new check is a flake check, which Hercules runs; a new CI job goes in `required`'s `needs`, not in the ruleset (declared in Pulumi in `UnstoppableMango/vcs`), unless it is advisory like `buf.yml`, `codeql.yml`, `scorecard.yml`, and `ci.yml`'s `govulncheck` job, so a newly published advisory blocks no unrelated work.
`.github/workflows/scorecard.yml` runs OpenSSF Scorecard weekly, on every push to `main`, and when branch protection changes, publishing to the README badge and code scanning.
It is advisory, since a one-maintainer repository accepts low Code-Review, Contributors, and Branch-Protection scores.

Pull requests are stacked, and GitHub rebases the rest of the stack on merge; reset local branches from the remote afterwards.
`gh pr merge` and `PUT /pulls/{n}/merge` refuse a stacked pull request.
Use `PUT /pulls/{n}/merge-async`, which returns `{"status":"pending"}` and merges a few seconds later.

## Releases

`.github/workflows/release-please.yml` calls the reusable workflow in `unmango/actions` as the thecluster[bot] GitHub App (`vars.RELEASE_APP_CLIENT_ID`, `secrets.RELEASE_APP_PRIVATE_KEY`), so release PRs trigger CI and commits are signed.

release-please owns the version.
Never hand-edit `toolVersion` in `internal/cli/version.go`, `version` in `flake.nix`, `version` in `editors/vscode/package.json` and `package-lock.json`, `version` in `npm/tdl/package.json`, `npm/tdl-typescript/package.json`, `js/remark-tdl-mermaid/package.json`, and that workspace's entry in `js/package-lock.json`, `<Version>` in `dotnet/Tdl.Gen.CSharp/Tdl.Gen.CSharp.csproj`, the `version=` line in the README's release-asset example, the `tdl:` line in each `skills/*/references/version.md`, each entry's `version` in `.claude-plugin/marketplace.json`, or `CHANGELOG.md`.
The first two, the csproj line, the README line, and the skills' version lines carry an `x-release-please-version` annotation; the JSON files are listed in `release-please-config.json`.

When it reports a release, the `assets` job builds `packages.release` at the tag on a GitHub-hosted runner, attests every file with `actions/attest-build-provenance`, and uploads them to the release with the bundle as `tdl_<version>.intoto.jsonl`.
The `npm` job builds `packages.npm` at the tag and publishes the six platform packages, then `@unmango/tdl`, then `@unmango/tdl-typescript` and `@unmango/remark-tdl-mermaid`, through npm's trusted publishing, which needs no stored token and writes provenance; each package's trusted publisher on npmjs.com names `release-please.yml`, and a version already published is skipped.
The `nuget` job builds `packages.tdl-gen-csharp-tool` at the tag and pushes it to nuget.org through trusted publishing: `NuGet/login` trades the job's OIDC token for a short-lived key as `vars.NUGET_USER`, whose policy on nuget.org names `release-please.yml`, and `--skip-duplicate` skips a version already pushed.

Two versions are not release-please's:

- `metadata.version` in `tree-sitter/tree-sitter.json`: `tree-sitter generate` copies it into `parser.c`, so a release bump would fail CI's regeneration diff. Bump it by hand with a regeneration.
- `specVersion`: tracks `docs/spec.md`. Never give it the annotation.

`CHANGELOG.md` is excluded from treefmt and markdownlint.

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
