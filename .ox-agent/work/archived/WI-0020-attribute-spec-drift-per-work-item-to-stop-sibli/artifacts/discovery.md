# Discovery — Attribute spec drift per work item (WI-0020)

Baseline: `1633fe948449812c4c276baa95e51ee0579c59ec`

Source: retrospective learnings appended to
`context/standards/spec-impact-and-config.md` by WI-0018 and WI-0019 —
"sibling-WI baseline skew parks collects under strict enforcement" and
the recommendation to "attribute drift per-WI or re-baseline at first
implementation dispatch."

## The mechanism (verified by reading source)

1. `internal/state/workitem.go:50` — `GitBaseline` is captured **once** at
   `ox-agent start` via `repochange.CleanBaseline(root)`, which returns
   HEAD's OID only when the worktree is clean (empty string otherwise).
   It is never updated afterward.

2. `internal/repochange/git.go:31` `ChangedPaths(root, baseline)` —
   computes the **worktree-vs-baseline** delta:
   - `HEAD == baseline`: all `git status --porcelain=v2` changes.
   - `HEAD != baseline`: `git diff baseline --` (tracked, worktree
     content) + untracked status records.
   There is exactly **one caller**: `internal/harness/specs.go:190`.

3. `internal/harness/specs.go:130` `coverageFindings` — intersects
   `changedPaths` with each indexed spec's `covers:` globs (read live
   from spec files via `appctx.CoveredSpecs`, not the stored index).
   Per spec it emits:
   - `unacknowledged` — covered paths changed but spec not in
     `spec_impact.consulted`/`drift`;
   - `underreported` — covered changed paths missing from
     `output.artifacts`.

4. Findings → `spec.drift` journal events; under
   `policy.yaml` `specs.enforcement: strict` (current setting) a non-empty
   finding set parks the collect behind a durable decision
   (`fileSpecDecision`, `specs.go:393`). The decision question embeds a
   sha256 of the canonical finding set (`specDecisionQuestion`,
   `specs.go:331`); an answered "Accept the drift and proceed" releases
   only **identical** sets (`releasedByDecision`, `specs.go:375`).

## The skew

`git_baseline` is fixed at WI start, but the checkout keeps moving:
sibling WIs merge to the shared branch while this WI is in flight. Every
collect then sees **all** accumulated foreign covered-path changes as
"changed since baseline". Because the finding set grows as more sibling
merges land, its hash changes and each new set files a **new** durable
decision — the release mechanism cannot help across different sets.

Observed cost: WI-0018 filed IN-0008/IN-0009/IN-0010 (all inherited
WI-0015 drift); WI-0019 filed IN-0011 through IN-0015 (all inherited
WI-0015/WI-0018 drift). Eight human decisions, zero real drift.

Coverage is broad — `covers:` globs span `internal/harness/**`,
`internal/repochange/**`, `internal/state/**`, `internal/project/**`,
`internal/appctx/**`, `docs/**`, `schemas/**` — so nearly every merge
touches covered paths.

## What attribution data exists today

- **No default/integration branch detection** anywhere in `internal/`
  (no `origin/HEAD`, no remote default branch logic).
- **No structured ship/merge records**: PR numbers and merge commits
  appear only as free text inside shipping `output.json` findings;
  journal events record transitions and skill completions per
  `work_item_id`, never commit ranges.
- `excluded()` (`git.go:256`) already filters `.ox-agent/work|state|runtime`
  from changed paths; `.ox-agent/context/**` changes do appear but match
  no `covers:` glob.
- The journal (`state.ReadEvents`) does record every WI's lifecycle, so
  per-WI ship ordering is knowable — but not per-commit path ownership.

## Workflow shapes the fix must survive

1. **Shared integration branch** (the program flow): WIs collect on
   `chore/optimization-program-state`; code commits happen only at ship
   time on a short-lived feat branch. Foreign squash-merges are direct
   ancestors of HEAD — indistinguishable from own work by ancestry alone.
2. **Per-WI feature branch** (post-program steady state): WI works on
   `feat/*`, siblings merge to `main`; collects on the feat branch don't
   see sibling merges at all unless main was merged/rebased in.
3. **Dirty tree at start**: `CleanBaseline` returns "" → every collect
   emits `evidence_unavailable` findings (pre-existing behavior,
   orthogonal).

## Test surface

- `internal/harness/specs_test.go` — coverage findings, decision
  filing/release, enforcement modes.
- `internal/repochange/git_test.go` — `ChangedPaths`/`CleanBaseline`
  against real temp repos (porcelain v2, worktrees, renames).
- `internal/state/workitem_test.go` (if present) — baseline capture.

## Constraints

- Deterministic, no daemon, no network: attribution must come from git
  plumbing or journal state already on disk.
- `specs.enforcement: strict` must keep failing closed on genuinely
  unreadable evidence — the fix narrows *what counts as this WI's
  change*, it must not silently weaken the gate.
- Cheap: `ChangedPaths` currently costs ≤2 git invocations per collect;
  the fix should stay in that budget (WI-0018 just consolidated these
  calls — do not regress `GIT_TRACE2_EVENT` invocation-count tests).
