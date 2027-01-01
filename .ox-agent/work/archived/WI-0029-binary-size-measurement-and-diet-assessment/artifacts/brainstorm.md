# Brainstorm — WI-0029 binary size diet assessment

## Question
Does 11.2MiB release binary justify a size-diet work item?

## Options (from WI-0011 option F, re-measured)
- A. gzip-embed the 940K text assets (~3-4x → ~250K saving, costs a
  decompress step on the materialization path — the most
  reliability-critical code). Net binary win ~0.7MB of 11.2MB (6%).
- B. Dependency audit/swap (cobra→hand-rolled flags). cobra+pflag
  is likely ~1-1.5MB of the binary; hand-rolling a CLI this size is
  a multi-day refactor for ~10% size. Rejected.
- C. Build-tag trimming (CGO, platform-specific). Already minimal —
  deps are pure-Go except syscalls; nothing meaningful to trim.
- D. Document the measurement and close. 11.2MiB is unremarkable;
  every candidate costs more than it saves.

## Decision
Option D — report-only WI. Record the numbers in the WI artifact;
recommend a one-line note in docs/architecture.md only if the team
wants the figure durable. No code change, no PR.
