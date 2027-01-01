# Binary size report — WI-0029

## Measurements (linux/amd64, this build)
| Build | Size |
|---|---|
| dev (`go build`) | 17,105,287 B (16.3 MiB) |
| release (`-ldflags "-s -w"`) | 11,739,401 B (11.2 MiB) |
| embedded assets (`internal/assets/embedded/`) | 940K |

Dependency inventory (go.mod): cobra+pflag, santhosh-tekuri/jsonschema/v6,
fsnotify v1.10.1, yaml.v3, x/mod, x/sys (+mousetrap, x/text indirect).
All small, mainstream, pure-Go except syscall shims.

## Candidate verdicts (WI-0011 option F, re-measured)
- **gzip-embed assets**: ~940K text compresses ~3-4x → saves ~0.7MB
  (~6% of release). Costs a decompress step on the materialization
  path — the most reliability-critical code in the repo. NOT worth it.
- **Dependency swap (cobra→hand-rolled)**: cobra+pflag is est. ~1-1.5MB;
  hand-rolling flag/command parsing for a CLI this size is days of
  work and regression surface for ~10% size. NOT worth it.
- **Build-tag trimming**: deps already minimal; CGO already off by
  default for pure-Go builds; nothing meaningful to trim. N/A.
- **Status quo**: 11.2MiB stripped is unremarkable for a Go CLI with
  embedded assets (kubectl ~50MB, hugo ~20MB, ox-agent's peers similar).

## Recommendation
DO NOT ACT. Record the figure; revisit only if the binary crosses
~20MB stripped or a dependency adds >2MB. fsnotify's +0.4MB is the
largest recent addition and bought real UX (instant input-wait wakeup).
