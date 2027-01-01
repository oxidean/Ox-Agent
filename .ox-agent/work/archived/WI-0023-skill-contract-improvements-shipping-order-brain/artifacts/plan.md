# Plan: skill contract improvements (WI-0023)

Single-stage implementation — three SKILL.md edits plus the standard
asset resync. No code, no staging complexity.

## Steps

1. Edit `skills/shipping/SKILL.md` — insert "Ship ordering" section
   between "Spec reconciliation" and "Operating rules" (text per
   spec.md Edit 1).
2. Edit `skills/brainstorm/SKILL.md` — extend "Produces" bullet with
   the `ox-agent start "<title>"` line requirement (spec.md Edit 2).
3. Edit `skills/retrospective/SKILL.md` — extend "Produces" bullet
   with the learnings conventions (spec.md Edit 3).
4. `./scripts/sync-assets.sh` — regenerate `internal/assets/embedded/`.
5. `go build -o ox-agent ./cmd/ox-agent && ./ox-agent skills update --yes`
   — materialize `.ox-agent/skills/` + refresh `assets.lock`.
6. Verify: `scripts/check-assets.sh`, `go test ./...`, `go vet ./...`,
   `go build ./cmd/ox-agent`; spot-check one materialized SKILL.md
   carries the new text.
7. Declare full covered-path set in collect artifacts (canonical +
   embedded + materialized SKILL.md ×3 skills, assets.lock, plan/spec/
   brainstorm/ADR artifacts).

## Risks

- None structural — text-only edits to three files. Only risk is
  drift between canonical and materialized copies, covered by
  check-assets + same-PR convention.
