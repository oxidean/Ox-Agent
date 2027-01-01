# Brainstorm — validate-only + schema pointer (WI-0022)

Builds on `discovery.md`.

## Option 1 — validate surface shape

- **A. `ox-agent run validate <run-id>` subcommand.**
  Discoverable in `run --help`; keeps `collect`'s contract pure (collect
  = validate + journal + apply). Can later grow (validate packet,
  validate against a different schema). Needs a shared helper so collect
  and validate can't drift: extract the read+schema+artifact-path block
  from `collectLocked` into `harness.ValidateRunOutput(root, runID)`.
- **B. `run collect --validate-only` flag.**
  Fewer commands, but "collect" that doesn't collect is a lie; also
  inherits collect's pending-run semantics awkwardly (validate a
  collected run to re-check? confusing).
- **C. Validate inside `run pending` or doctor.**
  Wrong layer — validation is per-run on-demand, not a sweep.

**Recommendation: A.** Extract `ValidateRunOutput` returning
`(output map[string]any, err error)`; `collectLocked` calls it, the new
`run validate` cmd calls it and prints a compact verdict. Strictly
read-only: no lock needed (no mutation), no journal, no run.save, no
spec_seen, no sweep. Works on pending runs (the case that matters);
on non-pending runs it can still validate the file on disk — harmless
and useful for post-mortem debugging of failed runs.

Validation scope = exactly the pre-outcome checks collectLocked performs:
JSON parse → `contract.ValidateFile` against the skill's output schema →
`validateArtifactPaths`. Semantic checks (next_action enum is already
schema-enforced; spec coverage is collect-time) stay in collect.

## Option 2 — schema pointer in skill contracts

- **A. One line in the shared Invocation contract** across all
  ox-agent/* pipeline skills: "Read the schema file at `output.schema`
  (resolved under `.ox-agent/`) before writing — `eval` flags and
  finding shapes are per-skill and only the schema is authoritative.
  Pre-flight with `ox-agent run validate <run-id>`."
  Canonical `skills/<name>/SKILL.md` × ~13 + materialized resync +
  assets.lock — one PR (check-assets leg-3).
- **B. Embed schema JSON in packet.json.**
  Bigger packets, duplicated content, still needs a pointer. Rejected.
- **C. `run schema` print command.**
  The path is already in the packet; defer — additive later if wanted.

**Recommendation: A.** Cheap, prevents the entire burn-a-run class.
Ties into `run validate` so the contract names the actual pre-flight.

## Which skills get the line?

The 13 pipeline skills sharing the boilerplate contract (adr, brainstorm,
code-review, discover-context, discussion, implementation,
multi-stage-plan, progress, retrospective, shipping, specify, tdd,
verify). NOT clean-user-facing-text / remove-ai-marks — utility skills
with different contracts (verify during implementation).

## Cross-cutting

- `run validate` output format: `valid: <run-id> (<skill>)` or per-error
  lines `invalid: <run-id>: <error>`. Exit code carries pass/fail.
- Docs: architecture.md work-loop + cli surface; AGENTS.md blurb gains
  `run validate` mention? Check whether blurb lists subcommands — it
  mentions `run` generally; a one-word addition may be warranted.
- Tests: validate valid/invalid output, non-pending run, missing
  output.json, artifact-path violation; CLI exit codes; collect path
  unchanged (refactor must be behavior-identical — existing collect
  tests are the regression net).
- Spec coverage: touched paths internal/harness/run.go,
  internal/cli/run.go (+tests), skills/*/SKILL.md (canonical),
  .ox-agent materialized copies + assets.lock, docs pair.
