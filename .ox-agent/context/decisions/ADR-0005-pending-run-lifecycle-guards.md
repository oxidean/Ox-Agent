# ADR-0005: Pending-run lifecycle guards

- Status: accepted
- Date: 2026-12-27
- Work item: WI-0021
- Supersedes: none
- Related: `context/standards/spec-impact-and-config.md` (synthetic
  failure-output learning), ADR-0002 (run retention policy)

## Context

Runs are dispatched into `runtime/runs/` as `pending` and only leave
that state via `run collect`. Three lifecycle gaps produced real
incidents:

1. **Duplicate dispatch is unguarded.** `harness.NextSkill` excludes
   only skills with a *collected* run; `harness.Dispatch` always creates
   a new run. Re-running `ox-agent run <wi>` mid-flight yields two
   pending runs for one skill. This is the vector behind IN-0016: a
   superseded duplicate shipping run for WI-0019 was collected with a
   failure verdict, blocking the item and filing a noise input request.
2. **Archive ignores pending runs.** `state.WorkItem.Archive` has no
   run awareness (and cannot gain it — `state` cannot import `harness`
   without a cycle). WI-0020's shipping run sat pending ~24h after
   archive; it was caught only by a manual `run pending` sweep.
3. **Pending triage is blind.** `run pending` prints bare run IDs.
   Identifying which WI/skill/stage a pending run serves — and whether
   its WI is archived — requires opening every `run.json`.

## Decision

1. **Dispatch dedup at the invariant point.** `harness.Dispatch` refuses
   when a pending run already exists for the same `(work_item, skill)`
   pair, unless `DispatchRequest.Force` is set. The error names the
   pending run id. Keying on `(wi, skill)` rather than `(wi, skill,
   stage)` is deliberate: a work item legitimately runs a given skill
   once; stage adds no discriminating power and complicates pipeline
   steps that share skills. `run --force` exposes the escape for
   dead-dispatch retries; pipeline dispatch never sets it (progress
   status already guards re-dispatch).
2. **Archive gate in the CLI layer.** `ox-agent archive` lists pending
   runs for the item and refuses while any exist, with `--force` to
   override. The operator's explicit choices remain: collect the run,
   delete the run dir (documented escape for mistaken dispatches), or
   force. Auto-sweep was rejected — it would silently discard possibly
   in-flight manual-adapter work.
3. **Triage table.** `run pending` prints
   `run_id / work_item / skill / stage / created` per pending run and
   flags runs whose work item is archived or missing — the orphan
   signal. `harness.PendingRuns` returns run summaries instead of bare
   IDs (single caller; tests updated).

## Consequences

- The IN-0016 class of incident becomes impossible without `--force`.
- Archiving with live runs requires an explicit decision, recorded in
  the archive reason if forced.
- `run pending` becomes the actual triage tool it was meant to be.
- `DispatchRequest` gains `Force`; `PendingRuns` signature changes —
  both internal APIs, no persisted-format changes.
