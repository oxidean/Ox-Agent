# ADR-0007: Operational conventions live in skill contracts, not pointers

Status: accepted (WI-0023)
Date: 2027-01-01

## Context

Three operational conventions have repeatedly been re-learned the
expensive way because they lived only in repo-local standards or
nowhere: the shipping collect ordering (human gate before collect —
hit WI-0020/0021/0022), the brainstorm `ox-agent start` output
shape, and the retrospective learnings file conventions. Skill
contracts are the surface agents actually read; `.ox-agent/context/
standards/` is repo-local and absent from fresh projects.

## Decision

Operational conventions that every invocation of a skill must
follow are encoded inline in that skill's SKILL.md contract —
self-contained, no pointers to repo-local files. Standards files
remain the place for cross-cutting *project* conventions (this
repo's squash-merge flow, state-branch naming) that don't ship in
the distribution.

Applied in WI-0023 to:

- `skills/shipping/SKILL.md` — ship ordering section (merge →
  promote → human-gated shipped transition → collect → archive →
  state branch).
- `skills/brainstorm/SKILL.md` — each candidate carries a ready
  `ox-agent start "<title>"` line.
- `skills/retrospective/SKILL.md` — learnings conventions named
  inline (append `##` sections to `context/standards/<topic>.md`;
  decisions as `context/decisions/ADR-NNNN-<slug>.md`).

## Consequences

- Skill contracts grow slightly; duplication with standards is
  accepted — the contract is authoritative for the skill's own
  behavior, standards for repo-specific process.
- Future convention learnings should default to the owning skill's
  SKILL.md, with standards reserved for genuinely cross-skill or
  repo-local rules.
