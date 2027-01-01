# Brainstorm — WI-0028 CoveredSpecs front-matter window

## Problem
CoveredSpecs reads each spec file fully (os.ReadFile) to extract a
few hundred bytes of front matter. 14 specs = 84KB per collect;
linear growth forever.

## Options
- A. Bounded head-read: read first 8KB; if the closing fence isn't
  in the window, fall back to full read. Simple, correct, ~zero
  semantic risk. Pathological >8KB front matter still works.
- B. Line-scan until closing fence with cap. More code, marginally
  less IO, same outcome.
- C. Cache by (path, mtime, size). Adds invalidation state for a
  read that costs microseconds at current scale — over-engineered.
- D. Status quo. Rejected — the backlog item exists because growth
  is unbounded.

## Decision
Option A — smallest correct change. parseCovers/frontMatterBlock
signatures stay; CoveredSpecs swaps ReadFile for a bounded reader
that returns the head bytes (full read on fence-not-found). No ADR.
