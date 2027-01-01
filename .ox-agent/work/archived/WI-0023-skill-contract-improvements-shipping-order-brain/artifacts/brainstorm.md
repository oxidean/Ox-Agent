# Brainstorm: skill contract improvements (WI-0023)

## Framing

Encode three conventions that currently live only in
`context/standards/spec-impact-and-config.md` (or nowhere) into the
skill contracts agents actually read. Skills-only change; the design
space is wording placement, not mechanism.

## Options per gap

### Gap 1 — shipping collect ordering

- **A. Dedicated "Ship ordering" section in shipping SKILL.md** —
  enumerates merge → promote → human-gated `shipped` transition →
  collect → archive → state-branch commit. Self-contained; agents
  reading only SKILL.md get the full contract. Cost: ~8 lines.
- **B. Pointer line to the standards file** — one bullet saying
  "follow the shipping-order standard". Cheapest, but standards are
  repo-local context, not shipped contract — a fresh project's
  materialized skills would reference a file that doesn't exist.
  Rejected: contracts must be self-contained.
- **C. Encode in `next_action` semantics docs** — wrong layer; the
  ordering is shipping-specific, not generic.

**Convergent pick: A.** Evidence: three consecutive WIs rediscovered
this; the standard exists precisely because the contract lacked it.

### Gap 2 — brainstorm `ox-agent start` shape

- **A. Require a start-title line per candidate** — Produces gains:
  "each candidate names a ready-to-run `ox-agent start \"<title>\"`
  line (imperative, scope-bounded)". Mechanical filing; zero schema
  change.
- **B. Structured `candidates` array in output schema** — richer but
  requires output.schema.json changes + eval updates for one
  convenience. Rejected: disproportionate.
- **C. Status quo** — human re-derives titles. Rejected: this is the
  pain being fixed.

**Convergent pick: A.**

### Gap 3 — retrospective learnings conventions

- **A. Enumerate the conventions inline** — append `##` sections to
  `context/standards/<topic>.md` (new topic file when none fits);
  decisions as `context/decisions/ADR-NNNN-<slug>.md` next
  sequential; append don't rewrite. ~4 lines in Produces.
- **B. Reference the adr skill for decisions** — retro already runs
  adjacent to adr in some flows but they're different stages; an
  explicit pointer adds indirection without changing behavior.
  Rejected: keep it direct.
- **C. Status quo** — "context/standards/ or context/decisions/"
  vague. Rejected: convention drift already visible (WI-0022 retro
  had to invent the consulted-spec section name).

**Convergent pick: A.**

## Cross-cutting

- Edit only the three canonical SKILL.md files; same resync flow as
  WI-0022 (sync-assets → rebuild → skills update --yes).
- No changes to other skills — verify/tdd/etc. don't participate in
  these conventions.
- No ADR: contract wording, no architectural decision. The adr stage
  run should record "no ADR warranted" rather than force one.
- Deferred (explicitly out): teaching `run pending`/`status` output
  changes, CHANGELOG consolidation, eval pass — unrelated backlog.

## Open questions

- Should the shipping section name `chore/wi-NNNN-state` explicitly?
  Yes — it's the observed convention and harmless guidance.
- brainstorm title format: imperative lowercase matching WI titles
  ("harden pending-run lifecycle") — encode as guidance, not regex.
