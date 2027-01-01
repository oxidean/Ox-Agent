# Spec — WI-0027 input wait fsnotify

## Intent
`ox-agent input wait` returns promptly when the watched request is
answered instead of sleeping up to MaxInterval between polls.

## Acceptance criteria
1. `Wait` uses fsnotify to watch `.ox-agent/state/input/` for
   writes to `<id>.yaml`; a matching event triggers an immediate
   `Load` + status check.
2. A slow fallback poll (existing backoff, capped) still runs so a
   dropped/coalesced fs event or watcher-setup failure cannot strand
   the waiter — behavior degrades to today's polling, never worse.
3. `Wait` signature, CLI flags, ErrWaitTimeout semantics, and
   ctx-cancellation behavior are unchanged.
4. `go.mod` gains `github.com/fsnotify/fsnotify` (pinned, released
   >7 days); `go mod tidy` clean; builds on linux/windows/darwin.
5. Tests: a Wait that observes a respond() completes well under the
   old worst-case gap; watcher-failure path falls back to polling.

## Non-goals
- No changes to request file format, respond path, or locking.
- No watching of other state dirs; no daemon mode.
- No reduction of the fallback interval below current defaults.
