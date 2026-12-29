# Spec: pending-run lifecycle guards (WI-0021)

Direction: ADR-0005. Hardens the dispatch → collect → archive run
lifecycle against the three gaps evidenced in
`artifacts/discovery.md` (IN-0016 duplicate dispatch, WI-0020 post-archive
orphan, blind `run pending` triage).

## Goal

Make duplicate dispatch impossible without an explicit override, make
archiving with live runs an explicit decision, and make `run pending` a
usable triage tool.

## Dispatch dedup (`internal/harness/run.go`)

1. `DispatchRequest` gains `Force bool`.
2. Before creating the run dir, `Dispatch` scans `runtime/runs/` for a
   run with `Status == "pending"`, matching `WorkItemID == item.ID` and
   `Skill == packet.Skill` (the compiled skill name). On match and
   `!req.Force`, return an error naming the pending run id, e.g.
   `pending run run_… already dispatched for WI-…/ox-agent/<skill> — collect it, delete its run dir, or re-dispatch with --force`. No run
   dir, packet, or journal event is created on refusal.
3. Match key is `(WorkItemID, Skill)` — NOT stage or pipeline step.
   A failed or collected run never blocks dispatch.
4. `run --force` (CLI) sets `DispatchRequest.Force`. The pipeline path
   (`runPipeline`) does not expose force; its progress tracking already
   prevents same-step re-dispatch, and a same-skill collision across
   steps remains guarded by the same check.
5. `NextSkill` behavior unchanged; its "already collected" error stays.
   (Pending runs are now impossible to accumulate via the normal path,
   so no change needed there.)

## Archive gate (`internal/cli` + `internal/harness`)

1. `harness.PendingRuns` changes signature from `([]string, error)` to
   `([]*Run, error)` — returns the loaded pending runs (sorted by run
   id, matching `os.ReadDir` order). Sole production caller is
   `newRunPendingCmd`; tests updated.
2. New helper `harness.PendingRunsForItem(root, itemID string)
   ([]*Run, error)` — filters `PendingRuns` by `WorkItemID`; used by the
   archive gate.
3. `ox-agent archive <wi>`: after resolving the item and before calling
   `item.Archive`, collect `PendingRunsForItem`; if non-empty, print the
   run ids to stderr and refuse with a message explaining the escapes
   (collect the run, delete the run dir, or `--force`). New `--force`
   flag overrides. The gate applies to the human-gated archive path
   only through the CLI — `item.Archive` itself is unchanged (state
   cannot import harness).
4. Approval-action archives (input `--action-type archive`) bypass the
   CLI flag path — acceptable: the approval itself is the human gate,
   and the pending runs remain visible via `run pending`.

## Pending triage (`internal/cli/run.go`)

`ox-agent run pending` prints one line per pending run:

```
pending: <run_id>  <work_item>  <skill>  <stage>  <created_at>  [<flag>]
```

- `<flag>` is `archived` when `state.Resolve(root, run.WorkItemID)`
  succeeds and the item's `State == "archived"`; `unknown` when Resolve
  fails; empty for active items.
- Runs sort by `CreatedAt` ascending (oldest first — most likely
  orphaned), tie-broken by run id.
- Empty result prints nothing (unchanged).

## Tests

- `internal/harness`: dispatch refuses on pending `(wi, skill)` match;
  `Force` bypasses; different skill or different WI does not block;
  collected/failed runs do not block; refusal creates no run dir or
  journal event. `PendingRunsForItem` filtering.
- `internal/cli` or harness-level archive-gate test: archive refuses
  with pending runs, `--force` proceeds, no pending runs archives
  normally.
- `run pending` output format incl. archived/unknown flags (cli test
  pattern per existing `cli_test.go`/`e2e_test.go`).

## Docs

- `docs/architecture.md` run-lifecycle section: dedup rule, archive
  gate, pending table format.
- `docs/site/architecture.mdx` mirror.
- AGENTS.md toolkit blurb only if the `run pending` output contract is
  referenced there (check; likely unchanged since it doesn't document
  the format).

## Non-goals

- No auto-supersede or auto-sweep of pending runs.
- No `--json` output for `run pending` (additive later if needed).
- No changes to collect/replay semantics, journal format, or persisted
  run schema.
- No pipeline-file or skill-asset changes.
