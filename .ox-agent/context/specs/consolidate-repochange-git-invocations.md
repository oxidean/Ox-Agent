---
covers:
  - internal/repochange/**
---

# Spec: consolidate repochange git invocations

## Goal

Reduce git subprocess spawns on the WI-baseline evidence path while
preserving the exact changed-paths contract that spec
`repository-change-coverage-evidence` defines: the union of tracked paths
differing between the WI baseline and the worktree/index, plus untracked
non-ignored files, minus `.ox-agent/work|state|runtime/`, deduped and
sorted.

## `CleanBaseline` — one call always

Replace `git status --porcelain` + `git rev-parse --verify HEAD` with a
single:

```
git status --porcelain=v2 --branch --untracked-files=all
```

- Clean iff every output line is a `#`-prefixed header; any entry line
  means dirty → return `""`.
- HEAD candidate comes from `# branch.oid <sha>`; pass it through the
  existing `validBaseline` gate. Unborn HEAD emits
  `# branch.oid (initial)` → invalid → `""`. Missing `branch.oid` → `""`.
- Errors still return `""` (callers treat absence as "no baseline").

## `ChangedPaths` — one call on the common path, never worse than today

Always issue first:

```
git status --porcelain=v2 --branch -uall -z -- .
```

Parse branch headers (`# branch.oid`) and entries:

- `1 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <path>` — ordinary change; path is
  the remainder of the NUL-terminated record (may contain spaces).
- `2 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <X><score> <path>` — rename/copy;
  under `-z` the origin path arrives as the NEXT NUL-terminated field.
  Emit BOTH paths, matching `parseNameStatus`'s R/C two-field behavior.
- `u <XY> <sub> <m1> <m2> <m3> <mW> <h1> <h2> <h3> <path>` — unmerged;
  emit the path.
- `? <path>` — untracked; emit the path.
- `# ...` — headers; only `branch.oid` is consumed.

Then:

- **`branch.oid == baseline`** (the common case — WI work is usually
  uncommitted at collect time): status-vs-HEAD is identical to
  diff-vs-baseline for tracked changes, and `-uall` covers untracked.
  The parsed entry set IS the answer.
  - Porcelain paths are repository-root-relative, never cwd-relative.
    When `root` is the worktree root (a `.git` entry exists there — the
    common case) no translation is needed: ONE git call total. When
    `root` is nested inside a larger repo, one `git rev-parse
    --show-prefix` call supplies the prefix to strip — TWO calls, still
    no worse than today.
  - Known, accepted divergence: status also reports index-vs-HEAD state,
    so a path staged with a change and then reverted to HEAD content in
    the worktree is listed here while `git diff <baseline>` (worktree
    only) would omit it. The result is a conservative superset — the
    staged change is a real repository mutation — reachable only in this
    narrow stage-then-revert shape.
- **`branch.oid != baseline`** (WI spans commits, or `branch.oid` absent):
  issue `git diff --no-ext-diff --relative --name-status -z
  --find-renames <baseline> --` for tracked-since-baseline, and take ONLY
  `?`-type entries from the already-fetched status output for untracked
  (prefix-translated like the fast path). Two calls at the worktree
  root, three for a nested project — the ancestor path never beats
  today but never regresses it either when root is the worktree root.
  Tracked status entries MUST be
  ignored on this path: a file committed since baseline then reverted to
  baseline content shows `.M` vs HEAD but is clean vs baseline — trusting
  status would false-positive it.
- `git ls-files --others` is eliminated on both paths.

Post-processing is unchanged: `excluded()` prefix filter, dedupe, sort.
`parseNameStatus` stays for the diff path. `validBaseline` still rejects
bad baselines before any subprocess runs.

The `-- .` pathspec preserves today's cwd-subtree scoping (equivalent to
`diff --relative` + `ls-files -- .`). `CleanBaseline` keeps whole-worktree
scope (no pathspec), matching today's unscoped status.

## Out of scope

- `internal/state/transition.go` `gitHead` (2× `rev-parse` per shipped
  transition) and `internal/project/doctor.go` / `internal/skills/remote.go`
  git calls — different packages, different cadence; possible follow-up.
- Cross-process caching — collects are separate CLI invocations; caching
  cannot help (brainstorm direction).
- No config knobs, no schema/asset changes, no doc changes (internal
  mechanics; architecture docs do not describe spawn counts).

## Acceptance criteria

1. `CleanBaseline` issues exactly one git invocation; clean tree + valid
   HEAD returns the oid, dirty tree / unborn HEAD / non-repo returns `""`.
2. `ChangedPaths` with `baseline == HEAD` issues exactly one git
   invocation and returns the same path set as the old
   diff+ls-files implementation across: modified, staged, untracked,
   renamed (staged), path-with-spaces, ignored-file, and
   `.ox-agent/`-excluded cases.
3. `ChangedPaths` with `baseline` an ancestor of HEAD issues exactly two
   git invocations (`status` then `diff`), never `ls-files`, and returns
   the union of tracked-since-baseline paths and untracked files —
   including the revert-to-baseline-content case staying absent.
4. Invalid baseline still errors before any subprocess; output remains
   deduped and sorted.
5. Invocation counts are asserted by tests using a stub `git` on PATH
   (or equivalent), not by timing.
6. `go test ./...`, `go vet ./...`, `go build ./cmd/ox-agent` pass.

## Spec reconciliation

This spec establishes a NEW spec of record covering `internal/repochange/**`.
It overlaps `repository-change-coverage-evidence` on the same paths —
changes must consult BOTH specs and enumerate covered paths in
`output.artifacts`. It preserves that spec's changed-paths contract
verbatim; the optimization is invocation-count only. It does not amend
`cap-packet-prior-outputs-and-add-runtime-runs-re` or
`expose-spec-enforcement-outcomes-in-work-item-st`.
