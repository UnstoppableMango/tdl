# Nix

How the flake packages, checks, and exports TDL.

`nix/` holds the packaging:

- `cmd.nix`: the CLI. `meta.mainProgram` is what `lib.getExe` reads, since the package installs sixteen binaries and links `tdl-gen-csharp` and `tdl-gen-mermaid` beside them (`TestPackagedBackendsShip`).
  It also installs bat's syntax as `share/bat/syntaxes/tdl.sublime-syntax`.
- `go-src.nix`: the sources the Go derivations read, so a change to a file no Go build or test reads, such as `CONTEXT.md`, `AGENTS.md`, or `.github/`, rebuilds none of them (#1690).
  `build` holds `go.mod`, `go.sum`, every `.go` file but tests, `tools/`, and `testdata/`, and every `go:embed` target, so a new embed outside it fails the build; `lint`, for `checks.golangci-lint`, adds the tests, `tools/`, and `.golangci.yml`; `test`, for `checks/lib/go.nix`, is the repository without the files it lists, so a test reading one of them fails `checks.go-test`.
- `vscode-extension.nix`: the editor extension (see [editors.md](editors.md#the-vs-code-extension)).
- `gmk.nix`: `tdl-gmk`, `cmd/tdl-gmk` built as the GNU make loadable object `lib/tdl.so`, with gnumake's header for cgo; `checks.gmk` loads it into make.
- `portable.nix`: `tdl-portable`, `tdl` and `tdl-gen-typescript` for linux, darwin, and windows, amd64 and arm64, cross-compiled with `CGO_ENABLED=0` into `<goos>-<goarch>/`, `.exe` on windows, for release assets and npm (#1385, #1432).
  The linux binaries are static; the darwin ones link only `libSystem`, as every Go binary on darwin does.
  `vendor-modules.sh` writes the `vendor/modules.txt` gomod2nix leaves out, so each binary's build info names the modules it links.
  `packages.default` links against the store's glibc loader, so it does not run outside Nix.
  `dontFixup` keeps the build platform's `strip` off the darwin/arm64 binaries, which the Go linker signs.
  `checks.tdl-portable` checks each binary's format and static linking, allows only the store paths nixpkgs' Go patches in as zoneinfo and `/etc/protocols` fallbacks, and runs the binary for the checking system over the smoke model.
- `npm.nix`: `packages.npm`, the nine npm packages packed as tarballs: `@unmango/tdl` from `npm/tdl/`, `@unmango/tdl-typescript`, the content mapper, from `npm/tdl-typescript/`, `@unmango/remark-tdl-mermaid` from `tdl-js`'s build, depending on `@unmango/tdl` at the flake's version, and one `@unmango/tdl-<os>-<cpu>` per `tdl-portable` target, with npm's `win32` for windows, written with `jq` around its two binaries and `tdl-gen-mermaid`'s portable one, with `os` and `cpu` set, which `@unmango/tdl` names in `optionalDependencies` at the flake's version.
  The build fails if any of the three `package.json`s' version, which release-please bumps, or `@unmango/tdl-typescript`'s dependency on `@unmango/tdl`, is not the flake's.
  `npm/tdl/tdl.js` is the `bin`: `lib/resolve.js`, exported as `@unmango/tdl/resolve`, finds the platform package, and its `run`, which `@unmango/tdl-typescript`'s `mapper.js` also calls for `tdl-gen-typescript`, runs the binary with the package's `bin` first on `PATH`, so `tdl` finds `tdl-gen-mermaid`, passing through arguments, stdio, and the exit status. No package has an install script.
  The shim sits beside `package.json` because `.gitignore` ignores every `bin/`.
  `checks.npm-tdl` installs `@unmango/tdl`, the checking system's platform package, and `@unmango/tdl-typescript` offline with `--ignore-scripts`, then runs `tdl version`, `tdl gen` over the smoke model for `typescript` and `mermaid`, the remark plugin's transformer, which finds `tdl` the same way, and `tsc` over the content mapper's test project, with no `tdl-gen-typescript` on `PATH`.
- `release.nix`: `packages.release`, the release assets: `tdl_<version>_<os>_<arch>.tar.gz` per linux and darwin `tdl-portable` target, and `tdl_<version>_windows_<arch>.zip` per windows one, which adds `completions/tdl.ps1`, each holding both binaries, `tdl-gen-mermaid`'s portable one, `LICENSE`, `README.md`, and `completions/` written by the build platform's `tdl`, plus `SHA256SUMS`.
  It also writes `tdl_<version>.cdx.json`, a CycloneDX SBOM `cyclonedx-gomod bin` reads from each binary's build info, merged across binaries and targets by `sbom.jq`, with no timestamp or serial number, which `SHA256SUMS` names.
  Members are sorted, owned by root, dated `SOURCE_DATE_EPOCH`, and gzipped without a name, so two builds give the same `SHA256SUMS`.
  `checks.tdl-release` holds every tarball to one file list and every zip to another, checks the SBOM names the `tdl` module, verifies the sums, and runs the checking system's `tdl`.
  The `assets` job uploads the provenance bundle beside them as `tdl_<version>.intoto.jsonl`, the suffix Scorecard's Signed-Releases check reads, and `SHA256SUMS` does not name it.
- `dotnet.nix`: the .NET plugins, built with `buildDotnetModule`, which runs their tests only under `withTests`, as `checks.dotnet-sdk` sets it, so a fixture change leaves `tdl` alone (see [plugin-sdk.md](plugin-sdk.md#net-sdk)): `tdl-gen-csharp`, compiled with Native AOT and linked by `stdenv.cc`, and the SDK's debug port, a self-contained single file.
  The same csproj packs as the nuget.org tool in `dotnet-tool.nix`.
  On darwin the AOT link names the Swift runtime and ICU, so `swift` and `darwin.ICU` are build inputs there, as in nixpkgs' own dotnet `aot` test.
- `dotnet-tool.nix`: `tdl-gen-csharp-tool`, `Tdl.Gen.CSharp.<version>.nupkg`, the same project packed as a framework-dependent .NET tool for nuget.org (#1492), with no runtime and `-p:PublishAot=false`, since AOT pins the runtime patch the package asks for.
  `checks.dotnet-tool` installs it with `dotnet tool install --tool-path` from its folder alone, with no network, and holds what `tdl gen` writes for the smoke model through the tool's shim, and every diagnostic, to what the AOT plugin writes.
- `rust.nix`: `tdl-rust`, the Rust workspace built with `rustPlatform` from `rust/Cargo.lock`, which runs its tests (see [plugin-sdk.md](plugin-sdk.md#rust-sdk)); it installs only `tdl-gen-rust_debug`, which `cmd.nix` does not ship.
- `js.nix`: `tdl-js`, the JS workspace built with `buildNpmPackage` and `importNpmLock` from `js/package-lock.json`, which runs its tests under node only under `withTests`, as its checks set it (see [plugin-sdk.md](plugin-sdk.md#js-sdk)); it installs `tdl-gen-js_debug` and `tdl-gen-mermaid` as node scripts, which nothing ships, and the remark plugin's build, which `npm.nix` packs.
- `blood.nix`: `tdl-blood`, the Blood workspace built offline from a package cache a fixed-output derivation fetches from `blood/package.lock`, which runs `blood test` (see [plugin-sdk.md](plugin-sdk.md#blood-sdk)); it installs only `tdl-gen-blood_debug`, which `cmd.nix` does not ship.
- `mermaid.nix`: `tdl-gen-mermaid`, the mermaid plugin as a Bun single executable: `bun build --compile` over `tdl-js`'s build, written into nixpkgs' own `bun` so it runs under Nix, which `cmd.nix` ships.
  `passthru.portable` cross-compiles it for the six `tdl-portable` targets into `<goos>-<goarch>/`, each written into that platform's official Bun release, fetched by hash for `bunVersion` and bundled by that version's release for the build platform, so a nixpkgs update leaves them alone.
  The linux ones need the system's glibc, unlike the Go binaries; `dontFixup` keeps strip and patchelf off them, since the bundle is a section of the executable and bun signs the darwin ones.
  `checks.tdl-gen-mermaid` runs the shipped one and this system's portable one, its loader pointed into the store, through `tdl gen` over the smoke model.
- `protoc-gen-buffa.nix`: buffa's protoc plugin, which nixpkgs lacks, fetched from crates.io by hash, for `make generate` and `checks.generate`.
- `bproto.nix`: Blood's protobuf generator, which Blood's release leaves out, built from the compiler's tag, for `make generate` and `checks.generate`.
- `tree-sitter-tdl.nix`: the grammar's Python binding in `tree-sitter/bindings/python/`, for graphify (see `docs/architecture/graphify.md`); the overlay adds it to every Python package set, and `checks.tree-sitter-tdl` runs its tests, which parse the prelude.
  The binding, `pyproject.toml`, and `setup.py` are `tree-sitter init` output with the highlights query exposed, the tests extended, and `scanner.c` listed with the sources so a source distribution carries it.
- `tree-sitter-tdl-wasm.nix`: `tree-sitter-tdl-wasm`, the grammar as `tree-sitter-tdl.wasm` for web-tree-sitter, built by `tree-sitter build --wasm` with nixpkgs' wasi32 clang as the wasi-sdk and nixpkgs' binaryen, so it never downloads either.
  `checks.tree-sitter-tdl-wasm` loads it under node with web-tree-sitter, fetched by hash, and runs `tree-sitter/corpus.mjs`, the corpus and highlights query `corpus.sh` runs natively; a web-tree-sitter bump changes its version and hash together.
- `zod.nix`: the `zod` npm package, fetched by hash, for `checks.gen-zod` and the devShell's `NODE_PATH`.
- `demo.nix`: renders `docs/demo/demo.tape`, the README's GIF, with VHS. It is a package and not a check, since it runs a browser.
  The tape's `cat`, from `docs/demo/demo.bash`, highlights everything with bat, TDL through the syntax the `tdl` package installs.
- `gate.nix`: the checks that make `nix flake check` the merge gate (#1187).
  Hercules reads a `ci.nix` or `nix/ci.nix` as its non-flake entry point in place of `herculesCI`, so neither name may exist.
  `checks.go-test` runs `go test -race ./...` with every tool the tests run on `PATH`, `packages.plugins` included, and the zod and TypeScript 5 packages on `NODE_PATH`; `checks.go-cover` writes the `-short` coverage profile to `$out/cover.profile`, a separate run, since `-race` with `-coverpkg` timed the protocompile tests out.
  Both, `checks.golangci-lint`, and `checks.treesitter` (the grammar regenerated with the treesitter devShell's CLI must be what is committed, and `tree-sitter/corpus.sh` passes) run through `checks/lib/go.nix`: the module with gomod2nix's vendored modules and no network.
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
- `checks.nix`: every regular `.nix` file in `checks/` is the check of its name without the suffix, found by reading the directory and called like a package with `checkArgs` beside `pkgs`, so a new check is one file; a check that is only a package build stays in `default.nix`.
  `checks/lib/` holds what checks share: `go.nix` (above), `smoke.nix`, which generates the smoke model for one target and runs a command over the output, and `debug.nix`, which holds a plugin SDK's debug port to the Go debug backend.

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

## CI and releases

DeepSource (`.deepsource.toml`) runs the `go`, `shell`, `secrets`, and `test-coverage` analyzers.
Coverage comes from `checks.go-cover`'s `cover.profile`, the `-short` run, which `ci.yml`'s `coverage` job uploads with OIDC; the shared Hercules jobs have no coverage effect.

CodeQL (`.github/workflows/codeql.yml`) analyses the Go `go build ./...` compiles, so neither tests nor `cmd/tdl-gmk`, and the workflows, on every pull request, every push to `main`, and weekly.
It overlaps DeepSource, but OpenSSF Scorecard's SAST check counts CodeQL and not DeepSource (#1565).
It is advisory, outside the `required` job's `needs`; triage each alert by fixing it, filing a `needs-triage` issue, or dismissing it with a reason.

The one required check is the `required` job in `.github/workflows/ci.yml`.
It needs `nix`, which calls `unmango/ci`'s `nix-ci.yml`: a wait for Hercules's `onPush.default` status, which builds every check and every package but `demo` on x86_64-linux.
No job runs the checks natively on darwin, since macOS runners spend Actions minutes; `checks.tdl-portable` still cross-compiles the darwin binaries.
It also needs `windows`, which runs `go test -short ./...` without Nix on `windows-latest` and `windows-11-arm`, `windows-npm`, which installs the npm packages `npm` packed on both and runs `tdl version`, and three jobs on `ubuntu-latest`: `npm`, which packs those npm packages, `coverage`, which uploads `checks.go-cover`'s profile, and `dotnet-deps`, which runs the NuGet lock drift check (see [plugin-sdk.md](plugin-sdk.md#net-sdk)).
`.github/workflows/scorecard.yml` runs OpenSSF Scorecard weekly, on every push to `main`, and when branch protection changes, publishing to the README badge and code scanning.
It is advisory, since a one-maintainer repository accepts low Code-Review, Contributors, and Branch-Protection scores.

`.github/workflows/release-please.yml` calls the reusable workflow in `unmango/actions` as the thecluster[bot] GitHub App (`vars.RELEASE_APP_CLIENT_ID`, `secrets.RELEASE_APP_PRIVATE_KEY`), so release PRs trigger CI and commits are signed.

When it reports a release, the `assets` job builds `packages.release` at the tag on a GitHub-hosted runner, attests every file with `actions/attest-build-provenance`, and uploads them to the release with the bundle as `tdl_<version>.intoto.jsonl`.
The `npm` job builds `packages.npm` at the tag and publishes the six platform packages, then `@unmango/tdl`, then `@unmango/tdl-typescript` and `@unmango/remark-tdl-mermaid`, through npm's trusted publishing, which needs no stored token and writes provenance; each package's trusted publisher on npmjs.com names `release-please.yml`, and a version already published is skipped.
The `nuget` job builds `packages.tdl-gen-csharp-tool` at the tag and pushes it to nuget.org through trusted publishing: `NuGet/login` trades the job's OIDC token for a short-lived key as `vars.NUGET_USER`, whose policy on nuget.org names `release-please.yml`, and `--skip-duplicate` skips a version already pushed.

`CHANGELOG.md` is excluded from treefmt and markdownlint.
