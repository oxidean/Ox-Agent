# Discovery — WI-0027 input wait fsnotify

## Current behavior
internal/input/input.go:702 Wait() polls Load(root,id) with
exponential backoff (5s→60s cap, Timeout overall). Each turn of an
async agent burns a sleep; answers sit unnoticed up to MaxInterval.

## Storage layout
Requests are single YAML files: .ox-agent/state/input/<id>.yaml
(input.go:78,194). Responses rewrite the file in place (respond path
uses per-request lock input-<id>.lock, input.go:117).

## Design inputs
- fsnotify NOT currently in go.mod — new dependency
  (github.com/fsnotify/fsnotify, the standard choice; small).
- Watch the DIRECTORY .ox-agent/state/input/ filtered to <id>.yaml —
  robust against atomic-replace writes; file-watch alone can miss
  rename-based updates.
- Keep polling as fallback: fsnotify.NewWatcher() error → existing
  backoff loop unchanged. Also keep a slow fallback tick even when
  watching (fs events can be dropped/coalesced).
- Wait signature/CLI unchanged — internal acceleration only.
- Respond writes under kernel lock; Wait only reads — no lock needed
  for the watch itself.
- spec_impact: check covers: globs for internal/input/** and go.mod.
