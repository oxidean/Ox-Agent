# Discovery — packet/run-state hygiene (cap prior_outputs + runs retention)

Scope: cap `prior_outputs` in packet compile + retention for
`runtime/runs/` dirs. Re-discovery for WI-0015 (recreated with git
baseline; supersedes archived WI-0012 whose discovery was identical).
Builds on WI-0011's measured baseline and ADR-0001.

## Consumers of `runtime/runs/` (complete map)

| Consumer | File | What it needs |
|---|---|---|
| `collectedRuns` → packet `prior_outputs` | `internal/appctx/packet.go:205` | every collected/retry run for the WI — unbounded today |
| `collectedSkills` → stage completion | `internal/harness/run.go:696` | latest run per (WI, skill, stage); status must be `collected` |
| `pipeline.Progress` → pipeline step status | `internal/pipeline/pipeline.go:88` | latest run per (WI, pipeline, step) |
| `run pending` / `run collect` / `LoadRun` | `internal/harness/run.go` | operational access by run_id |
| `ox-agent eval` | `internal/eval/eval.go:89` | **separate tree** `runtime/evals/<skill>/` — run dirs NOT needed ✓ |

The brainstorm's open question resolves cleanly: **eval does not read
`runtime/runs/`**, so pruning work-item run dirs cannot break eval replay.

## Constraints discovered

- `laterRun` ordering (run.go:722): CreatedAt then RunID — reuse for
  "latest run" determination in any retention sweep.
- Retention must never delete: pending/retry runs (undispatched work),
  the latest run per (WI, skill, stage) — `collectedSkills` decides stage
  advancement from it — or the latest per (WI, pipeline, step).
- `collectedRuns` includes `retry` status runs in prior_outputs — capping
  must decide whether retry runs count toward the cap.
- `runtime/` is gitignored — pruning is local-only, no committed-state
  concerns. `.ox-agent` compat rule applies to formats, not runtime cache.
- PriorOutputs entries are `{skill, run_id, path}` — the agent reads
  `output.json` at `path`; pruning a dir that a packet still references
  would dangle. Cap and prune must agree: only reference runs that exist.
- **New finding**: `CleanBaseline` returns "" on any dirty tree, so WIs
  started mid-work permanently lose spec-change evidence (strict
  enforcement parks every collect behind a decision). Observed live:
  WI-0012/13/14 archived and recreated as WI-0015/18/19. Candidate
  follow-up: warn at `start` when baseline is empty, or record baseline
  at first-clean-commit. Out of scope here but worth a WI.

## Specs of record

- `repository-change-coverage-evidence` covers `internal/state/**`,
  `internal/harness/**`, `internal/project/**` — `internal/harness/**`
  IS covered, so changes to `collectedSkills`/run.go must declare
  `spec_impact` and enumerate covered paths in `artifacts:`.
- `expose-spec-enforcement-outcomes` — unrelated surface.
- `context/decisions/ADR-0001-optimization-program.md` — program decision.

## Findings summary

Both halves of WI-0015 are small and safe: (1) cap `prior_outputs` in
`Compile` — e.g. latest N per skill or total cap, skipping missing
output.json files; (2) retention sweep — delete collected run dirs older
than a threshold except latest-per-key runs, invoked from `run collect`
and/or WI `archive`. No eval or spec blockers found; harness-path
changes will exercise the spec-coverage machinery for real now that a
baseline exists.
