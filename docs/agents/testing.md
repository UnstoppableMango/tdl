# Tests and goldens

After any change to lowering or `ir.Dump`, run `go test ./internal/sema -update` and read the diff.
`testdata/conformance/*/source.tdl` must parse and lower to the sibling `ir.golden`; `testdata/invalid/*/source.tdl` must fail with an error containing the sibling `error.golden`.
Adding a directory adds a case; a case holding a `pending` file is skipped with its text as the reason, except that a pending conformance case must still parse and print canonically.
Every `.tdl` file in `testdata/conformance/`, `testdata/gen/`, `prelude/`, and `examples/` is canonical: `tdl fmt` prints it back byte for byte.
`testdata/plugin/` holds recorded protocol exchanges, regenerated with `go test ./internal/gen -record`.
A fuzz crasher is committed with its fix under the package's `testdata/fuzz/<target>/`.
