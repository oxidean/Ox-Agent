# Discovery — optimization surface for Ox-Agent

## Codebase map

~20.6k LOC Go, 16 `internal/` packages. Heaviest files: `harness/run.go` (940),
`project/scaffold.go` (803), `input/input.go` (738), `project/doctor.go` (705),
`harness/specs.go` (565), `skills/remote.go` (421). Embedded assets ~936K,
canonical `skills/` ~812K, `.ox-agent/` ~1.4M.

## Constraints (AGENTS.md / project.yaml)

- Binary stays small, deterministic, token-efficient — optimizations should
  be measured against packet size, event-journal growth, and binary weight.
- `.ox-agent/` compatibility and append-only event semantics are contractual —
  no format breaks; acceleration must preserve replay correctness.
- No npm/Bun/project-local runtime — Go binary + embedded assets only.

## Existing optimizations already in place (do not re-propose)

- Package-level `regexp.MustCompile` everywhere — no compile-in-loop found.
- `state/snapshot.go` — persisted snapshots accelerate event folding; only
  newer events replay, with prefix verification so accelerated and full folds
  cannot diverge.
- `assets.CheckLock` walks bounded asset dirs; `sync-assets.sh` excludes
  `__pycache__`/dotfiles/`*.pyc` from the embedded tree.
- Kernel file locks (`internal/filelock`) replaced lock-file reclaim.

## Candidate optimization surfaces for brainstorm

1. **Token efficiency of packets** — `context compile` bounds packets at
   `token_budget` (8000 default). Surface: `appctx/index.go` (context index +
   specs `covers:` globs), artifact carry-forward between stages, spec trail
   growth (`context/specs/` is append-mostly).
2. **Event journal growth** — `state/events.ndjson` is append-only and every
   command may fold it. Surface: fold cost vs WI count, snapshot coverage
   (only WI-0002 has a snapshot today), `state explain/replay` cost.
3. **Repo-change detection** — `internal/repochange/git.go` (new in 1b326a2)
   shells out to git per packet/collection; surface: invocation count, diff
   scope, caching.
4. **Binary size / startup** — embed.FS of ~936K assets; `selfupdate`,
   `project/scaffold.go` materialization cost on `init`/`update`.
5. **Skill helper scripts** — Python in `clean-user-facing-text`
   (stylometry scoring) and `remove-ai-marks`; shell helpers. Surface: runtime
   cost per invocation, dependency footprint.
6. **Input polling** — `internal/input/input.go` durable requests; surface:
   `input wait --timeout` implementation (sleep/poll vs fsnotify).
7. **CI/release pipeline** — `.github/workflows/*`, goreleaser + cosign;
   surface: build matrix time, release latency (probably out of scope for
   code optimization but worth listing).

## Specs of record relevant to scope

- `context/specs/repository-change-coverage-evidence.md` — covers
  `internal/repochange/**`, `internal/project/**`, `internal/state/**`,
  `internal/harness/**` (surfaces 2, 3, 4 partially).
- `context/specs/expose-spec-enforcement-outcomes-in-work-item-st.md` —
  covers `internal/cli/spec.go`, `docs/cli.md` (read-only status surface).

## Findings summary

The codebase is small and already carries the obvious wins (compiled regexes,
snapshot-accelerated folds, bounded walks). The highest-leverage remaining
surfaces are token-side: packet compile size, spec-trail/index growth, and
per-stage artifact carry-forward — plus the new `repochange` git-scan cost
introduced last week. Binary-size and CI optimizations are lower leverage.
