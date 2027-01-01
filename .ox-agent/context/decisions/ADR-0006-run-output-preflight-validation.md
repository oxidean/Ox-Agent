# ADR-0006: Run output pre-flight validation and schema-pointer contract

- Status: accepted
- Date: 2026-12-29
- Work item: WI-0022
- Supersedes: none
- Related: ADR-0005 (pending-run lifecycle),
  `context/standards/spec-impact-and-config.md` (per-skill schema
  shapes learning)

## Context

`collectLocked` validates `output.json` against the skill's output
schema and marks the run `failed` on violation — a terminal state:
failed runs are never re-collected, `skill.failed` is journaled, and
the skill must be re-dispatched. Two incidents motivated this:

- WI-0020's code-review run burned on a schema mismatch (wrong `eval`
  flag names, findings object shape) — discovered only at collect time.
- Per-skill output contracts differ (`eval` flag enums, findings
  shapes), and the only way an agent learns them is the schema file at
  `output.schema` — which nothing instructs it to read. The packet
  carries the path; the SKILL.md contract mentions the field exists but
  not that it must be consulted.

## Decision

1. **`ox-agent run validate <run-id>` subcommand** backed by a new
   `harness.ValidateRunOutput(root, runID)` helper extracted from
   `collectLocked`. It performs exactly the pre-outcome checks —
   JSON parse, `contract.ValidateFile` against the skill's output
   schema, `validateArtifactPaths` — and reports pass/fail without any
   mutation: no run.save, no journal append, no spec_seen update, no
   sweep trigger, no work-item lock required. `collectLocked` calls the
   same helper so the two paths cannot drift. Validation works on
   pending runs (the case that matters) and is harmless/useful on
   non-pending runs for post-mortem debugging.
2. **Schema-pointer contract line** added to the shared Invocation
   contract of all 13 `ox-agent/*` pipeline skills: read the schema
   file at `output.schema` before writing — `eval` flags and finding
   shapes are per-skill and only the schema is authoritative; pre-flight
   with `ox-agent run validate <run-id>`. Canonical `skills/` sources
   plus materialized `.ox-agent/` copies and `assets.lock` ship in the
   same PR (check-assets leg-3). Utility skills
   (`clean-user-facing-text`, `remove-ai-marks`) are excluded —
   different contract shape.

## Alternatives rejected

- `run collect --validate-only` flag — "collect that doesn't collect"
  muddies the command contract and inherits pending-run semantics
  awkwardly.
- Embedding the output schema JSON in packet.json — larger packets,
  duplicated content, still requires agents to look at it.
- `ox-agent run schema` print command — the path is already in the
  packet; additive later if a real need appears.
- Allowing re-collect of schema-failed runs — changes the terminal
  failure invariant; validate-only prevents reaching that state on
  fixable mistakes instead.

## Consequences

- Agents can pre-flight output.json before collect; the burn-a-run
  class becomes a cheap local check.
- `collectLocked` refactors to share `ValidateRunOutput` — existing
  collect tests are the regression net for behavior-identical
  validation.
- Every pipeline skill's contract now names the authoritative schema
  and the pre-flight command — self-documenting for future skills.
