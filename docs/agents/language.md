# Language conventions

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

Update `docs/spec.md` and `docs/grammar.ebnf` with any grammar or lexer change, then run `command make treesitter` and `make textmate` and read the diffs.
After a change to the spec or the prelude, run `command make skills`.
