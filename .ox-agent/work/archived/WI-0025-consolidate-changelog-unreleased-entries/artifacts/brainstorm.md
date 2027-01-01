# Brainstorm — WI-0025 CHANGELOG consolidation

## Problem
[Unreleased] carries five "CodeRabbit review hardening (OxL findings
round N)" entries (rounds 2-6, ~110 of ~175 lines). They are iterative
fixes to the same review cycle on #53 — each round supersedes details
of the last (e.g. round 5's lock protocol replaced round 2's mkdir
fallback). Read chronologically they are noise; cumulatively they
describe one body of hardening work.

## Options
- A. One consolidated entry — merge rounds 2-6 into a single
  "CodeRabbit review hardening" bullet covering cumulative behavior.
  Pros: shortest, matches how a reader consumes it. Cons: loses
  per-round granularity (acceptable — rounds are process, not product).
- B. Per-subsystem entries (Collect / clean_text.py / watermarks /
  docs+skills). Pros: scannable by area. Cons: rounds interleave
  subsystems; splitting re-synthesizes structure the author didn't
  intend; ~4 entries still long.
- C. Status quo. Rejected — the bloat is the problem statement.

## Decision
Option A. Single consolidated entry, ~25-35 lines, organized by
subsystem inside the prose (Collect journaling, clean_text in-place,
watermarks lifecycle, docs/skill-contract clarifications). Keep all
eight topical entries unchanged. No ADR needed — docs formatting,
no architectural decision.
