# Brainstorm — WI-0027 input wait fsnotify

## Problem
Wait() sleeps up to 60s between polls; a human answer waits unnoticed.
Async agents burn turn budget on sleeps.

## Options
- A. fsnotify dir-watch + fallback poll. Watch
  .ox-agent/state/input/ for <id>.yaml writes; on event reload and
  re-check status; keep a slow (e.g. 30-60s) fallback tick for
  dropped/coalesced events and watcher setup failure. New dep:
  github.com/fsnotify/fsnotify (~small, pure Go + syscall).
- B. Poll faster (e.g. 1s fixed). No new dep but multiplies Load()
  calls 60x — wasteful, still latency.
- C. inotify/fsnotify hand-rolled via syscall. Rejected —
  platform-specific code for what a maintained dep already solves.
- D. Long-poll via a daemon/lock file. Rejected — ox-agent is a
  library+CLI, no resident daemon exists to hold state.

## Decision
Option A. Wait keeps its signature; internally it tries
fsnotify.Watcher on the request dir, falls back to pure backoff on
any watcher error. Fallback tick stays so a missed event can't
strand a waiter. No ADR — additive internal acceleration, no
contract change.
