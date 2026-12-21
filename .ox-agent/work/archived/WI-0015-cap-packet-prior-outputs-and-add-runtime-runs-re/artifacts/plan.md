# Plan: bound packet priors and runtime run retention

## Stage 1 — Cap `prior_outputs` in `appctx.Compile`

- Extend `collectedRuns`'s minimal run.json decode with `CreatedAt` (and
  keep `WorkItemID`/`Skill`/`Status` filters).
- Selection rules per spec: status `collected` only; `output.json` must
  exist on disk; latest 2 per skill under laterRun-equivalent ordering
  (CreatedAt then RunID — replicate the tiny comparator locally; appctx
  cannot import harness without a cycle).
- Order `prior_outputs` chronologically; add unit tests in
  `internal/appctx` covering: >2 runs per skill, retry exclusion,
  missing-output exclusion, cross-WI isolation, chronological order.

## Stage 2 — Policy knob `budgets.run_retention_days`

- Add optional `RunRetentionDays int` to the budgets struct in
  `internal/project` policy loading (absent → 30, `0` → disabled).
- Update `schemas/policy.schema.json` (optional integer, minimum 0) and
  run `scripts/sync-assets.sh` + `scripts/check-assets.sh`.
- Tests: schema validation accepts absent/0/N, rejects negative/non-int;
  LoadPolicy default and disable paths.

## Stage 3 — Retention sweep in `internal/harness`

- New `SweepRuns(root, retentionDays)` (name TBD): scan `runtime/runs/`,
  parse each `run.json` via existing `LoadRun`, compute keep-set =
  pending/retry + latest per (WI,skill,stage) + latest per
  (WI,pipeline,step) using `laterRun`; delete dirs older than the window
  that are not kept. Best-effort: log warnings, never fail the caller.
- Hook after successful `run collect` and in the WI `archive` path
  (archive sweeps that WI's terminal runs unconditionally is NOT required
  — keep the single age rule for v1 simplicity unless trivially easy).
- Unit tests: keep-set survival for each invariant, age boundary,
  disabled sweep, corrupt run.json kept, eval tree untouched.

## Stage 4 — Docs, dogfood, verify

- Update `docs/cli.md`, `docs/site/cli.mdx` (`run` section),
  `docs/architecture.md`, `docs/site/architecture.mdx` (runtime/runs
  bounded; journal is audit trail).
- `ox-agent context promote WI-0015` to make the new spec a spec of
  record; `context index` refresh.
- Full verify: `go test ./...`, `go vet ./...`, `go build`,
  `check-assets.sh`, temp-project `init && doctor` smoke.

## Gates and risks

- Import direction forbids appctx→harness: the cap re-implements the
  3-line laterRun ordering rather than sharing code — acceptable
  duplication, noted in code comment.
- Sweep MUST NOT delete the latest run per key — a deleted latest run
  silently un-completes a stage or pipeline step. Tests pin every
  keep-set invariant before the sweep ships.
- `policy.yaml` schema is shipped to every project — the new field is
  optional so existing policies stay valid; `check-assets.sh` guards
  embedded drift.
- Spec overlap: changes under `internal/harness/**` and
  `internal/project/**` are covered by BOTH this spec and
  `repository-change-coverage-evidence` — every collect must declare
  both in `spec_impact.consulted` and enumerate covered paths in
  `artifacts:`.
