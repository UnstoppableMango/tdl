# The nearer target block wins, then the more specific path

A model's target facts are read from several places: a target's block for one package, a project block that names no package, a convention's block, and the blocks a dependency ships (#1886).
Two of them can give the same node the same directive, so one must win.
We decide per directive name, in two steps.
The nearer block wins first: the package block, then the project block, then a convention's block, then a dependency's.
Within one block the more specific path wins: a declaration's field, then the declaration itself, then a mixin's, then a class's with a subclass ahead of the class it requires, then a kind selector's, then `@*`.
Two entries left equal after both steps are an error, unless the backend declares the directive repeatable.

This extends a rule already in place for dependencies, where a root entry beats any dependency entry whatever its specificity (#1215).

## Considered Options

- **Specificity alone, across every block.** A project block's `Order.total => number(7)` would then beat a package block's `Entity => ...`, and a reader would have to hold every block in mind to know which entry applies. With nearness first, the block nearest the package always has the last word.
- **Order of appearance, last wins, as buf managed mode does.** Blocks sit in different files, so order would depend on how files are listed.
- **Conflicts are always errors, as in CUE.** A project rule could then never be overridden for one package, which is the reason to have a package block.

## Consequences

- A project block is a set of defaults: a package block overrides one directive of it by giving the same node that directive, and the node's other project directives still apply.
- A target's block beats a convention it follows, so one target can depart from a shared fact without changing the convention.
- A field entry in the project block loses to a class entry in a package block. That is surprising when read side by side, and the language server shows where a node's directive came from.
- Decided through the wayfinder map #1418; the detail is in the resolutions of #1422, #1423, and #1424.
