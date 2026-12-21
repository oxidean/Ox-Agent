# Spec-impact and config conventions learned in WI-0015

## Declare the full covered-path set in every collect's `artifacts`

Spec coverage intersects `output.artifacts` with repository changes since
the work-item baseline on EVERY collect — findings accumulate, they are
not per-run deltas. A run that produces no files still must list every
covered path touched so far (review/verify/shipping outputs included), or
`underreported` findings park the outcome under `specs.enforcement:
strict`. When in doubt, enumerate the union of covered changed paths;
extra entries are harmless.

## Optional-with-default yaml fields need a pointer + omitempty

`Policy` is marshaled wholesale by the scaffolder. A plain `int` cannot
distinguish absent from `0`; a `*int` without `omitempty` emits
`field: null`, which integer-typed schemas reject — doctor then fails on
every fresh `init`. Pattern: `*int` + `yaml:",omitempty"` + a
normalizing method (`RunRetentionWindow`).

## Retention keep-sets must be supersets of consumer selections

When two features derive "what to keep" independently (packet
`prior_outputs` vs the run-dir sweep), the keep-set must cover the
consumer's full selection — here, latest-2-collected-with-output per
(work-item, skill) — or a packet can reference a pruned directory
(ADR-0002).
