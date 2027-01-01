# Discovery: skill contract improvements (WI-0023)

## Scope

Skills-contract-only change. Three targeted edits to canonical
`skills/<name>/SKILL.md`, each encoding a convention that currently
lives only in `.ox-agent/context/standards/spec-impact-and-config.md`
or nowhere — the exact class of knowledge that has now been
re-learned expensively across WI-0020/0021/0022.

## Gap 1 — shipping: collect ordering vs the human gate

Evidence: WI-0020's shipping run sat pending ~24h post-archive;
WI-0021 hit "no lifecycle path shipping → retrospecting" on first
collect; WI-0022 repeated it (run stayed pending until after the
shipped transition). The standard
(`spec-impact-and-config.md` §"Shipping collects need the human gate
cleared FIRST") documents the order but `skills/shipping/SKILL.md`
says nothing — its Produces/Spec-reconciliation sections cover the
ship-readiness verdict and spec promotion only.

Contract to encode (from the standard + observed correct flow):
merge PR → `ox-agent context promote <wi>` → human-gated
`transition <wi> shipped --by <name>` → THEN collect this run —
its `advance_stage` crosses `shipped → retrospecting`. Collecting
while still in `shipping` state fails and strands the run pending.
After collect: retrospective/progress stages, then `archive`, then
commit `.ox-agent` state on a separate `chore/wi-NNNN-state` branch.

## Gap 2 — brainstorm: candidates shaped for `ox-agent start`

`ox-agent start <title>` is the only WI-creation surface (no flags
beyond --help; state lands in `intake`). Brainstorm's Produces says
"candidate directions as artifacts (one per option)" — nothing tells
the agent to emit a ready-to-paste start title per candidate, so
filing follow-up WIs means re-deriving titles from prose. Encode:
each candidate option carries a suggested `ox-agent start "<title>"`
line (imperative, scope-bounded) so the human can file selected
options mechanically.

## Gap 3 — retrospective: name the learnings conventions

Retrospective Produces says "durable learnings promoted into
`context/standards/` or `context/decisions/`" — vague about the
mechanics. Observed convention across WI-0018→0022: topic learnings
append as `##` sections to
`.ox-agent/context/standards/<topic>.md` (create a new topic file
when none fits, e.g. `spec-impact-and-config.md`); decisions record
as `.ox-agent/context/decisions/ADR-NNNN-<slug>.md` with the next
sequential number. Encode those paths + the append-don't-rewrite
rule so retros stop improvising.

## Mechanics (unchanged from WI-0022)

- Edit canonical `skills/{shipping,brainstorm,retrospective}/SKILL.md`
- `./scripts/sync-assets.sh` → embedded tree
- rebuild `./ox-agent` → `./ox-agent skills update --yes` →
  materialized `.ox-agent/skills/` + `assets.lock`
- ALL in the same PR (check-assets leg 3 enforces dogfood sync)
- No Go code changes; no schema changes; utility skills untouched

## Spec coverage

WI-0023's artifacts (skills/*.md, .ox-agent/work, .ox-agent/context)
intersect no promoted spec's `covers:` globs — expect zero spec_impact
consulted entries; declare `conforms: true`.
