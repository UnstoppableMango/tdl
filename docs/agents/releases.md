# Releases

release-please owns the version.
Never hand-edit a line carrying an `x-release-please-version` annotation, a version in a file `release-please-config.json` lists, or `CHANGELOG.md`.
Two versions are not release-please's:

- `metadata.version` in `tree-sitter/tree-sitter.json`: `tree-sitter generate` copies it into `parser.c`, so a release bump would fail CI's regeneration diff. Bump it by hand with a regeneration.
- `specVersion`: tracks `docs/spec.md`. Never give it the annotation.

The warning that `version.txt` does not exist is harmless.
