# Plan — spec_seen content-hash novelty filter (WI-0020)

Spec: `artifacts/spec.md` · Decision: ADR-0004 · Governing spec of
record: `repository-change-coverage-evidence.md` (amended by this WI).

## Stage 1 — state + schema

- `internal/state/workitem.go`: add
  `SpecSeen map[string]string `json:"spec_seen,omitempty"`` to
  `WorkItem`.
- `schemas/work-item.schema.json`: add optional `spec_seen` object
  (`additionalProperties: {type: string}`); run asset sync so
  `internal/assets/embedded/schemas/work-item.schema.json` matches.
- Test: index round-trip preserves `spec_seen`; legacy index without
  the field loads with nil map.

## Stage 2 — novelty filter in coverage evaluation

`internal/harness/specs.go` (+ helpers, possibly `spec_seen.go`):

- `specEvaluation` gains `seenUpdates map[string]string`.
- In `coverageFindings`, after `validGlobs` is built and
  `changedPaths` computed:
  1. `coveredChanged` = changedPaths matching ≥1 valid glob.
  2. For each, compute worktree SHA-256 via `os.ReadFile`+
     `sha256.Sum256` (project-root join; reject `..`/absolute
     defensively). Unreadable/missing → reportable, no hash.
  3. Reportable = absent from `item.SpecSeen` or hash differs.
  4. Per-spec loop consumes reportable paths only (matched/missing/
     findings/path lists all derive from it).
  5. `seenUpdates[path] = hash` for every hashable coveredChanged
     path (reportable or not).
- `evidence_unavailable` path untouched.
- Order of operations preserved: glob validation → changedPaths →
  coverage findings; hashing happens only when coveredChanged is
  non-empty.

## Stage 3 — persistence on durable outcome

`internal/harness/run.go` `Collect`, after `applyOutcome` succeeds
(and on the blocking/needsInput apply paths), before returning:

- If `specEval != nil && specEval.coverageErr == nil &&
  len(specEval.seenUpdates) > 0`: merge into `item.SpecSeen`
  (nil-map init), `item.Save()`; save failure returns error like
  other persistence failures.
- NOT executed for failed runs, pending-restored collects, or
  strict-parked (`strictSpecBlock`) collects — those return earlier.
- Care: `item` may have been transitioned/saved by `applyOutcome`;
  merge into the same in-memory struct and Save once.

## Stage 4 — spec of record + docs

- Amend `context/specs/repository-change-coverage-evidence.md`:
  coverage behavior gains the novelty-filter rule; compatibility
  notes `spec_seen` optional field; acceptance criteria extended.
- `docs/architecture.md` + `docs/site/architecture.mdx`: one
  paragraph in the spec-enforcement section describing seen-set
  absorption (foreign changes report once; own re-touches re-fire).

## Gates / risks

- **Gate**: strict spec-drift parking must still fire for genuinely
  new covered changes — verify tests assert findings on first
  collect, quiet on second, re-fire on content change.
- **Risk — absorb timing**: mitigated by Stage-3 placement after
  applyOutcome; tests cover parked/failed non-persistence.
- **Risk — nested worktrees**: hashing joins project-relative paths
  to `root` (project dir), same convention as `ChangedPaths` output;
  defensive clean/escape check.
- **Risk — schema drift**: embedded schema copy must be synced or
  doctor/asset checks fail.

## Test plan (feeds tdd stage)

New `internal/harness/specs_test.go` cases (or `spec_seen_test.go`):

1. No `spec_seen` → findings identical to today.
2. Second collect, unchanged covered paths → zero repeat findings.
3. Content modification of seen path → findings re-fire.
4. Deleted covered path → reportable.
5. Uncovered changed paths never enter `spec_seen`.
6. `spec_seen` survives index.json round-trip; legacy item loads.
7. Parked (strict) collect does not persist `spec_seen`; applied
   collect does.
8. Failed collect does not persist `spec_seen`.
9. Nested-worktree project root hashing.
10. `state` package: `SpecSeen` marshal/unmarshal + schema validity.
