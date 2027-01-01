---
name: ox-agent/shipping
description: Prepare a verified work item for delivery with release notes, rollout evidence, and rollback instructions.
---

# shipping

Prepare a verified work item for delivery with release notes, rollout evidence, and rollback instructions.

## Invocation contract

- You run against a work-item packet (JSON): `context` carries the bounded inputs, `constraints` the limits, and `output` declares where to write your result (`output.path`, relative to `.ox-agent/`) and the schema it must satisfy (`output.schema`). `work_item_dir` and `artifacts_dir` give the resolved `.ox-agent`-relative paths of the work item's directory and its artifact directory.
- Read the schema file at `output.schema` (resolved under `.ox-agent/`) before writing — `eval` flags and finding shapes are per-skill and only the schema is authoritative. Pre-flight with `ox-agent run validate <run-id>` before declaring the run complete.
- Write exactly one JSON object to `output.path`. `ox-agent` schema-validates it on collection, journals the outcome, and applies your declared `next_action`.
- `next_action.type` must be one of `advance_stage` (unit of work done — move to the next stage), `retry` (needs another pass — the run does not count as done, so the skill stays dispatchable), `escalate` (blocked on work — needs a human), `await_input` (needs a human answer — the run files a durable request and stays dispatchable), or `complete` (stage/pipeline finished). Always include a `reason`.
- On `escalate` the runtime files a durable input request and marks the item blocked — the human answers asynchronously via `ox-agent input respond`; do not wait for an in-turn reply.
- To ask the human a question without blocking the item, use `next_action.type: await_input` with the question in `reason` (add `options` for a decision request). The runtime files a durable request, the run stays dispatchable, and the answer lands in your next packet under `context.inputs`. Never rely on a synchronous host prompt — async-chat surfaces expire it before a human sees it.

## Consumes

- verification results, open gates from `policy.yaml` (including `specs.enforcement`), and the item's artifact set.

## Produces

- a ship-readiness `verdict` plus `findings` listing outstanding gates; `escalate` when a human approval is required.

## Spec reconciliation

- When the item's `spec.md` should inform future work, promote it with `ox-agent context promote <wi>` before finishing — `archive` prints the same hint for an unpromoted spec.

## Ship ordering

The ship sequence has a hard order — collect this run only after the human gate clears:

1. Merge the delivery PR.
2. Promote the spec: `ox-agent context promote <wi>`.
3. Clear the human-gated `shipping → shipped` transition (`ox-agent transition <wi> shipped --by <name>` — a pending approval request resolves it).
4. Collect this run LAST of the shipping actions: its `next_action: advance_stage` crosses `shipped → retrospecting`. Collecting while still in `shipping` fails with "no lifecycle path" and strands the run pending.
5. After retrospective/progress, `ox-agent archive <wi>` and commit `.ox-agent` state on a separate `chore/wi-NNNN-state` branch — never mixed into the feature PR.

## Operating rules

- Load only the current work-item packet and referenced artifacts.
- Preserve evidence and disagreement rather than inventing certainty.
- Do not exceed the permissions or paths in the input contract.
- Return a compact structured result matching the output schema.
- Work-item artifacts go under `artifacts_dir` and the item's directory is `work_item_dir` — both come resolved in the packet, so never derive or glob the work-item path yourself. Content with a declared home elsewhere (context entries, decisions) keeps its own contract location. Promote durable decisions and blockers into the appropriate work-item artifact.

## Evaluation

Self-report quality flags in `eval` (booleans — set each true only when
genuinely satisfied): `gates_assessed`, `readiness_verdict`, `escalates_for_approval`. `preserves_scope` reports that you stayed
inside the supplied context and constraints.
