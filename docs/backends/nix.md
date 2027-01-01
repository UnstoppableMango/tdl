# Nix

The `nix` backend writes a model as nixpkgs `lib.types` option types: one `<package path>.nix` per model, a function `{ lib }:` returning an attribute set of types, whose values `builtins.toJSON` writes in the JSON wire convention.
Type your own options with them, `lib.mkOption { type = (import ./shop/billing.nix { inherit lib; }).Order; }`, or check a value with `lib.evalModules`.
[#1437](https://github.com/UnstoppableMango/tdl/issues/1437) is its spec, and its sub-issues are the phases; all four are built.

A struct is a submodule, which refuses an attribute it does not declare.
An `open` directive on a struct, or on the target block for every struct, gives it a `freeformType` instead, so an undeclared attribute passes through to `toJSON`.
It opens only the struct it is on, not one including it, and on an enum it warns.
`T?` defaults to null and is left out of the value when unset, so `toJSON` does not write it; `T | null` must be set, and may be null.
A fielded enum is a `taggedUnion`: the value's `kind`, or the attribute a `discriminant` directive names, picks the variant whose submodule checks the rest, so a field another variant declares is refused at its path.
A newtype is its base, named for the newtype in option docs, and an alias is a binding the file uses and exports, so another model can import it.
A field's default is its option's `default`, so `toJSON` writes it when the field is unset; one the field's type refuses warns and is left out.
A `where` constraint is a check on its field's or newtype's type, so a value breaking it is refused at its path; a pattern POSIX ERE cannot state, which `builtins.match` reads, warns and is not checked.
A parameterized declaration is a function from a type per parameter, `Page = T: …`, and `Page<Cart>` is the call `Page Cart`.
An extern is its dependency's attribute, `(import ./catalog.nix { inherit lib; }).Sku`, by a path from this file to that one, each placed by its block's `out`; a dependency with no `nix` block placing it by `out` skips what names the extern.
A `foreign` directive on a declaration, a primitive, or an extern in its own package's block names a Nix expression, with `lib` in scope, used in place of the generated type: `Port => foreign("lib.types.port")`.
A target-block `file` directive names the file in place of the package's path.

## Features

What the backend does with each feature of the language today, measured by `make features` against `testdata/features`.
Yes generates it, Warns loses part of it under the loss codes named, which `tdl.toml` can allow, and No skips it or refuses the model.
Planned names the phase that will generate it.
No importer is planned, so every Import cell is No.

<!-- tdl:features nix -->

| Feature | Generate | Import | Target spelling | Notes |
| --- | --- | --- | --- | --- |
| Entity, value, and mixin | Yes | No | a `submodule` | Entities, values, and mixins are all submodules, closed to undeclared attributes unless `open`. |
| Mixin `include` | Yes | No | the mixin's options, copied in | |
| Fieldless enum | Yes | No | `types.enum` of the wire values | A `wire` directive on a variant renames its wire value. |
| Fielded enum | Yes | No | a `taggedUnion` of submodules, told apart by `kind` | A `discriminant` directive renames `kind`; each variant's holds only its wire value. |
| Newtype | Warns (`lossy.newtype`) | No | its base, under its own `name` and `description` | |
| Alias | Yes | No | a `let` binding, which the file exports | |
| Optional and nullable | Yes | No | `T?` left out of the value when unset, a nullable one a required `nullOr` | |
| List, set, and map | Yes | No | `listOf`, `listOf` refusing duplicates, and `attrsOf` | A map's key is a string, a string's wire form, or a fieldless enum. |
| `min` | Yes | No | `min` in a `checked` type, or `types.ints.between` and `types.numbers.between` with `max` | |
| `max` | Yes | No | `max` in a `checked` type, or `types.ints.between` and `types.numbers.between` with `min` | |
| `length` | Yes | No | `minLength` and `maxLength` in a `checked` type | A string counts code points, as TDL does, not bytes. |
| `matches` | Yes | No | `matches` in a `checked` type, a POSIX ERE for `builtins.match` | A pattern ERE cannot state, such as one with a word boundary, a line anchor, or a lone class reaching past ASCII, warns. |
| `oneOf` | Yes | No | `types.enum`, or `oneOf` in a `checked` type | |
| `unique` | Yes | No | `unique` in a `checked` type | |
| `owned` | Yes | No | | |
| Field default | Yes | No | the option's `default` | One the field's type or a checked constraint refuses, or on `T?`, warns and is left out. |
| `key` directive | No | No | | The target has no methods. |
| `name` directive | Yes | No | the declaration's attribute | On a field it warns, since `wire` renames a JSON key. |
| `number` directive | No | No | | The target has no field numbers. |
| Doc comment | Yes | No | `#` comments, and a field's `description` | |
| Type parameters | Yes | No | a function from a type per parameter, applied by a call | A `requires` clause, and a parameter applied to arguments, warn; a parameterized alias is not generated. |
| Class | Warns (`lossy.class`) | No | | Conformance checks nothing at evaluation. |
| Unit | Warns (`lossy.unit`) | No | | A unit-typed field is its base type. |
| Function type | Warns (`lossy.unsupported`) | No | | |
| Import and extern | Yes | No | the dependency's file, imported by a path relative to this one | Both files are placed by their blocks' `out` directives. |

<!-- /tdl:features -->
