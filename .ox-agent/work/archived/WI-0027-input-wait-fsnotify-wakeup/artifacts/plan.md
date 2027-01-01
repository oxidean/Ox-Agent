# Plan — WI-0027

Stage 1 — tdd (red):
- TestWaitWakesOnRespond: file request, start Wait in goroutine with
  generous Timeout, respond after ~100ms, assert Wait returns in
  <5s (vs up-to-60s poll gap). Red pre-fsnotify only if we can force
  a long gap — set WaitOptions.MaxInterval high to make the gap
  observable.
- TestWaitFallsBackWhenWatcherFails: hard to force fsnotify failure
  portably — cover by pointing watch at removed dir if feasible, or
  rely on code-path review + existing poll tests.

Stage 2 — implementation:
- go get github.com/fsnotify/fsnotify@<pinned>
- Wait(): try fsnotify.NewWatcher on dir(root); watch dir; loop
  select{fs event for <id>.yaml → Load+check; fallback ticker
  (existing backoff); ctx.Done; deadline}. On watcher error →
  existing pure-backoff loop verbatim.
- Keep Load/status/timeout logic identical.

Stage 3 — verify: go test ./internal/input -count=5, build all
platforms (GOOS=windows/darwin go build), vet.
