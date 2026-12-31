# A convention is a block that targets follow

ADR-0001 set aside a third kind of fact, the convention: one several targets must agree on only because they share an encoding or an API style, such as a property's JSON name.
Each target block repeated it, since nothing let it be written once.
We give a convention a block, `convention json { Order.shipOn => wire("ship_on") }`, with the entries and paths of a target block.
A convention has a name and a set of typed directives.
`tdl` declares `json`, because the spec defines the wire convention; a plugin declares any other.
A backend lists the conventions it follows in its handshake reply, reads their entries beneath the entries of its block, and accepts their directives in its block.

## Considered Options

- **A shared target block, `target json for pkg { ... }`.** It needs no keyword, but a convention generates nothing, so `tdl gen --target json` would have no meaning and a reader could not tell a backend from a convention.
- **A scope on each entry, as Azure's TypeSpec client generator does** (`wire("ship_on", scope: "go, typescript")`). The author would list targets on every entry and revisit each one when a target is added.
- **The facts in the model.** ADR-0001 already ruled that out: a JSON name is true of an encoding and of nothing in the domain.

## Consequences

- A fact shared through a convention is overridden for one target by writing the same directive in that target's block, under the precedence of ADR-0004.
- A model with one target needs no convention block: a target accepts the directives of a convention it follows.
- An entry from a convention reaches a backend marked with the convention's name, as an entry from a class is marked with the class.
- `tdl` warns when a convention has a block and no target in the project follows it, and when one follower reads a directive another does not, since their outputs then disagree.
- Google's API annotations are a convention, `aip`, that `protobuf` follows. It behaves like plain `protobuf` directives until a second backend reads it.
- Decided through the wayfinder map #1418; the detail is in the resolution of #1425.
