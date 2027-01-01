# Plan — run output pre-flight validation + schema pointer (WI-0022)

Spec: `artifacts/spec.md` · Decision: ADR-0006.

## Stage 1 — `harness.ValidateRunOutput` extraction (TDD)

`internal/harness/run.go`:

1. New exported `ValidateRunOutput(root, runID string) (map[string]any,
   error)`:
   - `LoadRun`; read `run.Dir/output.json`; `contract.ValidateFile`
     against `.ox-agent/skills/<trimmed-skill>/schemas/output.schema.json`
     on the RAW BYTES (preserves exact collect error strings); then
     `json.Unmarshal`; then `validateArtifactPaths(output["artifacts"])`.
   - Returns parsed map; zero mutation (no save/journal/lock/sweep).
2. `collectLocked` refactor: replace its inline read+validate+unmarshal
   block with a call to `ValidateRunOutput`, mapping errors onto the
   EXISTING failure paths:
   - schema-validation failure → `run.Status="failed"` +
     `journalFailureOnce` + `deferForJournaledOutcome` check (keep those
     in collectLocked — they need run state).
   - artifact-path failure → same failed path.
   - To preserve which error class fired (schema vs artifact-path vs
     missing file), `ValidateRunOutput` may return a typed/sentinel
     error or collectLocked can keep its own ordering — simplest:
     have ValidateRunOutput return `(output, schemaErr, artifactErr)`
     style or a small result struct; decide at implementation, tests
     pin behavior.
   - Missing output.json stays a plain error (not a failed run) —
     matches today.

Tests (red first), new `internal/harness/validate_test.go` or extend
run_test.go:
- valid → map + nil; invalid schema → error AND run stays pending AND
  no new journal events; artifact-path violation → error; missing
  output.json → error; unknown run → error; collected run validates
  on-disk file; validate-then-collect roundtrip.

## Stage 2 — `run validate` CLI

`internal/cli/run.go`: `newRunValidateCmd` under `run` —
`ox-agent run validate <run-id>`; calls `harness.ValidateRunOutput`;
prints `valid: <id> (<skill>)` / `invalid: <id>: <err>`; exit 0/1 via
returned error or cmd.SilenceUsage pattern per existing cmds.

CLI tests: valid pending run, invalid run, unknown id, collected run.

## Stage 3 — skill contract line (13 skills)

For each of adr, brainstorm, code-review, discover-context, discussion,
implementation, multi-stage-plan, progress, retrospective, shipping,
specify, tdd, verify:

- Edit canonical `skills/<name>/SKILL.md` — insert the pinned contract
  line after the `output.schema` sentence in Invocation contract.
- Regenerate `.ox-agent/skills/<name>/SKILL.md` via
  `./ox-agent skills update --yes` (or init --repair --sync); refresh
  `.ox-agent/assets.lock`.
- `.agents/skills/` mirror if integrate materializes it — check
  `integrate` output; update if present in repo.
- Exclude clean-user-facing-text, remove-ai-marks.

## Stage 4 — docs

- `docs/architecture.md` + `docs/site/architecture.mdx`: work-loop
  gains `run validate` line; note pre-flight in packet paragraph.
- AGENTS.md: update only if it enumerates run subcommands.

## Stage 5 — verify prep

- `go test ./... && go vet ./... && go build ./cmd/ox-agent`.
- Smoke: `run validate` against a real pending run on this repo.
- `scripts/check-assets.sh` (or CI equivalent) must pass — canonical +
  materialized + lock atomic.

## Covered changed paths (for collect artifacts)

internal/harness/run.go, internal/harness/validate_test.go (or
run_test.go), internal/cli/run.go, internal/cli tests,
skills/*/SKILL.md ×13, .ox-agent/skills/*/SKILL.md ×13,
.ox-agent/assets.lock, possibly .agents/skills mirrors,
docs/architecture.md, docs/site/architecture.mdx, AGENTS.md (maybe).
