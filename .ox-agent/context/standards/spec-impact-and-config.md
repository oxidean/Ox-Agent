# Spec-impact and config conventions learned in WI-0015, WI-0018, and WI-0019

## Sibling-WI baseline skew parks collects under strict enforcement

A work item's `git_baseline` is fixed at `start`. When a sibling WI merges
first, every file that sibling touched shows up as "changed since
baseline" for the later WI — spec coverage cannot attribute changes to
the WI that made them, so strict enforcement files spec-drift decisions
on inherited diffs (IN-0008/IN-0009/IN-0010 during WI-0018). The finding
set is a stable hash: answering "Accept the drift and proceed" releases
later runs whose findings are identical, so declare the WI's own covered
paths in `output.artifacts` consistently and one acceptance covers the
whole item. Cancelling and re-collecting cannot clear it — the drift is
real relative to the baseline, just not yours.

## `collect` auto-advances; do not `advance` again immediately

`applyOutcome` advances the stage itself when the collected skill
completes it (`stageComplete`). Running `ox-agent advance` right after
such a collect skips the next stage's skills entirely — WI-0018 jumped
planning→verification, bypassing tdd/implementation, and had to be
transitioned back (`verifying → implementing` is a legal lifecycle edge).
After a collect, check `ox-agent status <wi>`: if the stage already
moved, dispatch `ox-agent run <wi>` directly; `advance` is only for
stages the collect could not complete (multi-skill stages mid-flight) or
gated transitions.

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

## Never collect a synthetic failure output to close a duplicate run

`run collect` applies the output's verdict to the work item: a
`status: failed` / `verdict: blocked` result transitions the item to
`blocked`, files a durable input request, and leaves `blocked_from`
set — WI-0019 was blocked this way by a superseded duplicate shipping
dispatch (IN-0016). For a pending run that was dispatched by mistake and
never executed, delete the run directory instead: `runtime/` is
gitignored local state, the journal keeps the dispatch event, and no
input noise is filed. If a run must be closed through collect, use
`status: complete` with `next_action.type: complete`.

## `encoding/gob` loses empty-vs-nil inside `any` fields

Gob cannot distinguish a nil slice/map from an empty one once the value
is stored as `any` — `[]any{}` decodes back as nil, and the same holds
for `map[string]any`. Anything persisted through gob that must
`reflect.DeepEqual`-match a JSON-decoded original (the journal index's
payload does exactly this for dedupe parity) needs an explicit
normalization pass post-decode. See `normalizeGobData` in
`internal/state/journal_index.go`.

## Materialized assets must ride the canonical change's PR

`check-assets.sh` leg 3 compares the dogfooded `.ox-agent/` tree against
canonical asset dirs. When a canonical schema/asset changes, the
materialized copy (`.ox-agent/schemas/`, `.ox-agent/assets.lock`, etc.)
must land in the SAME PR — splitting them leaves main failing
check-assets between merges. WI-0020's work-item schema change initially
shipped canonical-only and had to be amended mid-flight to include
`.ox-agent/schemas/work-item.schema.json` + `assets.lock`.

## Output schemas differ per skill — read `eval` and `findings` shapes first

The code-review schema rejects the generic eval flags other skills use
(`evidence_based` etc.) and enumerates severity as
critical/major/minor/trivial/info — a mismatched output fails
validation and BURNS the run (status failed, re-dispatch required).
Before writing any output.json, check that skill's
`schemas/output.schema.json` for the exact `eval` properties and
finding object shape rather than copying a sibling skill's output.
Since WI-0022 every pipeline SKILL.md also says this, and
`ox-agent run validate <run-id>` pre-flights output.json against the
schema without consuming the run — validate before collect.

## Declare `spec_impact.consulted` for every spec whose `covers:` intersects

Spec coverage fires findings for any spec of record whose `covers:`
globs match your declared `artifacts` but which appears in NEITHER
`spec_impact.consulted` NOR `spec_impact.drift` — "touched covered
paths without consultation". The `covers:` globs are broad
(`internal/harness/**`, `docs/**`), so most WIs intersect several
promoted specs. For each intersecting spec, actually read it and
declare it under `consulted` (change conforms) or `drift` (change
contradicts/extends it). Omitting the field entirely — as WI-0022's
first tdd collect did — parks the outcome behind a spec-drift
decision (IN-0020) even when the change is perfectly compatible.
This is the consulted-side twin of the artifacts rule above: the
strict gate needs BOTH the touched-path union AND the consulted-spec
set declared on every collect.

## Shipping collects need the human gate cleared FIRST

A shipping run's `next_action: advance_stage` cannot cross the
human-gated `shipping → shipped` lifecycle edge — `run collect` fails
with "no lifecycle path shipping → retrospecting", restores the run to
`pending`, and nothing advances. WI-0020's shipping run sat uncollected
~24h because of this; WI-0021 hit it again on the first collect attempt.
Correct order: merge the PR → `ox-agent transition <wi> shipped --by
<name>` → THEN `ox-agent run collect <shipping-run>` — the collect's
advance_stage completes `shipped → retrospecting`. The new dedup guard
(WI-0021) makes the stranded pending run visible via `run pending`
immediately instead of silently accumulating.
