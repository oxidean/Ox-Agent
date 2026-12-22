---
covers:
  - internal/state/**
  - docs/architecture.md
  - docs/site/architecture.mdx
---

# Spec: materialized index for event journal reads

## Goal

Serve `state.ReadEvents` (and therefore `EventsFor`) from a verified
derived index plus a per-process memo, preserving the exact output
contract of today's full parse. Decision record: ADR-0003. Brainstorm:
`artifacts/brainstorm.md` (convergent pick A3+B1+C1+D1).

`events.ndjson` remains the append-only source of truth; `Append` is
unchanged except for memo invalidation. Every index failure mode falls
back to the current full-parse path — the index is a cache, never a
correctness dependency.

## Contracts

### Index file — `.ox-agent/runtime/events.index`

- gob stream written atomically (temp file + rename in the same
  directory).
- Payload: a meta struct followed by `[]Event`:
  - `Version` (const 1), `Offset` (bytes of journal covered; always
    ends immediately after a `'\n'`), `PrefixSHA256` (hex of
    `journal[:Offset]`), `LineCount` (the 1-based line number the first
    uncovered journal line has under today's numbering — see Line
    numbers), `EventCount` (must equal `len(events)`).
- `gob.Register` is called for the five concrete types JSON decoding
  produces inside `data`: `string`, `float64`, `bool`, `[]any`,
  `map[string]any`. Registration happens once (package `init` or
  `sync.Once`) inside `internal/state`.
- **gob nil-loss normalization (verified empirically)**: gob does not
  preserve empty-vs-nil for slices inside interface values — `[]any{}`
  decodes as `[]any(nil)`, which `reflect.DeepEqual` distinguishes.
  JSON can only produce `[]any{}` (from `[]`) or untyped `nil` (from
  `null`), never a typed-nil slice, so after decode every typed-nil
  `[]any`/`map[string]any` inside `data` is normalized back to the
  empty composite. Without this, indexed events would fail dedupe
  DeepEqual checks and violate the deep-equal acceptance criterion.

### Read path (`ReadEvents`)

Order of attempts; first success wins:

1. `os.Stat` journal; missing → `nil, nil` (today's contract — the
   index is never consulted for a missing journal).
2. Memo hit: entry keyed by absolute journal path matching
   `{size, mtime_ns}` → return `slices.Clone` of cached events.
3. Index hit: index file exists, `len(data) ≥ Offset`,
   `sha256(journal[:Offset]) == PrefixSHA256`, gob decodes cleanly,
   `EventCount`/`Version` sane → parse tail, merge, return.
4. Full parse (today's algorithm verbatim) → best-effort index
   write-back → memo store → return.

Index-assisted reads also memo-store their merged result.

### Tail parsing and merge

- Tail bytes = `journal[Offset:]`. Split on `'\n'` **without**
  left-trimming; apply right-trim equivalent to today's
  `TrimSpace(whole-file)` right edge (the tail always contains the
  file's end). Blank-after-trim elements are skipped but still consume
  line numbers.
- Each tail line is `json.Unmarshal`ed into `Event`; failures report
  `event journal line <n>` where `n = LineCount + elementIndex`
  (1-based over the tail's split elements, blanks included).
- Dedupe: a `seen` map is seeded from indexed events
  (`event_id → {event, line}`) before scanning tail lines. Tail
  events follow today's rules exactly: identical repeat dropped,
  conflicting repeat → error citing the indexed (or earlier tail)
  line number, empty `event_id` never deduped.
- Merge: stable merge of the indexed slice (already sorted by
  `eventOrderKey`) with the tail's survivors (sorted stably by
  `eventOrderKey` in tail journal order), preferring indexed events on
  equal keys. This is exactly equivalent to full-parse-then-stable-
  sort because every indexed event precedes every tail event in journal
  order.
- After merge, result must be identical (deep-equal) to what the full
  parse would return for the same journal bytes.

### Line numbers

`LineCount` stored in the index = the 1-based line number, under
today's `TrimSpace`-then-`Split` semantics, of the first journal line
after the covered prefix. At build time it is computed from the same
parse that produced the events — including the file-leading-blank-line
adjustment `TrimSpace` performs. Tests pin: interior blank lines,
file-leading blank lines, missing trailing newline, and blank-only
tails.

### Memoization

- Package-level `sync.Map` in `internal/state`: key = absolute
  journal path → `{size, mtime_ns, events}`.
- Only successful reads are memoized; errors are never cached.
- `Append` deletes the entry for its journal path. External appends
  are caught by the stat key (size/mtime change). A same-size,
  same-mtime-ns rewrite is accepted as a non-case (documented).
- Memo hits return `slices.Clone(events)` so callers can never mutate
  the cached backing array.

### Write-back policy

- After a successful full parse: write the index when
  `len(journal) ≥ indexMinJournalBytes`.
- After an index-assisted read: rewrite when uncovered tail bytes
  `> indexRewriteTailBytes`.
- Both thresholds are package-level variables so tests can shrink
  them; defaults `indexMinJournalBytes = 32 << 10`,
  `indexRewriteTailBytes = 64 << 10`.
- All index I/O is best-effort: any error is swallowed; reads never
  fail because of the index.

### `EventsFor`

Unchanged — it keeps calling `ReadEvents` and inherits the speedup.

## Acceptance criteria

1. `ReadEvents` output is byte-for-byte semantically identical to the
   pre-change implementation for every journal shape: missing file,
   empty file, blank lines (leading/interior/trailing), missing
   trailing newline, duplicate event IDs (identical and conflicting),
   empty `event_id`, union-merge-interleaved appends, out-of-order
   `eventOrderKey`s.
2. Second `ReadEvents` call in one process is served from memo; an
   `Append` between calls is observed (memo invalidated).
3. An external append (separate write to the journal file) is observed
   via stat-key mismatch.
4. Corrupt, truncated, wrong-version, or prefix-mismatched index files
   all degrade to full parse and self-heal on write-back.
5. Index-assisted reads produce results deep-equal to full parses —
   covered by a property-style test generating event sequences,
   forcing index build, appending tails, and comparing.
6. Error line numbers match today's numbering across the index
   boundary, including the leading-blank-line edge.
7. `go test ./...`, `go vet ./...`, `go build ./cmd/ox-agent` clean.
8. Docs: `docs/architecture.md` and `docs/site/architecture.mdx` event
   -journal sections gain one sentence noting reads are served from a
   verified derived index under `runtime/` (journal stays source of
   truth).

## Out of scope

- Lazy `data` (`json.RawMessage` + accessor) — separate WI candidate.
- Per-WI secondary indexes for `EventsFor`.
- Changing `Append`, journal format, or event schema.
- `runtime/evals/` or any non-journal state.
