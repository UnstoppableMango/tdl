# The CLI

How `internal/cli` is put together.

The root command silences cobra's error printing; a command returns its error and `cmd/tdl` prints it.

Shell completion is cobra's `completion` command; `complete.go` holds the value completion every command registers, served through `__complete`, and never starts a plugin.

`file.go` is shared by every command that reads files: `loadFile` reads and parses one, and `eachFile` walks the arguments, reporting each failure and continuing.
It prints the error alone, since diagnostics and `os.PathError` already name the file.
With more than one file, output is separated by a `==> path <==` banner; `gen` prints only the paths it wrote.
`play` takes one file, and `gen --watch` rejects more than one.
`fmt --check` lists non-canonical files and writes nothing; `fmt -w` keeps each file's mode.

A file named `-` is standard input, shown as `<stdin>` in positions.
`fmt -w` rejects it, and so does `gen`, because imports resolve relative to the importing file and stdin has no directory.
`ir` and `import` accept it.

`import --from <target>` asks a backend for a model, prints it through `internal/unlower`, and lowers the printed source again, writing nothing when that fails.
A directory argument to `import` stands for the files under it that the backend's `import_patterns` match, walked by `host.ImportFiles` in sorted order, skipping dot-directories.
`gen --make <target>` writes a make dependency file once the whole run succeeds, naming every file it read through a `sema.Recording` loader, and leaves an existing one alone when the run fails.
A target block's `check` directive runs `tdl.toml`'s `[check]` commands over a temporary copy of the output before anything is written, and a failure writes nothing; `--verify` runs none (see `docs/architecture/plugins.md`, Checks).
`gen` and `import` both drop warnings whose loss code `tdl.toml` or `--allow-lossy` allows, and print a code after the message.
Under `--strict`, or `[lossy] strict = true`, a warning that survives exits 1 once every file has run, after writing; `gen --make` then leaves its dependency file alone, as for any failed run.
`import` reports read-back loss, what the TDL keeps but regenerating writes differently, only under `--readback`, which sets `ImportRequest.readback`; an importer writes it with `reverse.Reader.Respell` and everything else with `Warn`.

`request --target <name>` writes, as framed messages, a `Handshake` and one `RequestSet`: the requests `gen` would send that backend, and every diagnostic, a file with an error yielding no request.
It runs no backend and writes nothing to disk, for a host that runs the backend itself, such as the C# source generator.
With `--overlay`, standard input holds one framed `Overlay` whose texts `sema.Overlay` reads in place of the disk; the language server's loader is the same type.

`skills list` prints the skill library embedded from `skills/embed.go`, each skill's name and description, and `skills install` writes it into `.claude/skills/` and `.agents/skills/` at the git root, under the home directory with `--global`, or into `--dir`.
Each folder it writes carries a `.tdl-skill` marker holding `toolVersion`; it replaces a marked folder wholesale and refuses an unmarked one without `--force`.

`examples/` holds files to experiment with and is outside the conformance corpus.
The unist, mdast, and hast models moved to [unmango/treespec](https://github.com/unmango/treespec)'s `defs/`.
