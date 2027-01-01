# ADR-0008: Spec lifecycle lives in front matter; file is truth, journal is audit

Status: accepted (WI-0030)
Date: 2027-01-01

## Context

`context/specs/` is append-only by design but had no lifecycle: 15
promoted specs and growing, every packet listing all of them under
`context.specs`, and coverage enforcement (`covers:` globs) applying
to every file forever. WI-0011 brainstorm Option E deferred this until
the trail neared ~15 specs; the threshold is now met.

The design space (full comparison in WI-0030 `artifacts/brainstorm.md`):

- **Front-matter fields** — `status:`/`superseded_by:` beside the
  existing `covers:` channel, parsed by the same bounded head-window
  read.
- **Journal-only status** — derive lifecycle by replaying events.
- **Directory move** — retired specs under an `archive/` subdir.
- **Index-entry status** — store lifecycle in `index.yaml`.

## Decision

Lifecycle state is front matter on the spec file itself:

- `status:` — `active` (default when absent), `superseded`, `retired`.
- `superseded_by:` — `context/specs/<slug>.md` rel path; required iff
  `status: superseded`, meaningless otherwise.

The file is truth. `ox-agent spec supersede|retire|list` reads and
writes front matter directly; the journal records `spec.superseded` /
`spec.retired` events as audit, not as the status source.

Filtering is a single fresh walk shared by packet compile
(`context.specs` lists active specs only) and `CoveredSpecs`
(enforcement applies to active specs only) — the same fresh-read
precedent `CoveredSpecs` already set against index staleness. The
context index may carry status for display but is never the filter.

`ox-agent context promote` keeps copying the work item's `spec.md`
verbatim: spec.md is the source of truth, so re-promoting a spec
whose spec.md lacks lifecycle fields reactivates it. No merge logic.

## Consequences

- Superseded/retired specs stop consuming packet tokens and stop
  enforcing `covers:` — the trail can grow without taxing every run.
- Specs remain on disk, committed, and auditable via `spec list` and
  the journal; nothing is deleted.
- Invalid lifecycle front matter (unknown status, `superseded` without
  a resolvable `superseded_by`) produces a diagnostic and the spec is
  treated as active — a typo must not silently drop coverage.
- `spec supersede` warns when the retired spec's `covers:` globs are
  not re-declared by the successor, surfacing the common failure where
  coverage lapses silently.
- Hand-edits to lifecycle fields are supported but must keep the
  front-matter contract; the command path additionally journals the
  transition for provenance.
- The same pattern could later generalize to standards/decisions —
  deliberately not built now.
