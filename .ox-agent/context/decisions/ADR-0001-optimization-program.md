# ADR-0001: Ox-Agent optimization program — pursue all feasible directions, sequenced

- Status: accepted
- Date: 2026-12-21
- Work item: WI-0011 (brainstorm optimization opportunities)
- Human decision: IN-0004 (Jesse) — "All of the above if possible and logical"

## Context

WI-0011 brainstorm (`work/archived`-bound artifacts: `discovery.md`,
`brainstorm.md`, `direction.md`) produced eight optimization directions.
A measured baseline was taken before ranking: event journal 285 events /
~83KB, `runtime/runs/` 8 dirs / 128KB, `context/specs/` 3 files, stripped
release binary ~11.3MB.

## Decision

Pursue every direction that is feasible and logical, sequenced by leverage:

1. **WI-0012** — packet/run-state hygiene: cap `prior_outputs` in
   `appctx.Compile`; retention sweep for terminal-WI run dirs after an
   `ox-agent eval` compatibility check.
2. **WI-0013** — `repochange` git consolidation: reduce the 2–4
   subprocesses per baseline/change scan while preserving the
   baseline-diff contract in spec `repository-change-coverage-evidence`.
3. **WI-0014** — journal materialized index: derived, prefix-verified
   snapshot + tail-parse for `state.ReadEvents`, mirroring the existing
   `state/snapshots/` acceleration pattern.

Deferred with explicit triggers (not rejected): spec-trail lifecycle
(revisit when `context/specs/` exceeds ~15 files), binary-size diet
(revisit if release binary regresses materially above ~11.3MB),
`CoveredSpecs` front-matter-only parse (fold into the spec-lifecycle
work), `input wait` fsnotify (skip unless poll latency becomes a
complaint).

## Consequences

- Three follow-up work items carry the implementation scope; WI-0011
  closes as the analysis/provenance record.
- Deferred options remain documented in WI-0011's `direction.md` so a
  future WI can pick them up without re-deriving the analysis.
- Each implementation WI must declare `spec_impact` against
  `repository-change-coverage-evidence` where it touches
  repochange/state/harness paths.
