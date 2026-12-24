# Workflow

## Docs

A change updates the one doc for its area in the same pull request, plus whatever generated docs its tests hold current, such as the feature tables.
`AGENTS.md` changes only when a command, a convention, or a rule an agent must follow changes; it never describes a feature.
`README.md` changes only for installation and usage; what a backend generates lives in `docs/backends/`, whose tables `command make features` writes.

`docs/architecture/` is reference: what a built area is meant to be, and why.
New work goes through the skills and the issue tracker:

- a feature or backend: a spec issue (`/to-spec`), broken into ticket issues with blocked-by links (`/to-tickets`);
- a decision that is hard to reverse: an ADR in `docs/adr/` (`/domain-modeling`);
- a term: `CONTEXT.md`.

A phase's pull request closes its ticket.
A spec issue's sub-issues are its phases, and an open ticket is unbuilt work, so write a plan as tickets, never as a `*-plan.md`.
Wanted work with no spec is a `needs-triage` issue.

## Review

Copilot code review reads this file; `.github/skills/code-review/` holds the review procedure and per-area invariants, and `do-not-review.md` lists what CI enforces.
CodeRabbit reviews only the tip of a stack, so a lower pull request with no comments may be unreviewed; check the CodeRabbit check, not the thread count.
Check a DeepSource Go style finding against `.golangci.yml` before acting on it.
Triage each CodeQL alert by fixing it, filing a `needs-triage` issue, or dismissing it with a reason.

`main` requires every review thread resolved and no approval.
Reply with what changed, or why nothing did, then resolve.

The one required check is the `required` job in `.github/workflows/ci.yml`; `docs/architecture/nix.md` lists what it needs.
A new check is a flake check, which Hercules runs; a new CI job goes in `required`'s `needs`, not in the ruleset (declared in Pulumi in `UnstoppableMango/vcs`), unless it is advisory, so a newly published advisory blocks no unrelated work.

Pull requests are stacked, and GitHub rebases the rest of the stack on merge; reset local branches from the remote afterwards.
`gh pr merge` and `PUT /pulls/{n}/merge` refuse a stacked pull request.
Use `PUT /pulls/{n}/merge-async`, which returns `{"status":"pending"}` and merges in the background; a branch rule can still fail it, so read the pull request back and see it merged before saying so.
It merges every open pull request below `{n}` in the stack too, so name the highest one you mean to merge.
