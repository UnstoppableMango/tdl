# Blood

The `blood` backend is designed and not built yet: [#1892](https://github.com/UnstoppableMango/tdl/issues/1892) is its spec, and its sub-issues are the phases.
No phase is done.
It is a Blood plugin, `tdl-gen-blood`, on a Blood plugin SDK, and its output depends on a small Blood runtime package in this repository for the codecs `std.Json` lacks.

## Features

What the backend will do with each feature of the language, and the phase that builds it.
No means no phase plans it.
No importer is planned, so every Import cell is No.
Once the backend is built, `make features` measures this table like every other.

<!-- tdl:features blood -->

| Feature | Generate | Import | Target spelling | Notes |
| --- | --- | --- | --- | --- |
| Entity, value, and mixin | Planned (phase 1) | No | | |
| Mixin `include` | Planned (phase 1) | No | | |
| Fieldless enum | Planned (phase 1) | No | | |
| Fielded enum | Planned (phase 2) | No | | |
| Newtype | Planned (phase 2) | No | | |
| Alias | Planned (phase 2) | No | | |
| Optional and nullable | Planned (phase 1) | No | | A nullable field warns, since Blood reads a missing key as `.None`. |
| List, set, and map | Planned (phase 1) | No | | |
| `min` | Planned (phase 3) | No | | |
| `max` | Planned (phase 3) | No | | |
| `length` | Planned (phase 3) | No | | |
| `matches` | Planned (phase 3) | No | | |
| `oneOf` | Planned (phase 3) | No | | |
| `unique` | Planned (phase 3) | No | | |
| `owned` | No | No | | No phase plans it. |
| Field default | Planned (phase 2) | No | | |
| `key` directive | No | No | | No phase plans it. |
| `name` directive | Planned (phase 1) | No | | |
| `number` directive | No | No | | The target has no field numbers. |
| Doc comment | Planned (phase 1) | No | | |
| Type parameters | Planned (phase 4) | No | | |
| Class | Planned (phase 4) | No | | |
| Unit | Planned (phase 5) | No | | |
| Function type | No | No | | |
| Import and extern | Planned (phase 5) | No | | |

<!-- /tdl:features -->
