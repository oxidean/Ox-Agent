# Spec: skill contract improvements (WI-0023)

Direction: ADR-0007. Encodes three operational conventions inline in
the skill contracts agents read, replacing knowledge that currently
lives only in repo-local standards or nowhere.

## Goal

Agents following only SKILL.md (fresh project, no standards context)
get the shipping collect ordering, the brainstorm start-title shape,
and the retrospective learnings conventions — without re-learning
them per work item.

## Edit 1 — `skills/shipping/SKILL.md`: ship ordering section

Add a dedicated section (after "Spec reconciliation", before
"Operating rules"):

> ## Ship ordering
>
> The ship sequence has a hard order — collect this run only after
> the human gate clears:
>
> 1. Merge the delivery PR.
> 2. Promote the spec: `ox-agent context promote <wi>`.
> 3. Clear the human-gated `shipping → shipped` transition
>    (`ox-agent transition <wi> shipped --by <name>` — a pending
>    approval request resolves it).
> 4. Collect this run LAST of the shipping actions: its
>    `next_action: advance_stage` crosses `shipped → retrospecting`.
>    Collecting while still in `shipping` fails with "no lifecycle
>    path" and strands the run pending.
> 5. After retrospective/progress, `ox-agent archive <wi>` and
>    commit `.ox-agent` state on a separate `chore/wi-NNNN-state`
>    branch — never mixed into the feature PR.

## Edit 2 — `skills/brainstorm/SKILL.md`: start-shaped candidates

Extend "Produces":

> candidate directions as `artifacts` (one per option) with
> tradeoffs and open questions in `findings`; each candidate names
> a ready-to-run `ox-agent start "<title>"` line (imperative,
> scope-bounded, matching work-item title style) so selected options
> file mechanically. Feeds `specify` once a direction is chosen.

## Edit 3 — `skills/retrospective/SKILL.md`: learnings conventions

Extend "Produces":

> a retro summary in `summary`/`findings`; durable learnings
> promoted into `context/standards/<topic>.md` as appended `##`
> sections (create a new topic file when none fits — never rewrite
> existing sections) and decisions into
> `context/decisions/ADR-NNNN-<slug>.md` at the next sequential
> number, so later packets inherit them.

## Mechanics

- Canonical `skills/{shipping,brainstorm,retrospective}/SKILL.md`
  only; then `scripts/sync-assets.sh` → rebuild binary →
  `ox-agent skills update --yes` → materialized `.ox-agent/skills/`
  + `assets.lock` — all in the same PR (check-assets leg 3).
- No Go code, no schema changes, no eval changes, utility skills
  (`clean-user-facing-text`, `remove-ai-marks`) untouched.

## Acceptance criteria

1. The three SKILL.md edits land verbatim-or-tighter per above.
2. Embedded tree + materialized skills + assets.lock resynced in the
   same change set; `scripts/check-assets.sh` clean.
3. `go test ./...`, `go vet ./...`, `go build ./cmd/ox-agent` clean
   (no code changes — regression net only).
4. WI-0024+ skill runs observe the new contract text in their
   packets (materialized skills carry it).

## Non-goals

- No changes to other skills' contracts.
- No standards-file rewrites (they stay as repo-local supplements).
- No lifecycle/state-machine changes — the shipping→shipped human
  gate itself is untouched; this WI only documents the ordering.
