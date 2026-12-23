# Plan: consolidate repochange git invocations

Single-package change in `internal/repochange/git.go` + `git_test.go`.
No other packages touched; no assets, schema, or doc changes.

## Stage 1 — porcelain v2 parsing + `CleanBaseline` single call

- Add `parseStatusV2(data []byte) (headOID string, entries []statusEntry,
  err error)` (names TBD) in `git.go`:
  - Split on NUL; `#`-prefixed records are headers — consume
    `# branch.oid <value>` (record `(initial)`/missing as "").
  - `?` records: path is the remainder after `? `.
  - `1` records: 8 fixed fields then path-remainder (spaces allowed).
  - `2` records: 9 fixed fields then path; consume the NEXT NUL record as
    origPath; emit both.
  - `u` records: 10 fixed fields then path.
  - Malformed records → error (fail closed like `parseNameStatus`).
- `CleanBaseline`: one `runGit(root, "status", "--porcelain=v2",
  "--branch", "--untracked-files=all")`; empty entries + `validBaseline(head)`
  → return oid, else `""`. No pathspec — whole-worktree scope preserved.
- Tests (existing style, real temp repos):
  - existing `TestCleanBaseline*` must still pass unchanged.
  - new: invocation count via `GIT_TRACE2_EVENT` — truncate the trace
    after repo setup, call `CleanBaseline`, assert exactly one
    `"event":"start"` record whose argv is the status call.

## Stage 2 — `ChangedPaths` fast/slow paths

- `ChangedPaths(root, baseline)`: keep `validBaseline` gate. Issue
  `runGit(root, "status", "--porcelain=v2", "--branch", "-uall", "-z",
  "--", ".")` once; parse via Stage-1 parser.
- `head == baseline` → path set = all parsed entries (tracked changes,
  renames both sides, `?` untracked, `u` unmerged) → dedupe/`excluded`/
  sort → return. ONE call.
- `head != baseline` (or absent) → `runGit(root, "diff",
  "--no-ext-diff", "--relative", "--name-status", "-z", "--find-renames",
  baseline, "--")` for tracked + ONLY `?`-entries from the status output
  for untracked → merge through the same dedupe/`excluded`/sort tail.
  TWO calls; `ls-files` gone.
- Keep `parseNameStatus`, `excluded`, `validBaseline`, `runGit` as-is.
- Tests — parity + counts, all via real repos + `GIT_TRACE2_EVENT`
  (truncate-then-count, assert argv contains no `ls-files`):
  - fast path (`baseline == HEAD`): modified, staged, untracked, staged
    rename (both paths), unstaged delete, path-with-spaces, ignored dir,
    `.ox-agent/` excluded entries — assert identical set to spec and
    exactly 1 invocation.
  - slow path (commit after baseline, then worktree edits): tracked
    committed-since-baseline + staged + unstaged + untracked union;
    **revert case**: commit a change at baseline+1 then restore file to
    baseline content — status shows `.M` vs HEAD but path must NOT
    appear; exactly 2 invocations.
  - nested-worktree test already exists — must still pass (pathspec `-- .`
    preserves subtree scoping; assert no `../` leakage).
  - invalid baseline errors before any invocation (trace stays empty).

## Stage 3 — verify, dogfood, promote

- `go test ./internal/repochange/ -v`, then `go test ./...`,
  `go vet ./...`, `go build ./cmd/ox-agent`.
- Real-world smoke: run `./ox-agent doctor` + a `run collect`-adjacent
  path (`ox-agent status`) — exercise CleanBaseline/ChangedPaths against
  this repo (baseline d32aa8d is an ancestor → slow path live).
- `ox-agent context promote WI-0018` so the new spec joins
  `context/specs/`; refresh index if the command requires it.
- Commit on a `feat/wi-0018-*` branch off `chore/optimization-program-state`
  and open a PR into that branch (same flow as WI-0015's #97).

## Gates and risks

- **Revert-to-baseline false positive** is the one semantic trap: slow
  path must ignore tracked status entries. Pinned by dedicated test.
- Porcelain v2 field counts are fixed per record type; a parser that
  splits naively on spaces breaks on paths with spaces — tests cover.
- `GIT_TRACE2_EVENT` requires git ≥ 2.22 (2019); repo already requires
  modern git for `status --porcelain=v2` anyway.
- Nested-worktree scoping: `-- .` pathspec + cwd-relative paths preserve
  today's `--relative`/`ls-files -- .` semantics — verified empirically
  and pinned by the existing nested test.
- Unmerged (`u`) entries: emit path; matches today's diff surfacing
  conflicted paths.
- Spec overlap: `internal/repochange/**` is covered by BOTH this spec and
  `repository-change-coverage-evidence` — every collect declares both in
  `spec_impact.consulted` and enumerates `internal/repochange/git.go`,
  `internal/repochange/git_test.go` in `output.artifacts`.
