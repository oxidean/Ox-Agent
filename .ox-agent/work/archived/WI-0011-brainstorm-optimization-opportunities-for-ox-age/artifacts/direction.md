# Direction decision — WI-0011 optimization program

Human answer (IN-0004, by Jesse): **"All of the above if possible and
logical."** Feasibility pass below uses measured baselines taken
2026-12-21, not projections.

## Measured baseline

| Surface | Today | Growth driver |
|---|---|---|
| `events.ndjson` | 285 events, ~83KB | append-only, committed, forever |
| `runtime/runs/` | 8 dirs, 128KB | never pruned |
| `context/specs/` | 3 files (~9KB) | promote is append-mostly |
| Release binary (`-s -w`) | ~11.3MB (dev build 16.5MB) | static per release |

## Feasibility ranking

| Opt | Verdict | Rationale |
|---|---|---|
| B — runs retention | **Go** (WI-0012) | Real observed cost; needs `eval` compat check first |
| D-lite — cap `prior_outputs` | **Go** (WI-0012) | Small, reversible, attacks observed growth |
| C — repochange consolidation | **Go** (WI-0013) | Small win per call, called often; semantics care needed |
| A — journal materialized index | **Go** (WI-0014) | Feasible, medium effort; payoff deferred but direction is sound |
| H — CoveredSpecs front-matter | **Defer** | Noise at 3 specs; fold into E later |
| E — spec-trail lifecycle | **Defer** | Premature — only 3 spec files; revisit when trail >~15 |
| F — binary size diet | **Defer** | 11.3MB stripped is acceptable for Go+embed; gzip-embed adds risk to materialization for ~3x on 936K |
| G — input wait fsnotify | **Skip** | Lowest value; new dep + platform risk for a rarely-run command |

## Proposed work items

- **WI-0012** — packet/run-state hygiene: cap `prior_outputs` per skill in
  `appctx.Compile`; add retention sweep for terminal-WI run dirs after
  verifying `ox-agent eval` doesn't need them.
- **WI-0013** — repochange consolidation: evaluate `git status
  --porcelain=v2 --branch` or merged diff calls; preserve baseline-diff
  semantics from spec `repository-change-coverage-evidence`.
- **WI-0014** — journal materialized index: derived verified snapshot +
  tail-parse for `ReadEvents`, mirroring `state/snapshots/` prefix
  verification.

Deferred options (E, F, G, H) stay documented here and in
`artifacts/brainstorm.md`; they become WIs when their trigger conditions
hit (spec-trail size, binary-size regression, poll-latency complaints).
