# ADR-0003: Verified derived index for event journal reads

- Status: accepted
- Date: 2026-12-22
- Work item: WI-0019
- Program: ADR-0001 (optimization program, direction A — journal index)

## Context

`state.ReadEvents` reads, JSON-parses, dedupes, and stable-sorts the
entire append-only `events.ndjson` on every call. Measured on the real
journal (491 events / 170 KB): ~2.06 ms and ~17k allocations per call,
and a single `ox-agent run collect` triggers 3–6 calls inside one
process. The journal is committed, union-merged, and grows without
bound, so the cost scales linearly forever. `state/snapshots/` already
established the prefix-verified derived-artifact pattern for replay.

## Decision

1. **On-disk index at `.ox-agent/runtime/events.index`** — a gob-encoded
   snapshot of the post-dedupe, sorted `[]Event` plus meta
   `{version, covered_byte_offset, sha256(prefix), covered_line_count,
   event_count}`. `runtime/` is gitignored by scaffold convention and
   untouched by WI-0015's `runtime/runs/` retention, so the index is a
   correctly-uncommitted rebuildable cache (no binary merge conflicts).
2. **Verify-then-tail**: every read sha256-verifies the covered prefix
   before trusting the index; the uncovered tail is parsed with the
   same dedupe/line-number semantics and stable-merged preferring
   indexed events on `eventOrderKey` ties (exact, because all indexed
   events precede tail events in journal order). Any mismatch,
   corruption, or missing index falls back to today's full parse.
3. **Threshold rewrite**: the index is rebuilt (atomic tmp+rename) when
   the uncovered tail exceeds ~64 KB or no usable index exists;
   write-back is best-effort and never fails a read. `Append` is
   untouched — the journal remains the source of truth.
4. **In-process memoization**: a stat-keyed (`path`, `size`, `mtime`)
   cache in `internal/state` collapses the 3–6 per-command parses to
   one decode; `Append` invalidates explicitly and stat-keying catches
   external appends.
5. **Codec**: `encoding/gob` with `gob.Register` for the five
   JSON-decoded concrete types — stdlib, zero new dependencies,
   ~1.6× faster decode than `encoding/json` on the same payload.

## Consequences

- Per-command journal cost drops ~4–8× today and stays ~2× cheaper per
  process as the journal grows; the index remains Ω(n) decode — it is
  a constant-factor win, not sub-linear (all events are returned).
- New failure modes are self-healing: torn/corrupt/stale index →
  verify fails → full reparse → rebuild.
- Lazy-`data` (`json.RawMessage` + accessor, ~25 call sites) and
  per-WI secondary indexes are documented non-goals — revisit only if
  profiling shows `EventsFor` or `data` decode dominating.
- Supersedes nothing; first derived read-cache in the project.
