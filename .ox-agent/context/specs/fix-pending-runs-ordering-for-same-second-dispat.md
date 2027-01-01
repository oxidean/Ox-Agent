# Spec — WI-0026 PendingRuns ordering

## Intent
Make `PendingRuns`/`PendingRunsForItem` return runs in true dispatch
(oldest-first) order even when two runs are created within the same
second.

## Acceptance criteria
1. `CreatedAt` is written with sub-second precision (RFC3339Nano)
   for all new runs.
2. `PendingRuns` ordering compares parsed timestamps, not raw
   strings, so legacy second-precision `run.json` files interleave
   correctly with new nanosecond entries.
3. The `RunID` tiebreak remains only for true timestamp ties.
4. The second `CreatedAt` comparison site (run.go:~844) is audited
   and made consistent with the new precision.
5. A regression test proves same-second dispatches order by
   creation, deterministically.

## Non-goals
- No change to RunID format or allocation.
- No persisted sequence numbers or schema changes to run.json
  beyond timestamp precision.
- No changes to collect/dispatch semantics.
