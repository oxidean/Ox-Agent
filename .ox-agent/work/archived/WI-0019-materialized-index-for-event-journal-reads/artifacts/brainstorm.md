# Brainstorm — Materialized index for event journal reads (WI-0019)

Direction was chosen at program level (WI-0011 option A, ADR-0001,
IN-0004). This brainstorm diverges on the *design axes inside* that
direction, using the measured facts from `discovery.md`.

## Framing

`ReadEvents` returns all events → every read is Ω(n) decode. Measured:
~2.06 ms / 17k allocs per call on 491 events; 3–6 calls per command.
A derived index can only win on codec constant + skipped post-processing;
the per-command multiplicity is the bigger practical lever.

## Axis 1 — scope of this WI

- **A1. Index only** (gob artifact + tail-merge, no memo): per-read
  ~2.1 ms → ~1.1 ms; command with 4 reads ~8.4 → ~4.4 ms. Leaves the
  redundant-parse waste in place.
- **A2. Memo only** (~25 lines, stat-keyed): command ~8.4 → ~2.1 ms
  today; but every *process* still pays full JSON decode — at 10×
  journal that's ~20 ms/command forever.
- **A3. Index + memo (recommended)**: command ~8.4 → ~1.1 ms today,
  ~11 ms at 10× journal. Both pieces are small; the memo is nearly
  free and multiplies the index's value. Deferred alternative: ship
  memo first as a micro-WI — rejected, the pair shares the same read
  path and tests.

## Axis 2 — index format

- **B1. gob `[]Event` (recommended)**: stdlib, zero new deps (binary
  size rule); verified roundtrip incl. `nil`/`[]any`/nested maps after
  registering the five JSON concrete types; ~1.6× faster decode than
  `encoding/json` on identical payload — roughly the cost of parsing
  without `data`.
- **B2. JSON-lines index**: identical parse cost to the journal —
  no win. Rejected.
- **B3. Custom binary** (length-prefixed fields, `data` as raw JSON):
  potentially ~2–3× faster than gob but hand-rolled codec + its own
  bug surface for maybe 0.5 ms at current size. Rejected — gob is
  the pragmatic stdlib point.
- **B4. `data` as `json.RawMessage` in the index**: skips the ~0.5 ms /
  ~10k allocs map decode, but `ReadEvents` must still return
  `map[string]any` → requires the lazy-Data refactor (~25 call sites,
  dedupe-semantics change). Separate WI candidate; noted as future
  work, not this scope.

## Axis 3 — index placement

- **C1. `.ox-agent/runtime/` (recommended)**: gitignored by scaffold
  convention, recreated on demand, WI-0015 retention only prunes
  `runtime/runs/*`. Rebuildable cache → correctly uncommitted; avoids
  binary merge conflicts a `state/` artifact would cause.
- **C2. `.ox-agent/state/` committed**: churns every journal append,
  conflicts on union-merge branches. Rejected.
- **C3. `.ox-agent/runtime/cache/`**: same as C1 but nested — the
  existing `cache/` dir is used by other features; a flat
  `runtime/events.index` file is simpler. Minor; plan decides exact
  path.

## Axis 4 — write policy

- **D1. Threshold rewrite (recommended)**: rebuild index when uncovered
  tail > ~64 KB (or index missing/corrupt and journal non-trivial).
  Bounds tail-parse cost; amortizes gob encode.
- **D2. Rewrite on every read when stale**: simpler but gob-encodes
  the whole event set on nearly every command — wasteful.
- **D3. Rewrite on Append**: keeps index always fresh but adds encode
  cost to the write path and still needs read-side verification.
  Rejected — reads already verify and lazily rebuild.

## Axis 5 — EventsFor secondary index

Per-WI event lists could get their own index, but `EventsFor` callers
need full `[]Event` values anyway and WI-filtered reads are a minority
of calls. Rejected for this WI — revisit if profiling shows
`EventsFor` dominating.

## Convergent recommendation

**A3 + B1 + C1 + D1**: gob index at `runtime/events.index` with
sha256-verified prefix, tail-parse, stable merge, threshold rewrite —
plus stat-keyed in-process memoization with explicit `Append`
invalidation. Journal stays source of truth; every failure mode falls
back to today's full parse.

## Preserved disagreement / open questions for spec

- Exact threshold value (64 KB proposed — plan picks with a test).
- Whether memo keys on `(path,size,mtime)` suffices vs also inode —
  spec should pin the invalidation contract.
- gob `Register` calls are global mutable state — must live in `state`
  package init or first-use sync.Once; plan decides placement.
- Line-number edge cases (file-leading blank lines, unterminated final
  line) — spec must pin semantics with tests.
