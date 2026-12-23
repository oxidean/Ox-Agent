# Plan: materialized index for event journal reads

Three stages, all inside `internal/state/` plus two doc lines. No
schema, asset, or API changes; `ReadEvents`/`EventsFor` signatures and
semantics are preserved exactly. Decision: ADR-0003. Spec:
`artifacts/spec.md`.

## Stage 1 — index core: format, verified read, tail merge

New file `internal/state/journal_index.go`; refactor `events.go`.

- Extract today's `ReadEvents` body into `parseJournal(data []byte)
  (events []Event, coveredBytes int, nextLine int, err error)` —
  identical algorithm (TrimSpace/Split/skip-blank/unmarshal/dedupe/
  stable-sort), additionally reporting how many leading bytes form
  complete `'\n'`-terminated lines (`coveredBytes`) and the 1-based
  logical line number of the first uncovered line (`nextLine`,
  computed with the leading-blank adjustment described in the spec).
- `indexMeta{Version, Offset, PrefixSHA256, LineCount, EventCount}` +
  gob encode/decode helpers; `indexPath(root)` →
  `.ox-agent/runtime/events.index`; `init()`/`sync.Once` gob.Register
  for `string`, `float64`, `bool`, `[]any`, `map[string]any`.
- `normalizeGobData` recursive pass after decode: typed-nil `[]any`/
  `map[string]any` inside `data` → empty composites (gob loses
  empty-vs-nil for interface-held slices; JSON never produces typed-nil
  composites, so this restores deep-equal parity with full parse).
- `readIndex(root, data)` → `(events []Event, ok bool)`: read file,
  gob decode, sanity-check Version/EventCount/Offset ≤ len(data),
  sha256 `data[:Offset]`, return indexed events.
- `parseTail(data []byte, meta) ([]Event, error)`: right-trim tail,
  raw split on `'\n'`, line numbers `meta.LineCount + i`, same
  unmarshal/dedupe rules — with `seen` pre-seeded from indexed events
  (`event_id → {event, firstLine}`).
- `mergeEvents(indexed, tail []Event) []Event`: stable merge by
  `eventOrderKey`, preferring indexed on ties.
- `ReadEvents` orchestration (memo added in Stage 2): stat → missing
  → nil; index attempt → tail parse → merge → return; else
  `parseJournal` → `maybeWriteIndex` → return.
- `maybeWriteIndex(root, data, events, coveredBytes, nextLine)`: skip
  when `len(data) < indexMinJournalBytes`; gob-encode meta+events to
  temp + rename; swallow all errors.
- Threshold vars: `indexMinJournalBytes = 32 << 10`,
  `indexRewriteTailBytes = 64 << 10` (package-level, test-shrinkable).

Tests (`journal_index_test.go`, real temp dirs, package `state`):

- Index roundtrip: build via full parse, force second read down the
  index path (assert via a test hook or by corrupting-then-healing),
  deep-equal vs `parseJournal`.
- Prefix mismatch (flip one covered byte), truncation, corrupt gob,
  wrong Version → all fall back to full parse.
- Tail merge: append events after index build — result deep-equals
  fresh `parseJournal` of the grown file; include out-of-order
  `eventOrderKey`s, duplicate IDs across the boundary (identical +
  conflicting), empty `event_id`s, blank lines.
- Line numbers: error cases across the boundary match full-parse
  numbering (leading blanks, interior blanks, no trailing newline).
- Property-style: seeded random event sequences → build index →
  append → compare index-path result vs full parse.
- `maybeWriteIndex` respects `indexMinJournalBytes`; rewrite triggers
  when tail > `indexRewriteTailBytes` (shrink vars in test).

## Stage 2 — per-process memoization

- Package-level `sync.Map` in `events.go` (or `journal_index.go`):
  key = `journalPath(root)`, value `{size, mtime_ns, events}`.
- `ReadEvents` checks stat before any decode; hit → `slices.Clone`.
  Store after every successful read (full, index-assisted, memo-miss).
- `Append` deletes the journal's memo entry after successful write.
- Errors are never memoized.

Tests:

- Two reads, file externally appended between → second reflects
  append (stat mismatch).
- `Append` between reads → new event visible.
- Returned slices are independent (mutating one doesn't corrupt the
  next read).
- Memo survives across `EventsFor` callers implicitly (same
  `ReadEvents`).

## Stage 3 — docs

- `docs/architecture.md` + `docs/site/architecture.mdx` event-journal
  sections: one sentence — journal reads are served from a verified
  derived index under `runtime/` with per-process memoization; the
  journal remains the source of truth.

## Gates

- `go test ./internal/state/` green per stage; `go test ./...`,
  `go vet ./...`, `go build ./cmd/ox-agent` before collect.
- Benchmark sanity (not a gate): `BenchmarkReadEventsReal`-style check
  shows index-path reads cheaper than full parse.

## Risks / assumptions

- gob `Register` globals are process-wide — harmless (idempotent,
  stdlib types only) but must not collide with other gob users
  (none exist in repo).
- `parseJournal` refactor must be verbatim-equivalent — Stage 1 tests
  pin this before any index logic lands.
- Memo TOCTOU (stat-then-return) matches today's ReadFile window —
  accepted, documented in spec.
