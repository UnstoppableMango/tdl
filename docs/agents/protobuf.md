# Protobuf

After changing `proto/`, run `command make generate` and commit the `.pb.go` files, `dotnet/Tdl.Plugin/Generated/`, `rust/tdl-plugin/src/generated/`, `js/tdl-plugin/src/generated/`, and `blood/plugin/generated/`.
Field numbers are a compatibility promise to plugins: add fields, never renumber or reuse.
A pull request that must break the schema carries the `buf skip breaking` label.
