# Brainstorm — Attribute spec drift per work item (WI-0020)

Problem: `git_baseline` is fixed at `ox-agent start`; every collect
re-reports **all** covered-path changes since then — including sibling
WIs' merges — as this WI's drift. Strict enforcement files a new durable
decision per distinct finding-set hash. Measured cost: 8 human decisions
(IN-0008/9/10, IN-0011..15), zero real drift, across two WIs.

Design constraint discovered in discovery: there is no default-branch
detection and no structured per-WI commit/ship records, so "foreign vs
own" cannot be read from git ancestry or the journal directly. Every
option below must live inside that budget: deterministic, local git
plumbing + journal/index state only, ≤ ~2 extra git invocations per
collect.

## Option A — Re-baseline at each successful collect

After `evaluateSpecImpact` runs, set `item.GitBaseline = HEAD` (worktree
changes stay visible because `ChangedPaths` diffs baseline→worktree, not
baseline→HEAD). Journal a `spec.baseline` event for audit.

- **Pros**: ~20 lines; no new git queries; works under every branching
  model; each foreign change fires at most once, then becomes baseline.
- **Cons**: does not distinguish foreign merges from the WI's own commits
  — a WI that commits mid-pipeline on its working branch has those
  commits absorbed silently (own undeclared touches to already-declared
  paths become invisible). Still fires one decision per foreign merge —
  bounded by merge count, not eliminated. Mutates `index.json` during
  collect (new write path; must respect concurrent-collect safety).

## Option B — Upstream subtraction (true foreign attribution)

Detect an integration ref (`git symbolic-ref refs/remotes/origin/HEAD`,
fallback `origin/main`/`origin/master`), compute
`foreignPaths = diff(baseline..upstreamRef)`, and evaluate drift on
`changedPaths - foreignPaths` (paths changed both places need content
comparison to avoid hiding own touches).

- **Pros**: genuinely attributes foreign merges — they never fire.
- **Cons**: needs new default-branch machinery that fails on repos
  without remotes, forks, and detached HEADs; wrong ref in the exact
  workflow that produced the pain (sibling merges landed on
  `chore/optimization-program-state`, not `origin/main` — subtraction
  against origin/main would not have helped WI-0018/0019); path-level
  subtraction hides own touches to files upstream also changed; more git
  invocations against the post-WI-0018 budget. Heaviest option, weakest
  fit to observed reality.

## Option C — Seen-set with content hashes (recommended)

Keep `git_baseline` fixed. Persist per-WI `spec_seen` in `index.json`:
`map[path]contentHash` for every spec-covered changed path already
reported. Each collect:

1. `changedPaths` as today → glob-match against `covers:` →
   `coveredChanged` (pure string ops, no git).
2. Batch-hash only `coveredChanged` worktree contents in **one**
   `git hash-object --stdin-paths` call.
3. Novelty filter: a path is reportable iff absent from `spec_seen` or
   its content hash differs (deleted file ⇒ reportable).
4. Findings computed on the filtered set; afterwards `spec_seen` is
   updated to the latest hashes — absorbing foreign changes whether or
   not they produced findings.

- **Pros**: precise attribution-by-content — a foreign merge fires
  exactly once; if the WI later touches the same path, the content hash
  changes and it fires again (no blind spot like Option A/C-naive);
  no git-ref assumptions, works in every branching model and on remotes-
  less repos; one extra batched git call only when covered changes
  exist; fail-closed semantics untouched — genuinely new covered changes
  still demand acknowledgment.
- **Cons**: new persisted state in `index.json` (bounded — covered paths
  only, typically <50 entries); slightly more complex than A; hash-object
  on worktree files means "content" = worktree state, which is exactly
  what `ChangedPaths` already measures, so semantics stay consistent.
- **Variant C-naive** (seen paths without hashes) rejected: a sibling's
  change to path P would permanently immunize the WI's own later
  undeclared touch to P.

## Option D — Re-baseline at stage transitions

Refresh `git_baseline` when the WI enters `implementing` (spec is frozen
by then; pre-implementation stages produce no covered-path changes).

- **Pros**: smallest semantic change; matches the retrospective's
  literal suggestion.
- **Cons**: partial fix — siblings merging during implementation (the
  longest stage) still skew verify/shipping collects; does not help WIs
  already mid-flight; same own-commit absorption caveat as A.

## Option E — Status quo + documentation

Keep behavior; document the "accept once per finding-set" workflow.

- **Pros**: zero code.
- **Cons**: leaves the actual defect — every parallel WI keeps paying
  human-decision tax; contradicts the program's token/human-time goals.

## Recommendation

**Option C** (seen-set with content hashes). It is the only option that
both eliminates repeat foreign drift *and* preserves detection of the
WI's own later touches to previously-seen paths, with no branching-model
or remote assumptions. Option A is the fallback if implementation
reveals `index.json` mutation during collect is unsafe.

## Open questions for specify/plan

- Exact `index.json` schema addition (`spec_seen` field name/versioning,
  backward compat for WIs without it — absent = empty seen-set, safe).
- Whether `spec_seen` updates journal an event (audit) or stay silent
  (index.json is already the WI's mutable state).
- Hash coverage: worktree content via `hash-object --stdin-paths`;
  confirm behavior for deleted/renamed covered paths (reportable).
- Interaction with `evidence_unavailable` findings — orthogonal, keep.
