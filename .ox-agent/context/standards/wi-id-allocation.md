# Work-item ID allocation — known limitation and operating convention

## The limitation

`ox-agent start` allocates `WI-NNNN` by scanning directory names under
`.ox-agent/work/{active,archived}/` in the working tree and taking
highest+1 (`nextWorkItemNumber` in `internal/state/workitem.go`). Work
-item directories only reach `main` through state-PR merges — an
in-flight or just-archived WI whose dirs exist solely on an unmerged
`chore/wi-*-state` branch is invisible to the scan, so a later `start`
can reuse its number.

Observed twice in this repo's optimization program: WI-0024 and WI-0025
were each allocated while the same-numbered archived WI's state PR was
still unmerged, forcing manual title/dir disambiguation.

The kernel lock (`work-allocate.lock`) only serializes concurrent
processes on one tree — it cannot see other branches or clones. A real
fix means allocating from durable state (the event journal or a
committed registry) rather than the working tree; that is deliberately
out of scope until collisions become frequent enough to justify it.

## Operating convention

- **Never run `ox-agent start` while a `chore/wi-*-state` PR is
  unmerged.** Merge it, `git pull` main, then start — the scan then
  sees every committed WI dir.
- **After any state-PR merge, pull before starting work** — same
  reason: the allocator reads the working tree, not remote refs.
- **On a suspected collision** (two WIs sharing a number across
  branches), do not rename retroactively — journal events and spec
  paths already reference the ID. Disambiguate in the title/dir slug
  and note it in the WI's artifacts instead.
- Multi-clone or multi-agent setups raise the same risk across
  machines; the convention above is the only guard until allocation
  moves off the working tree.
