# Spec: content-hash seen-set for spec-drift attribution (WI-0020)

Direction: ADR-0004 (Option C from brainstorm.md). Amends the coverage
behavior of `context/specs/repository-change-coverage-evidence.md` —
findings fire for *newly changed or modified* covered paths, not for
the entire since-baseline delta.

## Goal

Stop sibling-merge noise from re-firing spec-drift decisions on every
collect, without blinding the gate to the work item's own later touches
to previously-seen paths.

## Work-item state

- `internal/state/workitem.go` `WorkItem` gains
  `SpecSeen map[string]string `json:"spec_seen,omitempty"`` — project-
  relative path → hex content hash, for spec-covered changed paths only.
- `schemas/work-item.schema.json` gains optional `spec_seen`
  (`type: object`, `additionalProperties: {type: string}`); embedded
  asset copy synced via the normal asset flow.
- Absent/empty `spec_seen` = empty seen-set = current behavior. No
  migration, no backfill (mirrors the `git_baseline` compatibility
  rule).

## Coverage behavior change (`internal/harness/specs.go`)

Inside `coverageFindings`, after `changedPaths` is computed and
`validGlobs` built:

1. Compute `coveredChanged` = `changedPaths` entries matching at least
   one valid `covers:` glob (existing `matchSpecGlob`; unchanged).
2. Hash each `coveredChanged` file's **worktree content** with
   SHA-256 (pure Go, `os.ReadFile` + `sha256.Sum256`, hex-encoded) —
   no new git invocation. Unreadable, missing, or escaping-root paths
   are reportable (no hash recorded).
3. A covered path is **reportable** iff it is absent from `spec_seen`
   or its current hash differs from the recorded one.
4. The per-spec loop runs against the reportable set only: `matched`
   and `missing` are computed from reportable paths, so `unacknowledged`,
   `underreported`, and path lists in findings contain only novel or
   modified covered paths. Deterministic ordering preserved.
5. `evidence_unavailable` findings are unchanged — they bypass the
   novelty filter entirely.
6. `spec_seen` is populated with the current hash of **every**
   `coveredChanged` path (reportable or not) and persisted only when
   the collect reaches a durable outcome (see below).

## Persistence timing

- `specEvaluation` carries the computed `seenUpdates
  map[string]string` out of `coverageFindings`.
- The harness merges `seenUpdates` into `item.SpecSeen` and calls
  `item.Save()` **only after the outcome applies durably** — collected,
  applied-blocking, or await-input outcomes. Collects that fail, stay
  pending, or park behind a strict spec-drift decision do NOT update
  `spec_seen`, so a retried collect re-derives identical findings and
  the gate cannot be bypassed by an apply failure.
- A strict-blocked collect leaves `spec_seen` untouched; after the
  human answers and the run re-collects, unchanged foreign paths still
  produce the same finding set (released via the existing
  finding-set-hash mechanism on accept), and the first successful
  collect then absorbs them.

## Semantics notes

- `underreported` now means "a covered path changed since baseline
  *and* its content differs from what this WI was last shown" — a path
  declared in an earlier collect but absent from a later run's
  artifacts does not re-fire while its content is unchanged.
- A sibling's merge fires at most once per distinct content state;
  if the WI later edits the same path, the hash changes and findings
  fire again.
- `spec_seen` entries for paths that stop being covered-changed
  (reverted, spec glob removed) are left in place; they are bounded by
  covered-path count and harmless — a future change to the same path
  compares against the last-seen hash.

## Non-goals

- No foreign/own commit attribution, no default-branch detection, no
  baseline reset or migration (ADR-0004 rejected alternatives).
- No change to `git_baseline` capture, `ChangedPaths`, finding kinds,
  decision options, release hashing, or policy modes.
- No journal schema change; `spec_seen` lives only in `index.json`.

## Acceptance criteria

1. WI without `spec_seen` behaves exactly as today: every covered
   since-baseline change is reportable.
2. A second spec-evaluated collect with unchanged covered paths
   produces no repeat `unacknowledged`/`underreported` findings for
   those paths (the sibling-skew fix).
3. Modifying a seen covered path's content makes it reportable again;
   a covered path deleted from the worktree is reportable.
4. `spec_seen` records hashes only for paths matching `covers:` globs;
   uncovered changed paths never enter it.
5. `spec_seen` persists through `index.json` round-trip; legacy items
   lacking the field load and behave per criterion 1.
6. `spec_seen` does NOT update on failed, pending-restored, or
   strict-parked collects; it DOES update on collected, blocking, and
   await-input outcomes.
7. `evidence_unavailable`, `warn`/`strict`/`off` enforcement,
   finding-set release, and decision filing behave as before.
8. Hashing adds zero git invocations; per-collect file reads are
   limited to covered changed paths.
9. Tests cover: empty/missing seen-set, repeat-collect quiet, content
   modification re-fire, deletion re-fire, uncovered-path exclusion,
   persistence timing (parked vs applied), legacy index compat, and
   nested-worktree path handling.
10. Docs (`docs/architecture.md`, `docs/site/architecture.mdx`) describe
    the seen-set in the spec-enforcement section; the promoted spec
    `repository-change-coverage-evidence.md` is amended to match.

## Verification

`go test ./internal/harness/ ./internal/state/ ./internal/repochange/`,
`go test ./...`, `go vet ./...`, `go build ./cmd/ox-agent`,
`scripts/check-assets.sh`.
