# Java

The `java` backend generates Java 21 source.
Records carry value types and entities, fieldless enums become Java enums, fielded enums become sealed interfaces, and newtypes become records.
It uses JSpecify nullness by default and can disable package-level null marking with `nullness("none")`.

## Features

No importer is implemented.

<!-- tdl:features java -->

| Feature | Generate | Import | Target spelling | Notes |
| --- | --- | --- | --- | --- |
| Entity, value, and mixin | Yes | No | a Java `record` | Entities, values, and mixins have the same record shape; entity conformance itself is not generated. |
| Mixin `include` | Yes | No | record components, flattened into the including type | |
| Fieldless enum | Yes | No | a Java `enum` | Constants keep their TDL spelling, with `name` as an override. |
| Fielded enum | Yes | No | a sealed interface with one nested record per variant | |
| Newtype | Yes | No | a distinct record holding its base in a `value` component | |
| Alias | Yes | No | expanded where used | |
| Optional and nullable | Yes | No | `Optional<T>` and `@Nullable T` | Package types are `@NullMarked` by default; optional values remain `Optional<T>` inside collections. |
| List, set, and map | Yes | No | `List<T>`, `Set<T>`, and `Map<K, V>` | Record constructors copy collections into unmodifiable values. |
| `min` | Warns | No | | Validation is not generated. |
| `max` | Warns | No | | Validation is not generated. |
| `length` | Warns | No | | Validation is not generated. |
| `matches` | Warns | No | | Validation is not generated. |
| `oneOf` | Warns | No | | Validation is not generated. |
| `unique` | Warns | No | | Validation is not generated. |
| `owned` | Warns | No | | Owned fields are not represented in Java records. |
| Field default | Warns | No | | Defaults are not written. |
| `key` directive | Warns | No | | Key records and methods are not generated yet. |
| `name` directive | Yes | No | a Java identifier, escaping keywords with a trailing underscore | |
| `number` directive | No | No | | The target has no field numbers. |
| Doc comment | Yes | No | Javadoc, with `@Deprecated` for deprecated declarations and members | |
| Type parameters | Warns | No | | Generics are not generated yet. |
| Class | No | No | | Classes are not generated yet. |
| Unit | Warns | No | | Unit types are not generated yet. |
| Import and extern | No | No | | Extern types are not generated yet. |

<!-- /tdl:features -->
