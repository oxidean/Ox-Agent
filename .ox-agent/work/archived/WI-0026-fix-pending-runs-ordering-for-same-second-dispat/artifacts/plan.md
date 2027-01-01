# Plan — WI-0026

Stage 1 — tdd (red):
- Add TestPendingRunsOrdersSameSecondDispatches: dispatch two runs
  back-to-back (same second guaranteed), assert PendingRuns returns
  dispatch order. Fails ~50% pre-fix — run in a loop or craft run.json
  fixtures with identical second-precision CreatedAt + reversed
  lexical RunIDs for determinism.
- Add unit coverage for mixed-format sort: legacy "…Z" vs new
  "….999999999Z" entries order chronologically.

Stage 2 — implementation (green):
- run.go: CreatedAt format → time.RFC3339Nano.
- PendingRuns sort: parse CreatedAt (RFC3339Nano parses both legacy
  RFC3339 and nano), compare time.Time; unparseable → lexical
  fallback; RunID tiebreak only on equal parsed times.
- laterRun (run.go:841): same parsed comparison.

Stage 3 — verify: go test ./internal/harness -count=20 (flake hunt),
go build, go vet.
