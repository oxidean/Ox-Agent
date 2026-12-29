# Plan — pending-run lifecycle guards (WI-0021)

Spec: `artifacts/spec.md` · Decision: ADR-0005.

## Stage 1 — harness primitives + dispatch dedup (TDD)

`internal/harness/run.go`:

1. `DispatchRequest` gains `Force bool`.
2. New `pendingMatch(root, itemID, skill string) (*Run, error)` helper —
   scans `runtime/runs/`, returns the pending run matching
   `(WorkItemID, Skill)` (latest by `laterRun` ordering if several).
3. `PendingRuns(root)` signature `[]string` → `[]*Run`; load each
   pending run fully (already does `LoadRun` internally — return the
   structs). Sort output by `CreatedAt` asc, `RunID` tiebreak.
4. New `PendingRunsForItem(root, itemID string) ([]*Run, error)` —
   filters `PendingRuns`.
5. `Dispatch`: after `appctx.Compile` produces `packet.Skill` (need the
   compiled name, so the check goes after Compile, before MkdirAll) —
   call `pendingMatch`; on hit && `!req.Force`, return error naming the
   pending run id. No dirs/journal writes before this point.

Tests (red first):
- dispatch refuses on pending (wi, skill); error contains run id.
- `Force: true` dispatches anyway.
- pending run for different skill / different WI does not block.
- collected or failed run for same (wi, skill) does not block.
- refusal leaves no run dir and no `skill.invoked` journal event.
- `PendingRuns` returns `*Run` with fields populated; `PendingRunsForItem`
  filters correctly.

## Stage 2 — CLI: run --force, archive gate, pending table

`internal/cli/run.go`:
- `run` cmd: `--force` flag → `DispatchRequest.Force` (both single and
  pipeline paths? — pipeline path constructs its own request; pass
  force through for uniformity, harmless).
- `newRunPendingCmd`: iterate `[]*Run`; resolve each WI via
  `state.Resolve` (archived → flag `archived`, resolve error → `unknown`,
  else empty); print
  `pending: <id>  <wi>  <skill>  <stage>  <created>  [<flag>]`.
  Alignment: single-space separated is fine (run ids fixed-width-ish);
  match existing `pending:` prefix style.

`internal/cli/workitem.go` (archive cmd):
- `--force` flag. After item resolution, before `item.Archive`:
  `PendingRunsForItem(root, item.ID)`; non-empty → list ids on stderr,
  refuse unless force. Keep approval (`--by`) flow unchanged — force is
  orthogonal.

Tests:
- cli-level: archive refuses with pending run (need harness fixture —
  check existing cli_test/e2e_test helpers for run-dir setup); `--force`
  proceeds; pending table flags archived WI.

## Stage 3 — docs

- `docs/architecture.md`: run lifecycle — dedup rule, archive gate,
  pending table columns/flags.
- `docs/site/architecture.mdx`: mirror.
- Check AGENTS.md blurb — only update if it documents `run pending`
  output (it doesn't today; verify).

## Stage 4 — self-review + verify prep

- `go test ./... && go vet ./... && go build ./cmd/ox-agent`.
- Manual smoke on this repo: dispatch a run, re-run `ox-agent run` →
  refusal; `run pending` table; archive a test item? (skip destructive
  smoke; rely on tests).

## Dependencies / ordering

- Stage 1 before 2 (CLI consumes new signatures).
- No schema/asset changes → no materialized-sync concerns.
- Covered paths for spec drift: `internal/harness/run.go`,
  `internal/harness/run_test.go` (or new test file),
  `internal/cli/run.go`, `internal/cli/workitem.go`, cli tests,
  `docs/architecture.md`, `docs/site/architecture.mdx`.
