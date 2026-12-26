---
covers:
  - internal/repochange/**
  - internal/project/**
  - internal/state/**
  - internal/harness/**
  - schemas/work-item.schema.json
  - docs/cli.md
  - docs/architecture.md
  - docs/site/architecture.mdx
  - docs/site/cli.mdx
  - .ox-agent/context/specs/README.md
---

# Spec: repository-change evidence for spec coverage

## Goal

Make `covers:` enforcement compare the agent's declared artifacts with actual
repository changes, so a covered file omitted from `output.artifacts` cannot
silently bypass reconciliation.

## Work-item baseline

- Add optional `git_baseline` commit ID to work-item state and its schema.
- At `ox-agent start`, before writing the new work item or journal event,
  capture `HEAD` only when the project is a Git worktree, has a valid commit,
  and `git status --porcelain --untracked-files=all` is empty.
- If the project is not Git, has no commit, has staged/unstaged changes or
  non-ignored untracked files, or Git inspection fails, leave the baseline
  unavailable. Starting a work item still succeeds.
- Document that users need a clean worktree, including a committed Ox-Agent
  event journal, to obtain a baseline; dirty starts cannot provide evidence.
- Existing work items without this field remain unavailable; do not infer or
  backfill a historical baseline.

## Repository change set

For a work item with a valid baseline, derive a deterministic project-relative
path set from:

- `git diff --relative --name-status -z --find-renames <baseline> --`, covering
  committed, staged, unstaged, and deleted tracked paths;
- `git ls-files --others --exclude-standard -z -- .`, covering non-ignored
  untracked files under the project root.

The paths must be relative to the Ox-Agent project root so they match
`covers:` globs and artifact paths, even when that root is nested inside a
larger Git worktree.
Ignore any absolute or parent-prefixed output paths defensively.

Include both old and new paths for renames. Exclude `.ox-agent/work/`,
`.ox-agent/state/`, and `.ox-agent/runtime/` as Ox-Agent work/journal/runtime
control-plane data. Git's own commands exclude `.git/` metadata and ignored
untracked output. Do not exclude tracked generated files or other paths merely
because they are hidden/generated; a matching `covers:` glob governs them.

## Coverage behavior

- Continue loading and validating `covers:` from the spec files and preserve
  the existing policy modes.
- Use actual repository changes, not declared artifacts alone, as the paths
  tested against `covers:`.
- Scope findings to *novel* covered changes: the work item records a
  `spec_seen` map of project-relative path → worktree content hash (or an
  `unreadable` sentinel for deleted/unsafe paths) for every covered changed
  path it has been shown. A covered path produces findings only when it is
  absent from `spec_seen`, its fingerprint differs, or its content is
  unreadable while the recorded fingerprint is a real hash. This absorbs
  sibling-merge noise once while still reporting the item's own later
  touches to seen paths.
- `spec_seen` persists only after a collect's outcome applies durably
  (collected, blocking, or await-input); failed, pending-restored, and
  strict-parked collects leave it untouched so retried collects re-derive
  identical findings.
- For a novel covered changed path absent from the output's declared
  artifacts, create an `underreported` finding containing the spec and
  sorted paths.
- For novel covered changed paths where the spec is not in
  `spec_impact.consulted`, create the existing unacknowledged-spec finding
  using actual paths.
- If no valid baseline or Git evidence is unavailable while covered specs
  exist, create an explicit `evidence_unavailable` finding for each such spec;
  do not silently fall back to the declared artifact list. Evidence-
  unavailable findings bypass the novelty filter.
- Distinguish a missing baseline from a Git query failure in evidence-unavailable
  summaries so a durable decision identifies its cause.
- Under `warn`, findings are journaled as `spec.drift` and surfaced as warnings.
  Under `strict`, they use the existing durable decision hold. Under `off`,
  spec evaluation remains disabled.
- Preserve deterministic finding/path ordering and use the existing event and
  input-request formats; no new policy setting is introduced.

## Compatibility and non-goals

- Older work-item indexes remain readable; `git_baseline` and `spec_seen`
  are optional — an absent seen-set evaluates every covered change as novel.
- Git commands use argument arrays, never a shell, and commit IDs are validated
  before use. Content hashing is pure Go (SHA-256 of worktree bytes) and adds
  no git invocations.
- Do not infer a baseline from the current checkout for an existing item.
- Do not add an automatic migration, baseline-reset command, or a blanket
  exclusion for generated source files.
- Do not attribute changes to foreign commits or branches; the seen-set
  deliberately tracks *what was shown*, not *who changed it*.
- Do not change generic lifecycle state or silently mutate request state.

## Acceptance criteria

1. A clean Git worktree with a commit records that commit as the new item's
   baseline before work-item state is written.
2. Non-Git, uncommitted, untracked, or no-commit start conditions leave the
   baseline unavailable without failing `start`.
3. Coverage detects project-relative tracked staged/unstaged/committed changes
   and non-ignored untracked files made after the baseline; deleted paths and
   both rename sides are included. This also works when the project is nested
   below the Git worktree root.
4. A covered changed file omitted from declared artifacts is journaled as an
   `underreported` finding; matching actual paths omitted from `consulted`
   remain unacknowledged.
5. Git evidence failure or missing legacy baseline is explicitly reported and
   never replaced by an artifact-only pass.
6. `warn` journals/surfaces findings, `strict` holds on them through the
   existing durable decision request, and `off` does not inspect Git.
7. `.ox-agent/work/`, `.ox-agent/state/`, and `.ox-agent/runtime/` are excluded;
   tracked generated source remains subject to matching coverage globs.
8. Tests cover clean/dirty/non-Git baselines, missing baseline, tracked and
   untracked changes, deleted/renamed files, exclusions, warning/strict behavior,
   deterministic results, and legacy item compatibility.
9. CLI/architecture docs explain the baseline and unavailable-evidence policy.
10. Init and repair seed a specs README that describes baseline-backed
    coverage and the clean-worktree requirement.
11. A covered path reported once produces no repeat findings while its
    content is unchanged; modifying or deleting it reports again.
12. `spec_seen` records only `covers:`-matched paths, persists through
    `index.json`, and updates only on durable collect outcomes.
13. Content hashing adds no git invocations and reads only covered
    changed paths.

## Verification

Run focused state and harness tests, `go test ./...`, `go vet ./...`,
`go build ./cmd/ox-agent`, `scripts/check-assets.sh`, and
`docs-manifest validate docs/site`.
