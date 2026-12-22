# Discovery — Consolidate repochange git invocations (WI-0018)

Baseline: `d32aa8d8e9b4e763de6ebee51805f6bd0ad07617`

## Current call sites (verified by reading source)

`internal/repochange/git.go` is the only package owning WI-baseline git reads.
Two exported functions, three subprocess spawns per typical use:

| Function | Calls | Where invoked |
|---|---|---|
| `CleanBaseline(root)` | `git status --porcelain --untracked-files=all` + `git rev-parse --verify HEAD` | `internal/state/workitem.go:50` — once per `ox-agent start` |
| `ChangedPaths(root, baseline)` | `git diff --no-ext-diff --relative --name-status -z --find-renames <baseline> --` + `git ls-files --others --exclude-standard -z -- .` | `internal/harness/specs.go:190` — once per spec-evaluated collect |

Adjacent git spawns outside repochange (out of scope, noted for the record):
`state/transition.go` `gitHead` runs 2× `git rev-parse` per `shipped`
transition; `project/doctor.go` runs 3× on `doctor`; `skills/remote.go`
clones/fetches on skill install.

## Measured facts

- Each `runGit` is a fresh `exec.Command` — no batching, no reuse. Cost is
  ~10–30 ms per spawn on this repo (worse on WSL/large trees), paid once per
  WI start and once per collected run on spec-governed items.
- `ChangedPaths` semantics per spec `repository-change-coverage-evidence`:
  the union of (a) tracked paths differing between `baseline` and the
  worktree/index and (b) untracked, non-ignored files, filtered through
  `excluded()` (`.ox-agent/work|state|runtime/`), deduped, sorted.
- `git status --porcelain=v2 --branch -uall` verified empirically (git
  ≥ 2.11): one call emits `# branch.oid <HEAD sha>` + `# branch.head` plus
  per-path entries (`1` ordinary, `2` rename with origPath as a separate
  NUL field under `-z`, `u` unmerged, `?` untracked). Branch headers carry
  the HEAD oid, so the "is baseline == HEAD" check costs zero extra
  spawns.

## Consolidation design (semantics-preserving)

**`CleanBaseline` → 1 call.** `git status --porcelain=v2 --branch
--untracked-files=all`: clean iff no non-header entries; HEAD oid from
`# branch.oid`. `validBaseline` still gates (unborn HEAD yields an invalid
/zero oid → `""`). Same clean-tree contract, half the spawns.

**`ChangedPaths` → 1 call on the common path, never worse than today.**
Always issue `git status --porcelain=v2 --branch -uall -z` first:

- If `# branch.oid == baseline`: status-vs-HEAD is identical to
  diff-vs-baseline for tracked changes (baseline *is* HEAD) and `-uall`
  covers untracked — one call total, done.
- If `branch.oid != baseline` (WI spans commits): issue
  `git diff --no-ext-diff --relative --name-status -z --find-renames
  <baseline> --` for tracked-since-baseline, and take **only** `?`-type
  entries from the already-fetched status output for untracked. Two calls
  total — same as today, and `ls-files --others` is dropped entirely.
  Tracked status entries must be ignored on this path: a file committed
  since baseline then reverted to baseline content shows `.M` vs HEAD but
  is clean vs baseline — trusting status there would false-positive.

Rename handling: diff emits both old+new paths (`parseNameStatus` already
counts 2 fields for R/C); the status fast path must likewise emit both
sides of `2`-type entries (with `-z` the origPath arrives as the next
NUL-terminated field).

Unmerged (`u`) entries: keep them — they are real changed paths, matching
today's diff behavior which also surfaces conflicted paths.

## Out of scope / follow-ups

- `state/transition.go` `gitHead` (2 `rev-parse` per shipped transition):
  could collapse to one `status --porcelain=v2 --branch` read, but it lives
  outside `repochange` and shipped transitions are rare — low value, note
  only.
- Cross-process memoization was rejected in brainstorming: collects are
  separate CLI invocations, so caching cannot help; consolidation is the
  only lever.

## Risks

- Porcelain v2 parsing must handle quoted/unusual paths — `-z` avoids
  quoting entirely, matching today's `-z` usage.
- `branch.oid` on detached HEAD still reports the commit oid — correct.
- Empty repo / unborn HEAD: `CleanBaseline` returns `""` via
  `validBaseline`; `ChangedPaths` callers only run when a baseline exists.
- Windows path/line-ending edge cases are covered by `-z` + byte-level
  parsing identical to today's approach.
