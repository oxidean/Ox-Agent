---
covers:
  - internal/appctx/**
  - internal/harness/**
  - internal/project/**
  - internal/pipeline/**
  - schemas/policy.schema.json
  - internal/assets/embedded/schemas/policy.schema.json
  - docs/cli.md
  - docs/architecture.md
  - docs/site/cli.mdx
  - docs/site/architecture.mdx
---

# Spec: bound packet priors and runtime run retention

## Goal

Keep packet context and `runtime/runs/` bounded as work items accumulate
runs, without breaking stage completion, pipeline progress, eval replay,
or the durable audit trail (the event journal).

## prior_outputs cap (`internal/appctx/packet.go`)

`collectedRuns` currently returns every `collected`/`retry` run for the
work item. Change `Compile`'s prior selection to:

- Include only runs whose status is `collected` — `retry` runs never had
  an applied outcome and must not appear as priors.
- Include only runs with an existing `output.json` on disk — a collected
  run always has one; defensive skip otherwise so packets never carry a
  dangling `path`.
- Keep the **latest 2 runs per skill** under `laterRun` ordering
  (CreatedAt, then RunID). Order in `prior_outputs` stays chronological.

## Retention sweep (`internal/harness`, invoked on collect + archive)

After a successful `run collect` and on WI `archive`, sweep
`runtime/runs/` and delete directories satisfying ALL of:

- The run's `CreatedAt` is older than `budgets.run_retention_days`
  (see config below); runs with unparseable/missing `run.json` are kept.
- The run is NOT in the keep-set:
  - status `pending` or `retry` (undispatched work);
  - the latest run per (work_item_id, skill, stage) — `collectedSkills`
    decides stage advancement from it;
  - the latest run per (work_item_id, pipeline, step) —
    `pipeline.Progress` decides step status from it;
  - the latest 2 `collected` runs per (work_item_id, skill) — the exact
    set `prior_outputs` can reference, so a compiled packet never points
    at a pruned dir (ADR-0002 shared-keep rule).
- "Latest" uses the same `laterRun` ordering as `collectedSkills`.

The sweep is best-effort: failures delete nothing and surface as
warnings, never as collect/archive errors. `runtime/evals/` is out of
scope — eval outputs are the skill-quality record.

## Config (`schemas/policy.schema.json` + embedded copy)

Add optional `budgets.run_retention_days`:

- integer, minimum 0; absent → default 30; `0` → sweep disabled.
- Schema change requires `scripts/sync-assets.sh` +
  `scripts/check-assets.sh` per CONTRIBUTING.
- Load via the existing `project.LoadPolicy` budgets struct; no new
  config file.

## Docs

- `docs/cli.md` + `docs/site/cli.mdx`: document the prior cap and the
  retention sweep under the `run` command section.
- `docs/architecture.md` + `docs/site/architecture.mdx`: note
  `runtime/runs/` is bounded by retention, journal stays the audit trail.

## Acceptance criteria

1. A WI with >2 collected runs per skill yields at most 2 priors per
   skill in `context.prior_outputs`; retry-status and missing-output
   runs never appear.
2. Sweep deletes only old, non-keep-set dirs; pending/retry and all
   latest-per-key runs survive; disabled (`0`) sweeps nothing.
3. `ox-agent eval` output dirs are untouched by the sweep.
4. `go test ./...`, `go vet ./...`, `go build ./cmd/ox-agent` pass;
   new unit tests cover cap ordering, keep-set invariants, and the
   policy default/disable paths.
5. Embedded assets re-synced; `check-assets.sh` clean.

## Spec reconciliation

This spec establishes a NEW spec of record covering `internal/appctx`,
`internal/harness`, `internal/project`, `internal/pipeline`, and the
policy schema/docs paths. It overlaps `repository-change-coverage-evidence`
on `internal/harness/**`, `internal/project/**`, `internal/state/**` —
changes there must consult BOTH specs and enumerate covered paths in
`output.artifacts`. It does not amend
`expose-spec-enforcement-outcomes-in-work-item-st`.
