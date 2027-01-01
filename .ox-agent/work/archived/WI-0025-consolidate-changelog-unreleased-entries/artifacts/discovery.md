# Discovery — WI-0025 CHANGELOG consolidation

## Scope
CHANGELOG.md [Unreleased] section (~lines 9-184): five near-identical
"CodeRabbit review hardening (OxL findings round N)" mega-entries
(rounds 2,3,4,5,6 — all citing #53) plus eight topical Fixed entries.

## Conventions found
- Header (lines 3-7): curated entries for notable work; patch releases
  auto-generate notes on merge to main.
- Entries are `- **Title** — prose` bullets, wrapped ~72 cols, PR ref `(#NN)`.
- Released sections ([0.1.7] etc.) are already concise — only
  [Unreleased] is bloated.

## Constraints
- Docs-only change; no code, no schema, no asset sync needed.
- Must not lose substantive content — consolidation condenses, not deletes.
- spec_impact: no promoted spec covers CHANGELOG.md (covers: globs are
  code/skill paths) — consulted: [].
