# Plugins in any language

Design document.
All of it is built.

[plugins.md](plugins.md) promises that built-in backends get no richer interface than a plugin, and that when a backend needs something the protocol cannot express, the protocol changes.
The wire keeps that promise, and the libraries do not.
Every Go backend leans on `backend/internal/emit`, about 1,900 lines that resolve types, follow references, number fields, normalize constraints, and print TDL for round trips.
A plugin in another language receives the same model and must rebuild all of it, and drift from the Go backends wherever it gets one rule differently.

This design moves what is a fact about the model into the host, ships it in the request, and leaves each language a small SDK for what depends on the backend's own decisions.
Its first consumer is a C# backend written in C#, which reaches the .NET compiler's own knowledge of the language through Roslyn.

## What moves

`emit` holds three kinds of code:

| Kind | Share of `emit` | Examples | Where it goes |
| --- | --- | --- | --- |
| Facts | about half | type forms, alias and newtype expansion, references, numbering, length bounds, TDL source text | the host, shipped as data |
| Decisions | a little under half | diagnostics and loss codes, the cascade over what a backend skipped, case styles, annotation muting | an SDK per language |
| Language policy | a few percent | JSDoc and ApexDoc comment blocks | one backend |

A fact is a pure function of the model, the target, and its directives.
Computing it once in the host makes every backend agree by construction, so a rule fixed once is fixed for every language.

A decision needs something only the backend knows, such as which declarations it refused.
The SDK for it is small, and each SDK holds the same rules over the same facts.

## Analysis

A `Request` gains an `Analysis`, beside the model rather than inside it, since the model is lowering's output and the analysis is derived from it for one target.

```proto
message Analysis {
  repeated TypeView types = 1;  // indexed like Model.types
  repeated DeclView decls = 2;  // indexed like Model.decls
}
```

### Types

A `TypeView` is what `emit.Resolve` answers today, for every entry in the type table:

- the form: primitive, list, set, map, option, nullable, named, extern, parameter, or unit;
- the element and key, as type IDs, with aliases already expanded;
- the primitive's name, the declaration, or the extern;
- a unit's base dimensions, spelled once by the host (`kg*m*s^-2`), so every backend's brand or type for a quantity agrees;
- a refusal, when the type is one no schema backend can write: a reason, the name it is about, and the position.
  Each SDK words the message, since some name the target language.

Forms are matched by the prelude's spellings, as lowering matches them, so a replaced prelude still reaches every plugin the same way.
A backend with generics reads the parameter and unit forms; one without reads the refusal.

### Declarations

A `DeclView` holds, per declaration:

- whether it is the model's own or the prelude's, instead of each plugin comparing filenames;
- the declarations it names through fields, variants, a newtype base, and type arguments, aliases expanded, which turns the cascade into a short loop over IDs;
- for an enum, whether a variant carries fields, and the discriminant the wire convention gives it;
- for a newtype, the type at the end of its chain;
- for a class, whether it is in a `requires` cycle, and for each instance, whether it can become an implementation and why not;
- the words of its name, `userID` as `user`, `ID`, so every SDK cases names identically.

Fields, variants, and constraints gain the same kind of view:

- **Fields and variants.** Each gets its number under the backend's rule (see [Numbering](#numbering)) and its name's words.
  A structure's or variant's field also gets the declarations its type names, walked as the declaration's references are, so a backend drawing an edge per field, such as `mermaid` or `likec4`, need not walk types itself.
- **Constraints.** Each gets its TDL source text, its `length` bounds normalized to an inclusive range, and whether its `matches` pattern is RE2.
  A length that can never hold becomes a host diagnostic, reported once, before any backend runs.
  A pattern RE2 refuses is not one, since a target with an ECMAScript engine reads a lookahead; the view says so, and a backend whose engine is RE2's decides.

### Directives

The request carries only the directives for its target, so `Find` stops filtering.
`DirectiveSpec` gains a placement, block, declaration, field, variant, or extern, so `tdl` reports a misplaced directive at its position, as it already reports a wrong arity.
It also gains an optional list of allowed values, for directives such as `draft` and `openapi` that take one of a few strings.

## Numbering

A backend that numbers members declares its rules in the handshake, as it declares its directives:

```proto
message Numbering {
  NumberRule fields = 1; // a structure's fields, a fielded enum's variants, a variant's fields
  NumberRule values = 2; // a fieldless enum's variants
  string reserve = 3;    // a declaration directive naming numbers its fields may not take
  string inline = 4;     // a field directive numbering its enum's variants in the field's place
}

message NumberRule {
  int64 max = 1;
  repeated tdl.ir.v1.Range reserved = 2;
}
```

Numbers start at 1.
The host applies `number` pins and allocates the lowest free number to each remaining member, writing it on the member's view.
It reports a pin out of range, on a reserved number, or shared with another pin before generating anything.
Protobuf and Thrift declare rules; Protobuf also names `reserved` and `oneof`.
A backend that does not number declares none and receives no numbers.

## Round trips and import

Under `annotate`, six backends write the TDL a target cannot express into annotations.
That text comes from `internal/unlower` and `ast`, which only Go can call.
The analysis therefore carries it, each top-level item, declaration, field, and conformance list as source, plus the imports and the target block, so a plugin copies text rather than printing TDL.
`Analysis.source` holds the items in order, each declaration's with its name and conformance list, and the target block without its `annotate` directive; each field's `MemberView` holds its source and its deprecation apart, since a target that carries deprecation itself copies the field without it.
The host fills them only under `annotate`.

The import direction has the same problem in reverse: `backend/internal/reverse` builds an `ast.File` and lowers it with `sema` inside the plugin.
An `ImportResponse` may carry TDL source instead of a model, and the host parses and lowers it, as `tdl import` already lowers its own printed output again.
The source is lowered with no loader, as `backend/internal/reverse` lowers what it reads, so it may not import another file.
A plugin that returns a model keeps working.

## SDKs

An SDK wraps the generated protobuf types with what remains:

- a session holding the request and its diagnostics;
- positioned warnings and errors, with the loss codes in [reverse.md](reverse.md#loss-codes);
- the cascade, skipping and warning on every declaration naming a refused one;
- name lookup through a `name` directive, and case styles over the shipped words;
- the annotation helpers that mute a loss warning a carried annotation recovers.

`emit` becomes the Go SDK, reading the analysis instead of computing it.
Built-in backends keep calling it in process, and `TestHostsAgree` still holds them to the same bytes over a pipe.

The .NET SDK, `Tdl.Plugin`, is a library holding the C# types `protoc` generates for both protos, framing over stdio, and the list above.
Its `Server.Run(params IBackend[])` serves several backends from one `Program.cs` with the Go SDK's dispatch rules ([plugins.md](plugins.md#serving-several-backends)), so `tdl-gen-csharp` and `tdl-gen-fsharp` can be links to one Native AOT binary.
Under Native AOT it reads the executable's name from `Environment.GetCommandLineArgs()[0]`, the name the process was started under, since `Environment.ProcessPath` resolves the link; a framework-dependent build, such as the nuget.org tool, sees its `.dll` there, so it serves several backends only to a host that sends the target.
The Rust SDK, `tdl-plugin` in `rust/` (#1364), holds the types buffa generates for both protos, the same framing, and the list above but the annotation helpers, which wait for a Rust backend that imports.
The JS/TS SDK, `@unmango/tdl-plugin` in `js/` (#1480), holds the types protobuf-es generates for both protos, the same framing, and the same list but the annotation helpers, and runs on Node and Bun.
The Blood SDK, `tdl.plugin` in `blood/` (#1893), holds the types bproto generates for both protos, the same framing, and a session with positioned diagnostics; the rest of the list waits for the Blood backend (#1892).
A loss code table shared by every SDK is checked against `reverse.md`, as `emit.LossCodes` is today.

## The C# backend as a .NET plugin

`tdl-gen-csharp` becomes a .NET program built on `Tdl.Plugin` and Roslyn.

- **Syntax.** `SyntaxFactory` builds the output, and `SyntaxFacts` decides which names need `@`, so a keyword a new C# version adds is escaped without anyone updating a list.
- **Checking.** Tests compile the output in process with `CSharpCompilation` and report diagnostics as failures, without writing a project or running `dotnet build`.
  The runtime tests, equality, keys, and defaults, load the compiled assembly and call it.
- **Sharing with F#.** The primitive mapping, namespace derivation, `foreign` and `attribute` parsing, and the .NET regex printer move from `backend/internal/dotnet` into a .NET library.
  The planned `fsharp` backend can then be written in F#, using the F# compiler service the way C# uses Roslyn.
- **Output.** It does not change: [csharp-backend.md](csharp-backend.md) still describes what is generated, and the conformance and smoke tests still build it.

### Shipping

`tdl` resolves `tdl-gen-csharp` on `PATH`, as it resolves any plugin, and the registry loses its `csharp` entry.

The Nix package builds the plugin with `buildDotnetModule` from a lock file, and `tdl`'s package puts it beside the Go binaries.
A user generating C# almost always has the .NET SDK already, but the plugin should not depend on it.
Native AOT produces one binary with no runtime, and `Tdl.Plugin` and Google.Protobuf's binary format are written to trim.
Roslyn is not marked trimming-safe, so the first build publishes a self-contained, ReadyToRun single file, and AOT replaces it once a trimmed build passes the conformance corpus.

## Testing a plugin outside Go

`internal/gen` already records protocol exchanges in `testdata/plugin/` for other implementations to replay.
The .NET test project replays them, so the framing and the handshake are checked against the host's own bytes.
They are recorded in the wire encoding as well as in protobuf text, since the .NET library reads no text format.

The conformance and smoke corpora reach the C# plugin through a Go test that runs `tdl-gen-csharp` from `PATH` and builds what it writes, skipped without it, as the `smithy` and `typescript` import tests skip without their tools.
`checks.gen-csharp` always runs it.

## Open questions

1. **The Go C# backend.** #1082 and #1083 implement phases 1 and 2 in Go, green.
   Merging them pins the output with tests the port must match, at the cost of code deleted later.
   Closing them leaves the design doc and the tests' expectations as the reference.
1. **Analysis on demand.** The host could compute the analysis only for a plugin that asks for it in the handshake. Computing it always is simpler, and the cost is small next to lowering.
1. **gRPC.** Nothing here needs it, since a plugin is one process serving one stream. [grpc-transport.md](https://github.com/UnstoppableMango/tdl/blob/fc0682d/docs/design/grpc-transport.md) designs it separately, as a transport a plugin may choose.

## The SDKs in this repository

### .NET SDK

`dotnet/` holds `Tdl.Plugin`, the SDK a backend written in .NET builds on, its tests, `Tdl.Plugin.Debug`, a port of `backend/debug` served as `tdl-gen-dotnet_debug`, and the `csharp` backend with `Tdl.DotNet` (see [backends.md](backends.md)).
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
The SDK holds framing (`Conn`), the handshake answered from a `Description` (`serve`, `run`, and `serve_all` and `run_all` for a plugin serving several backends, chosen at the handshake as the Go SDK does), a `Session` over the request and its analysis, diagnostics with loss codes, the cascade (`Skipped`), and case styles over name words.
Like the .NET SDK it computes no fact the analysis carries, and `Session::new` returns an error for a request without one.
A session finds a node's view by the node's address in the request, as the .NET SDK compares references, so a node cloned out of the request has none.
`lossy` reports output loss and `lose` read-back loss, which reports only under `readback` and never under `annotate`; annotation and import helpers wait for a Rust backend that imports.
`tdl-plugin/src/generated/` is `buf generate` output from buffa's `protoc-gen-buffa`, one self-contained file per package (`file_per_package`, `strategy: all`) without views, and leaving out `pb` as the C# entry does; prost and rust-protobuf v3 cannot read Editions 2024.
`buffa` is pinned exactly in `rust/Cargo.toml` to the version `nix/protoc-gen-buffa.nix` builds, since the generated code targets one runtime; bump both together and regenerate, since `.github/renovate.json` leaves `buffa` alone.
The SDK's tests check the loss codes against `reverse.md` and the session, the framing, and the handshake; the debug port's replay `testdata/plugin/*.binpb` byte for byte, in process and over a connection.
`checks.rust-sdk` builds and tests the workspace with no network, and `checks.gen-rust-debug` runs the debug port through `tdl gen` beside the Go backend.

### JS SDK

`js/` is an npm workspace holding `@unmango/tdl-plugin` (`js/tdl-plugin`), the SDK a backend written in TypeScript builds on, and `js/tdl-plugin-debug`, a port of `backend/debug` served as `tdl-gen-js_debug` (#1480).
The Mermaid backend, `js/tdl-gen-mermaid`, builds on it (see [backends.md](backends.md)); the SDK is not published.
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

### Blood SDK

`blood/` is a Blood workspace holding `tdl.plugin`, the SDK a backend written in [Blood](https://github.com/anomalyco/blood) builds on, and `tdl.plugin.debug`, a port of `backend/debug` served as `tdl-gen-blood_debug`.
The `blood` backend (#1892) will join them; the SDK and the debug port are not published.
The workspace also holds `tdl`, the runtime package the backend's output will depend on by `.Git { url, tag, path: "blood/tdl" }` at the release tag release-please cuts, since a tag is how Blood publishes a package.
It holds wrappers for the types whose JSON `std.Json` does not write as the wire convention does, since Blood's orphan rule forbids an impl on a std type: `Uuid`, `Date`, `Instant` and `Duration` as strings, `Bytes` as padded base64, `Set<T>` as a list, `KeyMap<K, V>` as an object keyed by each key's JSON text, and `Box<T>` as what it holds.
Each wrapper's `value` is the std type it wraps, except `Duration`'s, which `Duration.from_std` fills and refuses when negative, because ISO 8601 cannot write it.
`Set` and `KeyMap` hash without regard to order, so a generated struct holding one can derive `Hash`.
It also holds `unique`, the `unique` constraint's check; a `where` rule cannot call a generic function, and Blood 0.0.28 refuses any rule over a `Vec` ("aggregate checks are not built"), so a list's constraints need a home other than a refined alias.
The SDK holds framing (`Conn` over `std.sys.Stdio`, and `send`), the handshake answered from a `Description` (`serve`, `run`), and a `Session` over the request and its analysis, collecting positioned warnings and errors.
It serves one backend: a handshake naming another target, or asking to import, is refused.
Like the other SDKs it computes no fact the analysis carries, and `Session.new` fails for a request without one.
`plugin/generated/` is `bproto` output, written by `blood/generate.sh`, which `make generate` runs.
`bproto` reads proto3 alone, so the script first rewrites `proto/` as proto3, which the wire cannot tell apart from Editions 2024 with implicit presence: fields with explicit presence become `optional`, and the `pb` options go.
The Blood compiler comes from the `blood` flake input (`git+https://gitea.thecluster.io/nix/blood`), pinned in `flake.lock` to one release, and `workspace.blood` names that release as its `toolchain`.
Blood's release leaves `bproto` out, so `nix/bproto.nix` builds it from the same tag, and the devShell carries both.
`package.lock` pins Blood's `proto` package, which the generated types need; `nix/blood.nix` fetches it into a package cache in a fixed-output derivation, so update its hash with the lock.
The SDK's tests check the framing, the handshake, and the session; the runtime package's hold each codec to the wire convention's spellings; the debug port's replay `testdata/plugin/*.binpb` byte for byte, in process and over a connection.
`checks.blood-sdk` builds the workspace and runs `blood test` with no network, `checks.gen-blood-debug` runs the debug port through `tdl gen` beside the Go backend, and `checks.generate` diffs `plugin/generated/` as it does the other SDKs' types.
