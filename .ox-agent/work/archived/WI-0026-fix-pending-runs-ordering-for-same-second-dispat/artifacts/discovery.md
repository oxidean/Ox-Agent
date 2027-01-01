# Discovery — WI-0026 PendingRuns ordering

## Root cause (confirmed)
- `internal/harness/run.go:197` — runID = `run_<UnixMilli>_<rand24>`
- `internal/harness/run.go:239` — CreatedAt = `time.Now().UTC().Format(time.RFC3339)`
  → SECOND precision only.
- `internal/harness/run.go:127-132` — PendingRuns sorts by CreatedAt
  string, tiebreak RunID string. RunID suffix is random → any two runs
  created in the same second order nondeterministically.
- Observed: TestPendingRunsReturnsRunDetails flake on ubuntu CI
  (PR #121); passes/fails ~coin flip since test dispatches twice
  within one second.

## Consumers of CreatedAt ordering
- PendingRuns / PendingRunsForItem — "oldest first" contract.
- run.go:844-845 — another CreatedAt string compare (`>` on strings)
  — same precision hazard; check call site during implementation.
- run.json is persisted state; format change must stay parseable.

## Constraints
- Legacy run.json files carry second-precision CreatedAt — sort must
  handle mixed formats (parse, don't lexical-compare).
- RunID stays as-is (random suffix is fine for uniqueness; ordering
  must not depend on it).
- spec_impact: no promoted spec covers internal/harness/run.go.
