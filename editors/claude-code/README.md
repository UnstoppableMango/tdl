# Claude Code

The `tdl-lsp` entry of this repository's Claude Code marketplace, [.claude-plugin/marketplace.json](../../.claude-plugin/marketplace.json), registers `tdl lsp` for `.tdl` files, giving Claude Code diagnostics, hover, and go to definition while it edits a model.
The entry declares the server itself, so this folder holds nothing else.

The entry runs the `tdl` on `PATH` and bundles none, so [install tdl](../../README.md#install) first.
Without it, `/plugin` shows `Executable not found in $PATH`.

```text
/plugin marketplace add UnstoppableMango/tdl
/plugin install tdl-lsp@tdl
```
