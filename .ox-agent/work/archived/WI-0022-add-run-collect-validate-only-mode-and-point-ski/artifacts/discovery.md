# Discovery — run collect validate-only + skill schema pointer (WI-0022)

## Problem statement

Two related gaps around output-schema friction, both observed:

1. **Schema validation burns runs.** `collectLocked`
   (internal/harness/run.go:440+) validates `output.json` against the
   skill's `schemas/output.schema.json` at line ~466; on failure the run
   is marked `failed` — "a failed run is never collected again" — and
   `skill.failed` is journaled. The operator must fix output.json AND
   re-dispatch (or hand-edit). WI-0020's code-review run burned this way
   (wrong `eval` flag names + findings shape); WI-0021's tdd collect
   needed a full redispatch after an underreported-artifacts park.
   There is no way to check an output.json against the schema WITHOUT
   applying the outcome.

2. **Agents can't see the schema contract cheaply.** The packet's
   `output.schema` field is a path string
   (`skills/<name>/schemas/output.schema.json`, set in
   internal/appctx/packet.go:121). The SKILL.md invocation contract says
   the packet "declares ... the schema it must satisfy" but never says
   to READ the file — and per-skill `eval` flags / findings shapes differ
   (code-review wants `{severity,message,citation}` objects and its own
   eval enum; other skills want booleans like `evidence_based`). The
   only discovery mechanism today is burning a run.

## Evidence

- `internal/harness/run.go:464-489` — schema validation → `run.Status =
  "failed"` + `journalFailureOnce`; failed runs are terminal
  (`collectLocked` rejects non-pending at line ~448).
- `internal/harness/run.go:494` — `validateArtifactPaths` is a second
  validation layer after schema; a validate-only mode should cover both.
- `internal/appctx/packet.go:121` — `output.schema` is
  `skills/<skill>/schemas/output.schema.json` (project-relative under
  `.ox-agent/`); the file exists on disk for every materialized skill.
- `.ox-agent/skills/*/SKILL.md` — all 13 core skills share an identical
  "Invocation contract" boilerplate (~30 lines) that mentions
  `output.schema` but not "read it first"; each skill's `## Evaluation`
  section names its bespoke eval flags in prose only.
- `internal/cli/run.go` — `newRunCollectCmd` is the only collect entry;
  adding a `--validate-only` flag is a small surface change.
- Canonical skill sources live in `skills/<name>/SKILL.md` (repo root);
  `.ox-agent/skills/` is materialized — edits go through the asset flow
  (`ox-agent skills update` / init --repair --sync) and MUST ride the
  same PR as any canonical change (check-assets leg-3, learned in
  WI-0020).

## Options considered

- **A. `run collect --validate-only` flag.** Reuses the collect path;
  stops after schema + artifact-path validation and reports pass/fail
  without journaling or applying. Needs care: must not mark the run
  failed, must not journal, must not touch spec_seen. Implementation:
  extract the validation block or add an early return in
  `collectLocked` — but collectLocked runs under the work-item lock;
  a validate-only could skip the lock entirely (read-only).
- **B. Separate `run validate <run-id>` subcommand.** Cleaner semantics
  (validate is not collect), shares a `ValidateOutput(root, run)` helper
  with collect. Slightly more CLI surface.
- **C. Embed the output schema JSON in packet.json.** Removes the file
  read entirely; packets get bigger; schema stays the single source —
  but agents still must be told to look at `output.schema`. Higher
  cost, marginal benefit over A+B.
- **D. SKILL.md contract line only.** "Read `output.schema` before
  writing output.json — eval flags and finding shapes are per-skill."
  Zero code; canonical skills + resync. Independent of A/B — bundle.
- **E. `ox-agent run schema <wi>` print command.** Debugging aid;
  lowest value since the path is already in the packet and skills/ is
  readable. Defer.

## Constraints / conventions

- `collectLocked` semantics are delicate (#53 replay/durability contract)
  — validate-only must be strictly read-only: no run.save, no journal,
  no item.Save, no spec_seen mutation, no sweep trigger.
- Failed runs are terminal by design; validate-only exists precisely to
  avoid reaching that state on a fixable mistake.
- Skill edits are canonical-asset changes: `skills/<name>/SKILL.md` +
  materialized `.ox-agent/skills/` sync + `assets.lock` in ONE PR.
- Go changes need `go test ./... && go vet ./... && go build
  ./cmd/ox-agent`; TDD per stage contract.
