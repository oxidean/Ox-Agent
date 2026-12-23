# Brainstorm — optimization opportunities for Ox-Agent

Divergent pass over the surfaces named in `discovery.md`, grounded in the
code paths actually read. Ordered roughly by leverage; effort/impact are
estimates, not commitments.

## Option A — Journal-level materialized index for `events.ndjson`

`state.ReadEvents` reads, parses, dedupes (`reflect.DeepEqual` per duplicate
ID), and re-sorts the entire append-only journal on **every** call. It runs
inside `Compile` via `ownedRequestIDs` — i.e. on every `ox-agent run` — plus
`status`, `transition`, `archive`, `state explain/replay`. The journal is
committed, append-only, and grows forever; every CLI invocation is a fresh
process so in-process caching buys nothing.

- **Shape**: keep `events.ndjson` as source of truth; add a derived,
  verified snapshot (same pattern as `state/snapshots/` per-WI replay) that
  records parsed events + byte offset. Reads parse only the appended tail
  and merge; rewrite the snapshot when the tail exceeds a threshold.
- **Tradeoffs**: preserves append-only semantics and merge-union behavior;
  adds a second derived artifact that must stay honest (prefix verification
  like `snapshot.go` already does). Real cost today is small — ~270 events —
  this pays off as the journal grows across many WIs.
- **Open questions**: does the dedup/sort semantics survive incremental
  merge exactly (interleaved branch appends already stress this)? Is a
  byte-offset snapshot acceptable under the union-merge driver, or do
  merge commits invalidate offsets?

## Option B — Bound `runtime/runs/` growth

`collectedRuns` (`appctx/packet.go`) scans every run directory ever created
and reads each `run.json` on every packet compile, filtering by work item.
Runs are never pruned — this repo alone accumulated 8 dirs for one WI before
housekeeping. Cost is O(total runs) per dispatch and grows without bound.

- **Shape**: cheapest honest fix is retention — `run collect` (or WI
  `archive`) sweeps run dirs older than N days / beyond a cap for terminal
  WIs. Alternative: a per-WI runs index written at dispatch.
- **Tradeoffs**: run dirs hold packet+output — the audit trail. The journal
  already records outcomes (`skill.completed` etc.), so pruning old run dirs
  loses reproducibility detail, not history. An index adds a file to keep
  consistent; retention adds a policy knob.
- **Open questions**: is run-dir history consumed by anything besides
  `collectedRuns` (`eval` reads recorded outputs!)? `ox-agent eval` scores
  "recorded eval outputs" — pruning may break eval replay. Must check
  before choosing retention vs index.

## Option C — Consolidate `repochange` git fan-out

`CleanBaseline` runs `git status --porcelain` + `git rev-parse` at WI
creation; `ChangedPaths` runs `git diff --name-status` + `git ls-files
--others` per spec-check collection. Each is a fresh subprocess (~10-30ms
each on this repo, worse on large trees/WSL). Called once per WI plus once
per collected run on spec-governed items.

- **Shape**: `git status --porcelain=v2 --branch -uall` emits HEAD + all
  changed/untracked paths in ONE call and could serve both functions where
  semantics allow; or memoize `ChangedPaths` per (baseline, HEAD) pair
  within a process — though cross-process calls dominate, so consolidation
  beats caching here.
- **Tradeoffs**: `ChangedPaths` diffs against the WI baseline, which may
  lag HEAD if the WI spans commits — `status` semantics differ subtly;
  needs care to preserve the "changes since baseline" contract that spec
  `repository-change-coverage-evidence` defines. Small absolute win.
- **Open questions**: how often do WIs actually span commits (baseline !=
  HEAD at collection)? If rare, status-based single-call is nearly free.

## Option D — Relevance-filter packet context lists

`Compile` lists **every** context entry of every kind (standards, decisions,
specs, references) as paths in every packet, plus all collected prior
outputs for the WI. Nothing is ranked or filtered — the `token_budget: 8000`
is advisory text, not enforcement. As `context/specs/` grows (promote is
append-mostly) and WIs accumulate priors, every packet's reading list grows
linearly, and agents may burn tokens opening irrelevant specs.

- **Shape**: intersect `context.specs` with the WI's declared artifacts /
  `covers:` globs (the coverage machinery already computes this at
  collection — reuse it at compile); cap `prior_outputs` to the latest per
  skill or last N; consider making `references` opt-in per skill.
- **Tradeoffs**: highest token leverage of the list — this is the stated
  mission. Risk: over-filtering starves skills of context they need;
  `covers:` is path-based and may miss conceptual relevance. Needs a
  conservative first cut (cap priors, keep all specs) before semantic
  filtering.
- **Open questions**: what fraction of packet-listed specs does a typical
  stage actually read? Instrument once before designing the filter.

## Option E — Spec-trail lifecycle (supersede/archive promoted specs)

Promoted specs are append-only by design, but nothing marks a spec
superseded — `context/specs/` only grows, and every packet lists all of
them (feeding Option D's growth). There is `spec status` for enforcement
outcomes but no spec lifecycle command.

- **Shape**: `ox-agent spec supersede <spec> --by <new-spec>` or a
  front-matter `status:` field filtered at `Entries`/`CoveredSpecs` time.
  Journaled like other transitions.
- **Tradeoffs**: governance-sensitive — specs of record are the contract;
  silently filtering could hide drift. Must keep superseded specs visible
  to `spec status`/audit even if excluded from packets.
- **Open questions**: does any WI actually need supersession yet, or is
  this premature? (Only 2 promoted specs exist today.)

## Option F — Binary size diet (measure first)

Mission says "keep the binary small". Dev build here is 16.5MB
(`nodwarf5`, no `-s -w`); release builds strip via ldflags. True release
size is unmeasured — first step is `go build -ldflags "-s -w"` + a dep
breakdown before proposing anything.

- **Shape**: if release size is ~8MB+, candidates are dependency audit
  (cobra+pflag vs hand-rolled flags — big refactor, probably not worth
  it), gzipping embedded text assets (skills/schemas are ~936K of mostly
  text, ~3-4x compressible, costs a decompress step on materialize), or
  build-tag trimming.
- **Tradeoffs**: gzip-embed adds runtime complexity and a failure mode to
  the most reliability-critical path (materialization). Dependency swaps
  are high-effort/low-reward. Honest prior: probably not worth it unless
  release size is egregious.
- **Open questions**: what IS the release binary size today? Measure
  before ranking.

## Option G — `input wait` poll → fsnotify

`input wait` uses a backoff `time.After` poll loop. fsnotify on
`state/input/` would wake instantly, but adds a dependency and Windows/WSL
edge cases for a command humans run a handful of times per WI.

- **Tradeoffs**: real UX latency win (~poll interval → instant) but tiny
  usage frequency; new dep + platform risk. Lowest priority on this list.

## Option H — `CoveredSpecs` reads whole spec files per collection

Collection parses every file under `context/specs/` fully (`parseCovers`
needs only front matter). At current scale (2 specs, ~9KB) this is noise;
at 50 specs it's ~250KB of reads+parses per collect.

- **Shape**: read only the front-matter window, or cache by (path, mtime,
  size). Deliberately fresh-parse was chosen over the stored index for
  correctness — a cache must preserve that guarantee.
- **Tradeoffs**: small win, small effort; only matters once the spec trail
  grows — couples naturally to Option E.

## Convergent notes / preserved disagreements

- **Measurement before commitment**: Options A, C, F, H are all "pay off
  later" — none hurt today. A cheap instrumentation pass (journal bytes,
  runs count, release binary size, specs count over the last N releases)
  would rank them honestly instead of by intuition.
- **Disagreement worth keeping**: token-side (D, E) vs runtime-side (A, B,
  C). The mission statement says token-efficient, but the actual user pain
  today is housekeeping (dead runs, stale WIs) — Option B addresses a real
  observed cost, not a projected one.
- **Suggested first cut if one direction is chosen**: D-lite (cap
  `prior_outputs`, leave specs alone) + B-retention behind a flag — both
  are small, reversible, and attack observed growth rather than projected.
