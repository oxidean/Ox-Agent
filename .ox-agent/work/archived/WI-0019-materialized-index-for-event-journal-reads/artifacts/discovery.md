# Discovery — Materialized index for event journal reads (WI-0019)

Baseline: `d44fd1120bce3ad39dc5d32eeaac9c847047956e`

Brainstorm source: WI-0011 option A — "derived verified snapshot +
tail-parse for `ReadEvents`, mirroring `state/snapshots/` prefix
verification."

## Current read path (verified by reading source)

`internal/state/events.go` `ReadEvents` (lines 64–99) is the single read
path for the journal:

1. `os.ReadFile` the whole `state/events.ndjson`; missing file → `nil`.
2. `strings.TrimSpace` the entire content, `Split("\n")`, skip lines that
   trim to empty.
3. `json.Unmarshal` each line into `Event`; failures report a 1-based
   line number counted over the *trimmed* content.
4. Dedupe by `event_id`: identical repeat (`reflect.DeepEqual`) is
   dropped; a conflicting repeat is an error citing both line numbers.
   Events with empty `event_id` are never deduped.
5. `sort.SliceStable` by `eventOrderKey` — millisecond value parsed from
   `evt_<ms>_<suffix>` ids, RFC3339 timestamp fallback, `0` last.

`EventsFor` (`internal/state/transition.go:221`) wraps `ReadEvents`,
filters `work_item_id`, applies `limit`. `state/snapshot.go` (`Replay`,
`Explain`) consumes `EventsFor`.

All journal reads funnel through these two functions — verified by grep:
no other file parses `events.ndjson` (only `scaffold.go` creates it and
`doctor.go` seeds it). Call sites:

| Caller | Function | Frequency |
|---|---|---|
| `appctx/packet.go:298` (`ownedRequestIDs`) | `ReadEvents` | every `ox-agent run` dispatch / `context compile` |
| `harness/specs.go:290` | `ReadEvents` | every spec-evaluated collect |
| `harness/run.go:292` | `EventsFor` | run lifecycle |
| `input/input.go:241,495` | `ReadEvents` | input request/respond/wait |
| `appctx/promote.go:145,166` | `ReadEvents` | spec promote |
| `cli/events.go:29`, `cli/spec.go:53` | `ReadEvents` | CLI reads |
| `cli/workitem.go:74`, `cli/run.go:252` | `EventsFor` | CLI reads |
| `state/transition.go`, `state/snapshot.go` | `EventsFor` | transitions, replay/explain |

A single `ox-agent run collect` can trigger 3–6 `ReadEvents` calls inside
one process (packet compile + spec check + progress + input scan).

## Measured facts (benchmarked on the real journal)

Journal today: **491 events / 170 KB**; `data` payload median 118 B,
p90 259 B, max ~2 KB.

| Benchmark | ns/op | B/op | allocs/op |
|---|---|---|---|
| `ReadEvents` (full path, real file) | ~2,060,000 | ~1,407,000 | ~17,211 |
| `json.Unmarshal` all lines into `Event` | ~1,530,000 | ~894,000 | ~16,586 |
| `json.Unmarshal` top-level fields only (no `data`) | ~1,045,000 | ~397,000 | ~5,967 |
| `gob.Decode` of identical `[]Event` | ~937,000 | ~786,000 | ~16,551 |

Decomposition:

- `data` map decode ≈ 0.5 ms + ~10.6k allocs of the JSON cost.
- Remaining ~0.5 ms of `ReadEvents` = `ReadFile` + `TrimSpace`/`Split`
  + dedupe map + stable sort.
- `encoding/gob` round-trips `Event` including `map[string]any` data
  (verified empirically: `nil`, `[]any`, nested `map[string]any` all
  survive after `gob.Register` of the five JSON-decoded concrete types:
  `string`, `float64`, `bool`, `[]any`, `map[string]any`). Decode is
  ~1.6× faster than `encoding/json` on the same payload — roughly the
  cost of parsing *without* `data`.

## Key structural finding (shapes the whole design)

`ReadEvents` returns **all** events, so every correct read is Ω(journal
size) decode — a materialized index cannot be sub-linear. Its achievable
wins are constant-factor:

1. cheaper codec (gob ≈ 1.6–2× vs `encoding/json`),
2. skip dedupe + stable-sort post-processing (~25% of parse cost),
3. tail-only incremental work — avoids re-running post-processing over
   old events, but the index still stores and decodes every event.

The dominant *practical* win is different: **the same process calls
`ReadEvents` 3–6× per command**. An in-process memo collapses that to a
single decode — ~20–30 lines. The on-disk index then reduces that one
decode ~2×. Both together are the design; neither alone captures the
full win. Commands are one-shot processes, so nothing carries across
invocations except the on-disk artifact.

## Design (recommended)

### A. Verified on-disk index — `.ox-agent/runtime/events.index` (gob)

- **Location**: `runtime/` is already gitignored by scaffold convention
  (`.ox-agent/.gitignore` → `runtime/`) and recreated on demand;
  WI-0015's retention sweep only prunes `runtime/runs/*`, so the index
  survives. Uncommitted is correct: it is a rebuildable cache, and a
  committed binary under `state/` would churn and conflict on merges.
- **Contents**: meta `{version, covered_byte_offset, sha256(prefix),
  covered_line_count, event_count}` + the post-dedupe, sorted `[]Event`
  for the covered region.
- **Read path**: read journal → if `size ≥ offset`, sha256 the covered
  prefix and compare → match: gob-decode index, parse only the tail
  lines, dedupe tail events against a `seen` map seeded from indexed
  events, stable-merge preferring indexed events on `eventOrderKey`
  ties → return. Any mismatch, corruption, or missing index → today's
  full-parse path, then best-effort rebuild.
- **Write-back**: atomic tmp+rename when the uncovered tail exceeds a
  threshold (~64 KB) or no usable index exists and the journal is
  non-trivial. Best-effort — index write failures never fail a read.
  Concurrent writers: last-writer-wins via rename; a torn file fails
  decode/hash → rebuild.
- **Append path untouched** — `events.ndjson` remains the source of
  truth; the index is derived.

### B. In-process memoization in `internal/state`

`sync.Map` keyed by absolute journal path → `{size, mtime_ns, events}`.
`Append` explicitly invalidates (and stat-keying catches external
appends: size/mtime change). ~20–30 lines. Makes the 3–6 calls per
command cost one decode.

## Brainstorm open questions — resolved

- **Dedup/sort survival under incremental merge**: yes. The index
  stores post-dedupe sorted events; tail events dedupe against a seen
  map seeded from indexed events (preserving DeepEqual targets and
  original line numbers for conflict errors). The merge is stable and
  prefers indexed events on equal `eventOrderKey`s — exactly what
  full-parse-then-stable-sort produces, because every indexed event
  precedes every tail event in journal order.
- **Byte-offset validity under union-merge**: not trusted. The sha256
  of the covered prefix is verified on every read; a union-merge (or
  any rewrite) that changes prefix bytes → mismatch → full reparse +
  rebuild. Rare and correct-by-fallback.
- **Line-number semantics**: today's errors count lines over
  `TrimSpace(whole file)`. The index stores the effective starting line
  number for the tail, computed at build time with identical
  trim/split logic; tail parsing splits raw (no leading trim) so
  interior blank lines keep their numbers. File-leading blank lines are
  covered by storing the computed offset; tests pin the edge cases.

## Alternatives considered

- **JSON index file**: load cost ≈ journal parse cost — no win.
  Rejected.
- **Lazy `data` (`json.RawMessage` + accessor)**: skips ~0.5 ms +
  ~10k allocs per parse but touches ~25 `event.Data[...]` call sites
  and changes dedupe semantics (byte vs map equality). Larger refactor;
  candidate follow-up WI if profiling justifies.
- **Committed index under `state/`**: binary churn + merge conflicts;
  `runtime/` is the right home.
- **Memoization only, no index**: captures today's redundancy but
  leaves Ω(n) JSON decode per process; the index halves that constant
  and the pair is what keeps growth affordable.

## Risks

- gob format drift: versioned meta + decode-failure fallback →
  self-healing.
- Concurrent `ox-agent` processes racing index writes: atomic rename,
  last-writer-wins, torn file fails decode → rebuild.
- Stale memo after external append: stat keying catches it; same-process
  `Append` invalidates explicitly.
- Spec impact: `internal/state/**` is inside
  `repository-change-coverage-evidence`'s `covers:` — this change does
  not alter baseline/change-detection semantics → conforms; declared
  in `spec_impact`.
