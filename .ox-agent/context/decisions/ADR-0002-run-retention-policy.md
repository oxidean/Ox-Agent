# ADR-0002: Bound packet priors and runtime run retention

- Status: accepted
- Date: 2026-12-21
- Work item: WI-0015
- Program: ADR-0001 (optimization program, direction B + D-lite)

## Context

`runtime/runs/` grows without bound — every `ox-agent run` mints a
directory and nothing ever deletes one (observed: 8 dirs for a single
WI). Three consumers scan the whole tree per call:
`collectedRuns` (packet `prior_outputs`), `collectedSkills` (stage
completion), `pipeline.Progress` (step status). `ox-agent eval` reads a
separate `runtime/evals/` tree and is unaffected by run-dir pruning.

## Decision

1. **Cap `prior_outputs`**: keep the latest 2 collected runs per skill
   (laterRun ordering), skip runs with no `output.json`, and exclude
   `retry`-status runs whose outcomes were never applied.
2. **Age-based retention sweep**: after a successful `run collect` and
   on WI `archive`, delete run dirs older than the configured retention
   window except the keep-set: pending/retry runs, the latest run per
   (WI, skill, stage), and the latest per (WI, pipeline, step).
3. **Config**: retention window lives in `policy.yaml` budgets alongside
   `max_fix_cycles`, defaulting conservatively (30 days).
4. **Shared keep rule**: the cap and the sweep derive "keep" from the
   same computation so a packet can never reference a pruned dir.

## Consequences

- Packet context stays bounded as WIs accumulate runs; agents keep
  recent-per-skill history without unbounded growth.
- Local `runtime/` self-cleans; the event journal remains the durable
  audit trail, so pruning loses reproducibility detail, not history.
- `runtime/evals/` is explicitly out of scope — eval outputs are the
  skill-quality record and are kept forever.
- Supersedes nothing; first retention policy in the project.
