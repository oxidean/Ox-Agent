# Brainstorm — WI-0026 PendingRuns ordering

## Problem
CreatedAt has 1s precision; RunID tiebreak is random. Same-second
dispatches (always in tests, common in rapid re-dispatch) order
randomly. Violates "oldest first" contract.

## Options
- A. RFC3339Nano CreatedAt + parse-based sort. Nanosecond
  timestamps make true ties practically impossible; parsing handles
  legacy second-precision run.json files correctly. Minimal diff:
  one format string + one sort function (+ audit run.go:844).
- B. Monotonic seq field in run.json allocated under the existing
  dispatch lock. Strictly correct even across clock skew, but adds
  persisted state, lock coupling, and migration surface for a
  problem ns-precision already solves.
- C. Filesystem ordering (dir creation time/inode). Platform-fragile,
  not portable to Windows CI. Rejected.
- D. Keep 1s precision, smarter tiebreak. Nothing monotonic exists
  to tiebreak on. Rejected.

## Decision
Option A. Ordering contract unchanged (still "oldest first"); only
precision and comparison method change. No ADR — internal bug fix,
no contract or architecture change.
