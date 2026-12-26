# ADR-0004: Content-hash seen-set for spec-drift attribution

- Status: accepted
- Date: 2026-12-26
- Work item: WI-0020
- Supersedes: none
- Related: `context/standards/spec-impact-and-config.md` (baseline-skew
  learning), ADR-0001 (optimization program)

## Context

`WorkItem.GitBaseline` is captured once at `ox-agent start` and never
updated. `repochange.ChangedPaths` reports the entire worktree-vs-
baseline delta, and `harness/specs.go coverageFindings` intersects it
with every spec's `covers:` globs. When sibling work items merge to the
shared checkout while a WI is in flight, every collect re-reports all
accumulated foreign covered-path changes as this WI's drift. Strict
enforcement (`policy.yaml specs.enforcement: strict`) parks each new
finding-set hash behind a durable human decision; the release mechanism
only dedupes *identical* sets, so each new merge produces a new hash and
a new decision.

Measured cost: eight human decisions (IN-0008/IN-0009/IN-0010 on
WI-0018, IN-0011 through IN-0015 on WI-0019) — all inherited sibling
drift, zero real spec violations. `covers:` globs span
`internal/{appctx,harness,project,pipeline,repochange,state}` and
docs, so nearly every merge touches covered paths.

True foreign attribution is not available: the codebase has no
default-branch detection and no structured per-WI commit/ship records,
and the workflow that produced the skew (sibling squash-merges directly
on a shared integration branch) makes foreign commits indistinguishable
from own work by ancestry.

## Decision

Track *what this WI has already been shown*, not *who changed it*:

1. **`spec_seen` on the work item** — `index.json` gains an optional
   `map[path]contentHash` recording the worktree content hash of every
   spec-covered changed path at the time it was last evaluated.
2. **Novelty filter before findings** — `coverageFindings` first
   glob-matches `changedPaths` against `covers:` (pure string ops),
   hashes only the matched worktree files, and produces findings
   only for paths that are absent from `spec_seen` or whose hash
   changed. Deleted covered paths are always reportable.
3. **Absorb after evaluation** — `spec_seen` updates to the latest
   hashes on every spec-evaluated collect, whether or not findings
   fired, so foreign changes are reported at most once.
4. **Own re-touches still fire** — if the WI later modifies a path a
   sibling already changed, the content hash differs and the path is
   reportable again. This is the property that separates this design
   from naive path-seen sets and from re-baselining.

Two refinements from specification:

- **Pure-Go hashing**: content fingerprints are SHA-256 of worktree
  file bytes computed in-process, not `git hash-object` — zero new git
  invocations, no worktree-prefix concerns, identical semantics since
  the map only needs a stable fingerprint.
- **Absorb only on durable outcomes**: `spec_seen` merges into
  `index.json` only after the collect's outcome applies (collected,
  blocking, or await-input). Failed, pending-restored, and
  strict-parked collects leave it untouched, so a retried collect
  re-derives identical findings — an apply failure cannot bypass the
  spec gate.

`git_baseline` stays fixed — it remains the evidence anchor for
"changed since WI start"; `spec_seen` is the attribution layer on top.
Fail-closed semantics are unchanged: any *new* covered-path change
still demands consultation, artifact declaration, or a human decision.

## Consequences

- Foreign merges cost at most one decision per distinct change-set per
  WI instead of one per collect-batch; identical repeat drift still
  releases via the existing finding-set hash.
- One extra batched git invocation per spec-evaluated collect, and only
  when covered changed paths exist — within the WI-0018 invocation
  budget.
- `index.json` grows a bounded map (covered paths only, typically
  <50 entries); absent field = empty seen-set = today's behavior for
  in-flight WIs.
- Rejected alternatives (full analysis in WI-0020 brainstorm.md):
  upstream-branch subtraction (no default-branch detection; wrong ref
  for the observed workflow; hides own touches to shared paths),
  re-baseline at collect or stage transitions (absorbs the WI's own
  commits; still fires per merge), status quo (leaves the defect).
