# The skill library

`skills/<name>/` holds the skill library (#1446): Agent Skills for agents working with TDL in other projects, installed with `npx skills add` and, later, Nix.
`.github/skills/` is for reviewing this repository and is never installed.
`.claude-plugin/marketplace.json` is the `tdl` Claude Code marketplace, whose `tdl-skills` entry, sourced from `skills/`, lists each skill; `TestMarketplaceEntry` holds the list to the folders.
The entry is a marketplace entry, never a **Plugin** (`CONTEXT.md`), and carries nothing but the skills.
Its `tdl-lsp` entry, sourced from `editors/claude-code/`, declares `tdl lsp` for `.tdl` files and runs the `tdl` on `PATH`; `TestLSPEntry` holds it to that one server, and `TestMarketplaceVersions` both entries to `tdl`'s version.
Each skill is `tdl-<task>`, with a short hand-written `SKILL.md` whose frontmatter holds only `name` and `description`, and `references/` copied by `make skills` (`tools/skills`).
`internal/skills` lists each skill's references: `tdl-modeling` carries `docs/spec.md`, `docs/grammar.ebnf`, and the prelude, and every skill `references/version.md`, the `toolVersion` and `specVersion` it was copied from, which `SKILL.md` tells the agent to compare with `tdl version` and warn on, never refuse.
release-please rewrites the version line through its annotation, which `make skills` writes too.
Its tests compare every reference with what `make skills` writes and never write, hold the frontmatter to the folder's name, and hold every ```` ```tdl ```` block in a hand-written file to a whole file that parses, lowers with no diagnostic, and is canonical; a fragment goes in a plain block.
After a change to the spec or the prelude, run `make skills`.
