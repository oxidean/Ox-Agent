# Brainstorm — pending-run lifecycle hardening

Builds on `discovery.md`; this pass turns the options into a recommended
design with tradeoffs.

## Options

### 1. Dispatch dedup — where does the guard live?

- **A1. `Dispatch` refuses on pending `(wi, skill)` match, `Force` escape.**
  Single invariant point; covers single-skill AND pipeline dispatches.
  Cost: `DispatchRequest` gains a field; every caller must decide.
  Pipeline steps sharing a skill name could false-positive — mitigated
  by keying on `(wi, skill, stage)` or including `StepID` in the match.
- **A2. `NextSkill` skips skills with pending runs.**
  Keeps `Dispatch` dumb; but `run --skill X` override bypasses it, and
  the pipeline path has its own guard anyway. Leaves a hole exactly where
  the incident happened (explicit `--skill` re-dispatch is the dangerous
  case).
- **A3. CLI `run` pre-check only.**
  Simplest, but duplicates logic and misses future callers of Dispatch.

**Recommendation: A1.** The incident vector was an explicit re-dispatch;
a guard that lives below the CLI can't be bypassed by flag choice.
Match key: `(WorkItemID, Skill)` — a pending run for the same skill on
the same item is never legitimate to have two of; `Force` covers the
exotic retry-after-dead-dispatch case. Error names the pending run id so
the operator can collect or delete it.

### 2. Archive gate — refuse, warn, or sweep?

- **B1. Refuse with `--force`.** CLI archive command lists pending run
  ids for the item and refuses; `--force` overrides. Operator choices
  stay explicit: collect the run, delete the run dir, or force.
- **B2. Warn only.** Cheap but proven ignorable — the WI-0020 run sat
  for a day.
- **B3. Auto-sweep pending runs on archive.** Dangerous: silently
  discards dispatched work; a pending run may be mid-flight on a manual
  adapter. Rejected.

**Recommendation: B1.** `state` can't import `harness` (cycle), so the
check lives in `internal/cli` archive: new `harness.PendingRunsForItem`
(or reuse a detailed listing) → refuse unless `--force`.

### 3. Pending triage — what should `run pending` show?

- **C1. Table: `run_id  work_item  skill  stage  created  flag`.**
  Flag column marks `archived`/`unknown` work items — the orphan signal.
  Requires `PendingRuns` to return `*Run` (or a summary struct); single
  caller, cheap change. Tests updated.
- **C2. Add `--json`.** Nice-to-have; defer — the table solves the
  observed pain. Can add later without breaking anything.

**Recommendation: C1.** Also worth considering `run pending` sorting by
created-at (oldest first = most orphaned).

## Cross-cutting

- `collectedSkills` already implements "latest run per skill wins" —
  the dedup guard composes with it: once the pending run collects, the
  skill is done; if it's deleted, dispatch unblocks naturally.
- `DispatchRequest.Force` also useful for `run --force` CLI flag;
  pipeline path never sets it (progress already guards).
- Docs: `docs/architecture.md` run lifecycle section + AGENTS.md
  toolkit blurb if behavior is user-visible (`run pending` output
  format changes are).
- Specs: `cap-packet-prior-outputs-and-add-runtime-runs-re.md` covers
  run-dir retention — check `covers:` overlap; this WI touches
  `internal/harness/run.go`, `internal/state/transition.go` (read-only),
  `internal/cli/run.go`, `internal/cli/workitem.go`, tests, docs.

## Disagreement preserved

- Auto-supersede on duplicate dispatch (mark old run failed/superseded)
  was considered and rejected: mutating a pending run's status on a
  second dispatch hides the operator's intent and complicates collect
  replay semantics. Refuse-and-name is more honest.
- Keying dedup on `(wi, skill, stage)` vs `(wi, skill)`: stage adds
  precision but the same skill legitimately runs at one stage per item;
  `(wi, skill)` is simpler and the false-positive surface is nil in
  practice.
