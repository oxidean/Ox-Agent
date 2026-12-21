# Brainstorm — WI-0015 design options

Two bounded halves: (1) cap `prior_outputs` in `appctx.Compile`,
(2) retention sweep for `runtime/runs/`. Discovery fixed the consumer map
and invariants; this pass diverges on *how*.

## Part 1 — prior_outputs capping

Current: `collectedRuns` returns EVERY collected/retry run for the WI;
`Compile` copies them all into `context.prior_outputs`. Growth is linear
in runs-per-WI (observed: 8 dirs for one WI before housekeeping).

- **1a — latest-K per skill**: keep the K most recent collected runs per
  skill name (laterRun ordering). K=1 or 2. Preserves "what did each
  stage skill last conclude" — the actual use case — while bounding the
  list at `skills × K`.
- **1b — total cap N**: keep newest N runs regardless of skill. Simpler,
  but a chatty skill can crowd out others' priors.
- **1c — stage-scoped**: keep only runs from the WI's current/past
  stages, drop nothing else. Doesn't bound count, only filters — weak.
- **Shared fix regardless**: skip runs whose `output.json` is absent
  (retry runs may never have produced one → dangling `path` in packet).
  Also consider excluding `retry`-status runs from priors entirely —
  their outputs were never applied.

Recommendation leaning: **1a with K=2** + skip-missing-output +
exclude-retry — bounds at ~2×skills, preserves retry-adjacent context,
removes dangling paths.

## Part 2 — runs retention

Current: nothing ever deletes `runtime/runs/<id>/`. Consumers need
latest-per-(WI,skill,stage) and latest-per-(WI,pipeline,step) plus all
pending/retry. `runtime/` is gitignored → local-only, no committed-state
risk.

- **2a — age-based sweep on collect+archive**: after a successful
  `run collect` and on WI `archive`, delete run dirs older than
  `retention_days` (default e.g. 30) EXCEPT the keep-set. Predictable,
  self-cleaning, no new commands.
- **2b — count cap per WI**: keep newest M dirs per WI. Bounds memory
  tightly but can delete still-relevant mid-pipeline history on
  long-running WIs.
- **2c — archive-only sweep**: only prune when the WI archives — keeps
  full history while active, cleans at end-of-life. Simplest invariant
  (archived WIs have no pending work), but active long-lived WIs still
  grow unboundedly.
- **2d — manual `ox-agent run prune` command**: explicit, auditable,
  but relies on humans remembering — the problem we're solving is
  *unbounded growth nobody notices*.

Recommendation leaning: **2a** — automatic, bounded, honors all
invariants; pair with 2c's insight by making `archive` sweep
unconditionally for that WI's terminal runs (its stage runs are done).
Keep-set rule shared with Part 1 so packets never reference pruned dirs.

## Open questions for specify

- Exact keep-set encoding: compute per sweep from run.json fields
  (WorkItemID, Skill, Stage, Pipeline, StepID, Status, CreatedAt) —
  already sufficient, no new metadata needed.
- Config knob: `policy.yaml` `budgets` vs new `runtime.retention_days`?
  Lean policy.yaml budgets for consistency.
- Should the sweep also cover `runtime/evals/`? Out of scope — eval
  outputs are the skill-quality record, keep forever.
