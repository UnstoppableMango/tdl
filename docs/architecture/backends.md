# Backends

How the backends in this repository are built: what they share, the rules every one follows, and the backends without a page of their own.

`backend/internal/emit` holds what every generator shares, reading `internal/analysis` through the request: which declarations belong to the model, reading one target's directives, positioned warnings, case helpers, `Numbers` for field numbering, `Cascade` (skip every declaration naming a skipped one), and `Resolve`, which expands a type reference to the prelude shape or declaration it names.
It also holds the rules more than one target reads: the JSON wire convention (`Discriminant`, `Tag`, a variant's wire value from the `wire` directive every JSON backend declares, and `CheckTags`, which refuses two variants one wire value; `Key`, a field's JSON key from the same directive, and `Property` and `WarnPropertyName`, for a target whose properties are JSON keys, where a field's `name` still renames the property but warns), `Length` and `Pattern` for the `length` and `matches` constraints, `Narrow`, the narrowed type (a literal union or a tuple) a target with literal and tuple types writes for a `oneOf`, a small integer range, or a list's small exact length, `ECMAScript`, which prints a parsed pattern so a JavaScript engine matches what RE2 does, `ECMAScriptSource`, the same as a RegExp's source for JSON Schema's `pattern`, `NeedsUnicode`, whether that source reads differently without the `u` flag, `Backtracks`, which refuses a pattern shape a backtracking engine takes exponential time on, `Surrogates`, which refuses a pattern naming a code point only JavaScript can see, `ERE`, which prints a parsed pattern as a POSIX ERE over UTF-8 bytes matching the whole of each string RE2 finds it in, or says why it cannot, and `PlanInterfaces`, the class plan for a target that writes a class as a nominal interface.
`Resolve` refuses type parameters and arguments unless the session sets `Generics`, which gives a `Param` ref and a declaration's type arguments in `Ref.Args`; nix sets it, and Go and Haskell walk types themselves.
`Resolve` refuses a function type unless the session sets `Functions`, which gives a `Func` ref with its `Params`, each named as the model names it or unnamed, and its `Result`, nil for none; TypeScript sets it.
`Resolve` returns a union as the enum it lowers to, so a backend with no union type writes that enum; `Session.Union` lists the enum's alternatives, each with its type and whether it carries the discriminant in JSON. `CheckUnion` refuses a struct alternative with a property named as the discriminant.
`backend/internal/irtest` builds `*ir.Model` values for backend tests, seeded with the prelude and the `Entity` class.

Every backend reports what it cannot generate as a positioned warning rather than emitting something wrong, and skips a declaration that names a skipped one, so its output compiles.

Backends with a page of their own are described there: [go](go-backend.md), [csharp](csharp-backend.md), [haskell](haskell-backend.md), [likec4](likec4-backend.md), [mermaid](mermaid-backend.md), [salesforce](salesforce-backend.md), and [zod](zod-backend.md).

- `backend/protobuf`: `.proto` files in the directories the package spells, named for its last segment unless a `file` directive says otherwise.
  Proto3 unless an `edition` directive names one; under an edition, `T?` carries no `optional`.
  A fielded enum is a message holding a oneof of per-variant messages; a newtype expands to its base.
  A union's oneof holds each alternative; a list or a map, which a oneof cannot hold, is nested in a message with one field, `value`.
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
  A union's member is its alternative, with no struct between; a member a keyword would name, such as `string`, is suffixed `Value`.
  Tests parse and resolve every response with thriftgo.
  It imports one file: `reverse.go` reads thriftgo's AST, which has no positions, so `locate` scans the source for each definition's keyword; `annotate.go` writes the loss warnings and, under `annotate`, `tdl.*` annotations, encoding a value so thriftgo's partial unescaping reads it back.
  `Normalize` is its normal form for the round-trip corpus.
- `backend/smithy`: one Smithy IDL 2.0 file per model.
  Each list or map a field holds becomes a named shape (`LineItemList`, `StringLongMap`); a shadowed prelude shape is written `smithy.api#`.
  A union's member targets its alternative, with no structure between.
  Non-optional fields are `@required`, and an optional element makes a collection `@sparse`.
  `shapes.go` is the shape model both directions share: generating builds shapes and renders them, and import reads them from the CLI's JSON AST.
  Tests run `smithy validate` unless `-short`; `checks.gen-smithy` always does.
  It imports: `reverse.go` runs `smithy ast` from `PATH` and reads the JSON, which has no positions, so `locate` scans the source for each shape's statement; without the CLI import fails, and its tests skip only under `-short`.
  `annotate.go` writes the loss warnings and, under `annotate`, `metadata tdl` and a `tdl#source` trait on each declaration whose shapes the reader does not read back as it.
  `Normalize` is its normal form for the round-trip corpus.
- `backend/graphql`: one schema per model, output types only.
  Primitives GraphQL lacks, including 64-bit and unsigned integers, become custom scalars declared on use.
  A fielded enum is a union of object types; a fieldless variant gets `_: Boolean`; a map is a warning.
  A union's struct alternative is a member itself; any other alternative is wrapped in an object type with one field, `value`.
  It imports one file: `reverse.go` reads gqlparser's schema document, taking the package from the file's name; `annotate.go` writes the loss warnings and, under `annotate`, `@tdl` directives, which the schema then defines.
  Tests validate every response with `vektah/gqlparser`.
- `backend/typescript`: one `.ts` file per model of JSON wire types, with no runtime code but a newtype's constructor under `construct` or `brand`.
  A set is an array, a map a `Record`, unrepresentable primitives a string, a newtype a plain alias, or under `brand` one intersected with a brand keyed by its qualified name, which import reads back.
  A fielded enum is a union discriminated on `kind`, renamed by a `discriminant` directive.
  A union is written where it is used and declares nothing: a struct alternative is `Card & { kind: "Card" }`, a fielded enum alternative is `{ kind: "Payment"; value: Payment }`, and any other alternative is its type.
  Import reads a union back only under `annotate`; an alternative from another package warns, since its JSON shape is unknown.
  A function type is a TypeScript function type, `(id: string) => Widget`, with `void` for no result, `arg0` for an unnamed parameter, and a trailing `_` on a keyword; import reads one back only under `annotate`.
  `construct.go` writes the constructor, a function named for the newtype that casts its base and throws a `RangeError` for each constraint the type cannot state, `matches` only under `patterns`; import reads one back as a `construct` directive.
  An extern is imported with `import type`, through `backend/internal/ts`'s `imports.go`: from the module a `foreign` directive names, or from its dependency's file by a path relative to this one, which both blocks' `out` directives place.
  A narrowed type from `emit.Narrow` is written as a literal union, which warns only that it reads back as `oneOf`, or a tuple, which import reads back as a list with its `length`.
  Tests run `tsc --noEmit --strict` unless `-short`; `checks.gen-typescript` always does.
  It imports one file: `reverse.go` runs the embedded `outline.js` under `node` with TypeScript 5's compiler API, `lib/typescript.js`, from `tsc`'s package on `PATH` or a `typescript` package on `NODE_PATH`, since TypeScript 7's native `tsc` has none, and reads the JSON outline it writes; without both, import fails, and its tests skip only under `-short`.
  `annotate.go` writes the loss warnings and, under `annotate`, JSDoc `@tdl` tags, carrying a declaration whole where it loses anything.
  `Normalize` is its normal form for the round-trip corpus.
  `mapper.go` is a TypeScript 7.1 content mapper, served by `tdl-gen-typescript content-mapper`: tsc sends it a `.tdl` file and it lowers the file and returns the module this backend writes, importing an extern from its `.tdl` file; `TestMapperUnderTsc` runs a tsc of 7.1 or later, through `npm/tdl-typescript/` and `npm/tdl/` as they ship.
  See `docs/architecture/typescript-content-mapper.md`.
- `backend/jsonschema`: one `.schema.json` document per model, every declaration under `$defs`.
  A fielded enum is a `oneOf` discriminated on `kind`, as in TypeScript; a newtype is a definition with its own constraints, and a base newtype is a `$ref`.
  A union is a definition holding a `oneOf`: a struct alternative is an `allOf` of its `$ref` and its discriminant, a fielded enum alternative is an object of its discriminant and a `value`, and any other alternative is its type.
  A closed struct refuses the discriminant, so a union naming one warns and is skipped.
  `where` constraints become keywords (`minimum`, `pattern`, `minLength`, ...) chosen by what the constrained type holds, and one with no keyword warns.
  A `matches` is printed by `emit.ECMAScriptSource` for a validator's `u` mode; under a dialect that does not ask for it (draft-07, OpenAPI 3.0 and 2.0) one reading differently without it warns under `lossy.constraint`, and one RE2, `emit.Surrogates`, or `emit.Backtracks` refuses warns and is not written.
  Tests compile documents with `internal/schematest.Engine`, which reads the printer's ECMAScript-only escapes back into RE2.
  `draft` picks 2020-12 or draft-07, `root` names the declaration the document validates, `id` sets `$id`, and `closed` refuses undeclared properties.
  Tests compile every response with `santhosh-tekuri/jsonschema` and validate instances against it; `checks.gen-jsonschema` runs `check-jsonschema`.
  The definitions come from `backend/internal/jsonschema`, shared with `openapi`; a `Dialect` there states what differs between the documents the two write.
- `backend/openapi`: one OpenAPI document per model holding schemas and an empty `paths`, YAML by default or JSON under `format("json")`.
  `openapi` picks the version: `3.1` (the default, JSON Schema 2020-12), `3.0` (`nullable`, no `$ref` siblings), or `2.0` (`definitions`, `x-nullable`).
  A fielded enum is a `oneOf` of one component per variant with a `discriminator`; 2.0 has no `oneOf`, so there it warns and is skipped.
  A union whose alternatives all carry the discriminant is the same, one component per alternative; any other union is a `oneOf` with no `discriminator`, and 2.0 warns.
  `title` and `version` set `info`; `name`, `discriminant`, and `closed` mean what they mean in `jsonschema`.
  Tests validate every response against the OpenAPI Initiative's schema for its version, vendored in `backend/openapi/testdata/`; `checks.gen-openapi` runs `vacuum lint` on all three versions.
- `backend/nix` (`nix`): one `<package path>.nix` per model, or the file a `file` directive in the target block names: `{ lib }:` binding every declaration in one `let` and returning the set of all of them, `lib.types` option types whose values are the JSON wire convention.
  A struct is `struct`, a submodule the file declares whose value leaves out an unset `T?`, which `optional` marks, and under `open` it takes undeclared attributes through a `freeformType`; `T | null` is `nullable`, a `nullOr` with no empty value, so it must be set.
  `after` wraps a type's merge, through `merge.v2` and `substSubModules`, for `struct` and `set`; a struct reached from itself is `opaque` where it is named, so option docs end.
  A fieldless enum is `types.enum` of its wire values, a set is `set`, a `listOf` whose merged value refuses duplicates, and a map `attrsOf`, or `keyed` when its key is a string's wire form or a fieldless enum; any other key warns under `lossy.collection`.
  A primitive JSON writes as a string is a `strMatching` its wire form, and `uint64` warns under `lossy.primitive`.
  A newtype is its base under its own `name` and `description` (`lossy.newtype`), and a reference written through an alias names the alias's binding, which `emit.Ref.Alias` carries.
  A fielded enum is `taggedUnion`, which picks a variant's `struct` by the discriminant, renamed by `discriminant`, and delegates the merge to it; each variant's discriminant option is an `enum` of its one wire value.
  A default is the option's `default`, checked in `default.go` against the field's type, so one the type refuses, or one on `T?`, warns under `lossy.default` and is left out.
  A constraint, in `constraints.go`, is a field's or a newtype's type passed to `checked`, which adds one `addCheck` per key it names (`min`, `maxLength`, `matches`, `oneOf`, `unique`, ...); `min` and `max` alone on `types.int` or `types.number` are `between`, and `oneOf` alone on a primitive is `types.enum`.
  A length counts code points; a pattern is `emit.ERE`'s, and one it cannot print warns under `lossy.constraint`, as does a constraint on a type with no check for it.
  A default a checked constraint refuses warns under `lossy.default`.
  A parameterized declaration is a function from a type per parameter, which `generic.go` writes before the body, and an application is a call; a parameter its declaration does not own, reached through a parameterized alias, skips what uses it under `lossy.generic`.
  An extern is `(import <path> { inherit lib; }).<attr>`, by a path from this file to its dependency's, each placed by its block's `out` through `ts.Placed`; a dependency with no `nix` block placing it by `out` skips what names the extern.
  A `foreign` directive's expression is bound in place of a declaration's type, used for a primitive or an extern, and any constraint on it warns under `lossy.constraint`.
  All four phases of #1437 are built.
  Tests run `nixfmt --check` when it is on `PATH`, and evaluate values through `lib.evalModules` when `nix-instantiate` and `<nixpkgs>` are found; `checks.gen-nix` always does both over the smoke model with `testdata/nix/smoke.nix`.
- `backend/debug`: describes the model it was given, to exercise the protocol.
- `backend/yolo` (`yolo`): the delegated backend (see `CONTEXT.md`, #1505), served only as `tdl-gen-yolo` and never compiled into `tdl`, so `tdl` links no model client; `nix/cmd.nix` ships it.
  It holds one conversation per request with a language model through a `Provider`, and the model answers with `write_file` and `report_loss` tool calls.
  The `provider` directive picks it: `anthropic`, the default, through `anthropic-sdk-go` with `ANTHROPIC_API_KEY`, or `openai` (`openai.go`), Chat Completions through `openai-go` against `OPENAI_BASE_URL` with `OPENAI_API_KEY`, either alone enough, for OpenAI and the servers speaking its API (#1513).
  The prompt (`prompt.go`) is the model as TDL, the target block's `language` (required), `prompt`, the loss codes, the JSON wire convention, and the `tdl-modeling` skill's references (the spec, the grammar, and the prelude), read from `skills.FS`; `model` picks the model, `claude-opus-5-5` by default and required under `openai`, and `effort` the effort it spends, `medium` by default; under `openai` it is sent as `reasoning_effort` only when written, and only `low`, `medium`, or `high`.
  A path that is absolute or holds `..` ends the conversation with an error and nothing written; a `report_loss` with an unknown code or name is refused back to the model, and the rest become positioned warnings under their codes.
  For each import the prompt also shows the dependency's `language` and output directory, the declarations its externs name, their `foreign` mappings, and the files the dependency's own `yolo` block last wrote, which `gen.Depend` sends a nondeterministic backend; an extern with no `foreign` and no such files warns `lossy.unsupported`.
  A missing key is an error before anything is sent, and a conversation is cut off after 50 turns, counted across every try.
  Under the host's `check` directive it reads the same `tdl.toml` the host does, the nearest above the model's file, lists the command lines in the prompt, and runs them through `host.Checks` each time the model ends its turn; `tries(N)` (3 by default) caps its answers, so a failure goes back to the model as a message at most N-1 times, and the last answer's failure is an error that writes nothing, while a command that is not found is an error at once.
  A case holding a `tdl.toml` runs its checks.
  `TDL_YOLO_REPLAY` names a directory whose `conversation.json` a `Replay` answers from instead, refusing a conversation other than the one it recorded; the recorded system prompt holds a marker in place of the references.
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

[schema-backends.md](schema-backends.md) maps the seven schema backends.
[reverse.md](reverse.md) is the import direction, target language to TDL, and #972 tracks the remaining importers.
`backend/internal/roundtrip` runs a backend forward and back over `testdata/roundtrip/<target>/<case>/`; its `targets` table holds every backend but those in `exempt` (`debug` and `yolo`), with each one's normal form, and `TestEveryTargetIsCovered` checks it against `cmd/`.
A target whose reader cannot yet read back every model sets `Pending`, which skips smoke, `TestConformanceComesBack`, and `TestLossKinds` for it.
A model-first case's `lossy.golden` holds the codes generating with `readback` reports, and generating with `annotate` must warn exactly what generating with neither does.
`TestConformanceComesBack` also takes every conformance case without an import through each target that imports, and `TestLossKinds` holds each such target to both kinds of loss.
`testdata/gen/smoke/source.tdl` exercises the whole mapping, with a target block for each schema backend and for `salesforce`; the nix checks generate from it and run each language's tool on the output.

## Feature tables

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
