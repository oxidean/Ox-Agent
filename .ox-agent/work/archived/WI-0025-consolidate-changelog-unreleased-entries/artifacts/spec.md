# Spec — WI-0025 CHANGELOG consolidation

## Intent
Collapse the five "CodeRabbit review hardening (OxL findings round N)"
entries in CHANGELOG.md [Unreleased] into one consolidated entry;
leave the eight topical Fixed entries and all released sections
untouched.

## Acceptance criteria
1. [Unreleased] contains exactly one entry whose title begins
   "CodeRabbit review hardening".
2. The consolidated entry preserves the cumulative substance of
   rounds 2-6: Collect journaling/reconciliation hardening,
   clean_text.py --in-place inode-bound backup/rewrite, watermarks
   lease/lifecycle locking, and docs/skill-contract clarifications —
   organized by subsystem, ~25-40 lines, ending with (#53).
3. No content is lost that isn't superseded by a later round (e.g.
   round 5's kernel-lock protocol is the final word on locking).
4. Topical entries (asset modes, lock race, backup fallback mode,
   symlinked input, watermarks teardown, kind semantics,
   verdict coupling, packet paths) and all released sections are
   byte-identical.
5. File stays markdown-clean: consistent bullet/indent style,
   ~72-col wrapping matching surrounding entries.

## Non-goals
- No reformatting of released sections.
- No new entries for work not already listed.
- No code changes.
