# Brainstorm — WI-0030 spec-trail lifecycle

Trigger: 15 promoted specs + README — the WI-0011 deferred threshold.
Goal: let a spec of record be marked superseded or retired so it leaves
packets and coverage enforcement while staying on disk and in the
journal for audit.

## Option A — Front-matter lifecycle fields (recommended)

Add `status:` (`active` default | `superseded` | `retired`) and
`superseded_by:` (spec rel path, required iff superseded) to
`specFrontMatter`, parsed by the same bounded head-window read that
already serves `covers:`.

- **Lifecycle command**: `ox-agent spec supersede <spec> --by <spec>`
  and `ox-agent spec retire <spec>` rewrite the file's front matter
  atomically, rebuild the index, and journal `spec.superseded` /
  `spec.retired` (project-scoped events, same `spec` rel-path key
  promotion uses). `ox-agent spec list` renders path/status/superseded_by
  fresh from disk — the file is truth, journal is audit.
- **Filtering**: one fresh walk (`appctx.SpecEntries`) parses status +
  covers once per file; packets get active specs only;
  `CoveredSpecs` enforces only active specs. Mirrors the existing
  fresh-read precedent — immune to index staleness, no index schema
  change required (status may still be stored on IndexEntry for
  `context index` display, optional).
- **Re-promote**: spec.md stays source of truth — re-promoting copies
  verbatim, so a spec.md without lifecycle fields reactivates the spec.
  Documented, deliberate, zero merge logic.
- **Pros**: consistent with `covers:` precedent; human-visible in the
  file itself (specs of record are read on GitHub); git-diffable;
  journal stays append-only; no directory moves → journal `spec` path
  keys stay valid.
- **Cons**: front matter is user-editable — needs an invalid-status
  diagnostic like `coversInvalid`; two writers (command + hand-edit)
  must agree on semantics.

## Option B — Journal-only lifecycle

`spec.superseded`/`spec.retired` events; readers derive status by
replaying the journal (promotionState pattern).

- **Pros**: pure append-only, no file mutation, single source of truth.
- **Cons**: every packet compile and every collect replays the journal
  for spec status — ReadEvents is already a known cost center (ADR-0003
  exists because of it); status invisible when browsing the file on
  GitHub, which is where humans actually read specs of record; a spec
  file alone can't say it's dead. Rejected: ergonomics and read cost
  both lose to A.

## Option C — Directory move (`context/specs/` + `archive/`)

Move retired specs to `context/specs/archive/` or a sibling dir.

- **Pros**: filesystem-obvious.
- **Cons**: breaks the `spec` rel-path keys already journaled
  (`context/specs/<slug>.md` in spec.promoted/spec.drift data) — audit
  lookups by path fragment; `kindOf`/`indexRoots`/`specSlugPattern`
  all assume flat dir; `superseded_by` references get uglier.
  Rejected: churn without payoff over A.

## Option D — Index-entry status only

Store status in `index.yaml`, filter at `Entries`.

- **Cons**: `CoveredSpecs` already bypasses the index for exactly this
  staleness reason; hand-edits invisible until `context index`; two
  sources of truth (file vs index). Rejected — A's fresh walk covers
  both consumers uniformly.

## Convergent notes

- **A is the shape**: front matter is already the spec-metadata channel
  (`covers:`), the bounded-read machinery is built, and file-as-truth
  keeps audit honest.
- **Status vocabulary**: `active` (default, also absent), `superseded`
  (requires `superseded_by`), `retired` (no successor — spec simply no
  longer governs). No `draft`: promotion is the act that makes a spec
  of record.
- **Invalid status**: warn-and-treat-as-active for packets (a typo must
  not silently drop coverage), issue line at collect like
  `coversInvalid`. `superseded` without a resolvable `superseded_by`,
  or `superseded_by` on non-superseded, is likewise an issue.
- **Coverage handoff**: `spec supersede` warns (not blocks) when the
  retired spec's `covers:` globs aren't re-declared by the successor —
  the common failure is coverage silently lapsing.
- **Packet cost**: filtering is the point — superseded specs stop
  consuming packet tokens; they remain in `context/specs/` on disk and
  in `spec list` output.
- **Disagreement preserved**: whether `spec list` should also show
  per-spec drift/findings history (join with `spec status` data) or
  stay a pure lifecycle view — deferred to specify; lifecycle view is
  the smaller contract.
- **Out of scope**: auto-supersede on promote, bulk lifecycle ops,
  lifecycle for standards/decisions (same pattern could generalize
  later — note, don't build).
