# Spec: run output pre-flight validation + schema-pointer contract (WI-0022)

Direction: ADR-0006. Adds a read-only `ox-agent run validate <run-id>`
pre-flight and teaches every pipeline skill to consult `output.schema`
before writing — eliminating the burn-a-run-on-schema-mismatch class.

## Goal

Agents can validate output.json against the skill's output schema
WITHOUT triggering collect's terminal failure path, and the skill
contract tells them the schema file is authoritative and how to
pre-flight.

## Part 1 — `harness.ValidateRunOutput` + `run validate`

### Extraction (`internal/harness/run.go`)

New exported helper:

```go
func ValidateRunOutput(root, runID string) (map[string]any, error)
```

Performs exactly the pre-outcome validation `collectLocked` runs today,
in order:

1. `LoadRun(root, runID)` — run must exist.
2. Read `run.Dir/output.json` — missing file is an error.
3. `json.Unmarshal` into `map[string]any`.
4. `contract.ValidateFile` against
   `.ox-agent/skills/<skill>/schemas/output.schema.json`
   (`strings.TrimPrefix(run.Skill, "ox-agent/")` as today).
5. `validateArtifactPaths(output["artifacts"])`.

Returns the parsed output map on success. Errors are descriptive
(invalid JSON, schema violation with contract error, artifact-path
violation, missing run/output). NO mutation: no `run.save`, no journal,
no `state.Append`, no `spec_seen` update, no `SweepRuns`, no work-item
lock, no status change — valid or invalid.

`collectLocked` refactors to call `ValidateRunOutput` for steps 2–5,
preserving the existing failure semantics EXACTLY: schema failure →
`run.Status = "failed"` + `journalFailureOnce`; artifact-path failure →
same path; deferred-journaled-outcome checks
(`deferForJournaledOutcome`) stay in collectLocked (they need run
state). Behavior must be identical — existing collect tests are the
regression net. The `output` map returned feeds the rest of
collectLocked unchanged.

Note: `collectLocked`'s current order is schema-validate raw bytes
BEFORE unmarshal; `ValidateRunOutput` unmarshals first then validates
the parsed doc — `contract.ValidateFile` takes bytes today; check its
signature and keep byte-level validation to preserve error messages
exactly (validate raw `outputData` bytes, then unmarshal for the
artifact-path check + return value).

### CLI (`internal/cli/run.go`)

New subcommand `ox-agent run validate <run-id>`:

- Success: `valid: <run-id> (<skill>)` on stdout, exit 0.
- Failure: `invalid: <run-id>: <error>` on stderr, exit 1 —
  distinguishable by callers/agents.
- Works for pending AND non-pending runs (post-mortem debugging).
- No flags in v1.

## Part 2 — schema-pointer contract line

Add to the shared "Invocation contract" bullet list in SKILL.md of all
13 pipeline skills (adr, brainstorm, code-review, discover-context,
discussion, implementation, multi-stage-plan, progress, retrospective,
shipping, specify, tdd, verify), immediately after the sentence
describing `output.schema`:

> Read the schema file at `output.schema` (resolved under
> `.ox-agent/`) before writing — `eval` flags and finding shapes are
> per-skill and only the schema is authoritative. Pre-flight with
> `ox-agent run validate <run-id>` before declaring the run complete.

Canonical sources `skills/<name>/SKILL.md` edited; materialized
`.ox-agent/skills/<name>/SKILL.md` regenerated via the asset flow
(`ox-agent skills update --yes` or init --repair --sync);
`.ox-agent/assets.lock` refreshed — ALL in the same PR.

Utility skills `clean-user-facing-text` and `remove-ai-marks` are NOT
modified (different contract shape, not pipeline skills).

## Tests

Harness (`internal/harness`, new or existing test file):
- `ValidateRunOutput` valid output → returns map, nil error.
- Schema-invalid output → error, and CRUCIALLY run status/file
  unchanged (still pending, no journal events appended).
- Artifact-path violation → error.
- Missing output.json → error.
- Missing run → error.
- Non-pending run (collected) → still validates the file on disk.
- collectLocked refactor regression: existing collect tests pass
  unchanged; add one test asserting validate-then-collect works
  (validate doesn't consume the run).

CLI (`internal/cli`):
- `run validate` on valid pending run → exit 0, `valid:` line.
- `run validate` on schema-invalid run → exit 1, `invalid:` + error.
- `run validate` unknown run-id → error.

## Docs

- `docs/architecture.md` + `docs/site/architecture.mdx`: work-loop
  section gains `run validate` line; packet paragraph may mention
  pre-flight.
- AGENTS.md toolkit blurb: check whether subcommand list needs
  `validate` — update only if it enumerates run subcommands.

## Non-goals

- No re-collect of failed runs (terminal failure invariant preserved).
- No `--validate-only` flag on collect; no `run schema` command; no
  schema embedding in packets.
- No semantic validation beyond collect's existing pre-outcome checks
  (spec coverage, next_action semantics stay collect-time).
- No changes to utility skills.
