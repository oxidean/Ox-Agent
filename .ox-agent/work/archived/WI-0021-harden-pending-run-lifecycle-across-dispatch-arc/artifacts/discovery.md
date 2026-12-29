# Discovery — pending-run lifecycle hardening

## Problem statement

Three gaps in how dispatched-but-uncollected runs are tracked, all
observed as real incidents during WI-0018/0019/0020:

1. **Duplicate dispatch.** `harness.NextSkill` only excludes skills with a
   *collected* run (`collectedSkills`, internal/harness/run.go:722).
   `harness.Dispatch` (run.go:144) unconditionally creates a new pending
   run. Re-running `ox-agent run <wi>` while a run is in flight produces
   two pending runs for the same skill — the vector behind the IN-0016
   incident that blocked WI-0019 (a superseded duplicate shipping run was
   collected with a failure verdict).

2. **Archive ignores pending runs.** `state.WorkItem.Archive`
   (internal/state/transition.go:164) moves the work dir without checking
   `runtime/runs/` for pending runs belonging to the item. WI-0020's
   shipping run stayed pending ~24h after archive and was only caught by
   a manual `run pending` sweep. (Post-archive collect does work, so this
   is a triage gap rather than data loss.)

3. **Pending triage is blind.** `harness.PendingRuns` (run.go:105)
   returns bare run-ID strings; `ox-agent run pending`
   (internal/cli/run.go:123) prints `pending: <id>` with no work item,
   skill, stage, or age. Identifying an orphaned run requires opening
   each `run.json`. Orphaned runs are exactly the ones that need triage.

## Evidence

- `internal/harness/run.go:104-160` — `PendingRuns` returns `[]string`;
  `NextSkill`/`collectedSkills` only see collected runs; `Dispatch` has
  no pending check and no force flag in `DispatchRequest`.
- `internal/state/transition.go:164-213` — `Archive` validates lifecycle
  gate only; no run awareness. (state cannot import harness — harness
  already imports state — so the check belongs in the CLI layer or a
  harness helper called from CLI.)
- `internal/cli/run.go:56-57,227-230` — both dispatch paths (single
  skill and pipeline step) call `harness.Dispatch`; the pipeline path is
  already guarded by progress status, the single-skill path is not.
- `internal/cli/workitem.go` archive command — calls `item.Archive`;
  natural place for a pending-run pre-check plus `--force` escape.
- Callers of `PendingRuns`: only `newRunPendingCmd` (cli/run.go:133) and
  tests — signature change is cheap.

## Options considered

- **A. Guard at `Dispatch`** — refuse when a pending run exists for the
  same `(work_item, skill)` unless `DispatchRequest.Force`; covers both
  CLI paths uniformly. `NextSkill`'s "already collected" error message
  could mention pending runs for clarity.
- **B. Guard at `NextSkill`/CLI only** — narrower; pipeline dispatches
  could still collide. Rejected: Dispatch-level is the invariant point.
- **C. Archive: refuse vs warn** — refuse with `--force` override is
  safer; a warning is ignorable and the incident showed nobody reads it
  until `run pending` is swept. Collect-first or delete-the-dir remain
  the documented escapes.
- **D. Triage format** — `run pending` prints a table
  (`run_id  work_item  skill  stage  created`) and marks runs whose work
  item is archived/unknown. Requires returning `*Run` (or a summary
  struct) instead of IDs — single caller makes this easy. `--json`
  optional; table alone likely suffices.

## Constraints / conventions

- `runtime/` is gitignored local state; run dirs may be deleted to clear
  a mistaken dispatch (documented in spec-impact-and-config.md).
- No AI attribution; conventional commits; `go test ./... && go vet
  ./... && go build ./cmd/ox-agent` gate.
- New behavior needs tests alongside existing harness/cli tests
  (internal/harness/*_test.go, internal/cli/*_test.go patterns).
