---
covers:
  - internal/appctx/**
  - internal/cli/spec.go
  - internal/cli/cli_test.go
  - docs/cli.md
  - docs/site/cli.mdx
  - .ox-agent/context/specs/README.md
---

# Spec — WI-0030 spec-trail lifecycle

Direction: ADR-0008 (Option A from brainstorm.md). Amends the spec-trail
behavior established by `context/specs/` promotion — specs gain a
lifecycle so the trail can retire records without losing them.

## Intent

Promoted specs are append-only today: 15 specs and growing, every
packet lists all of them, and `covers:` enforcement applies forever.
Give a spec of record a lifecycle — `active` (default), `superseded`,
`retired` — carried in front matter, so retired specs leave packets
and coverage enforcement while staying on disk and in the journal.

## Contracts

### Front matter (`internal/appctx/frontmatter.go`)

`specFrontMatter` gains:

- `status` — string; absent means `active`. Valid values:
  `active`, `superseded`, `retired`.
- `superseded_by` — string; the successor's `context/specs/<slug>.md`
  rel path (same form journal `spec` keys and `normalizeSpecRef`
  output use). Required iff `status: superseded`; an issue when
  present on any other status.

New helpers alongside `parseCovers`/`coversInvalid`:

- `parseSpecLifecycle(data) (status, supersededBy string, ok bool)` —
  ok=false on invalid combinations (unknown status, superseded
  without `superseded_by`, `superseded_by` without `superseded`).
- `lifecycleIssue(data) string` — human-readable diagnostic for the
  issue, mirroring `coversInvalid`'s role.

Invalid lifecycle is **fail-open**: the spec is treated as `active`
for packets and coverage, and the issue is reported (packet-side via
stderr warning is acceptable; collect-side via the issues channel
`CoveredSpecs` already returns). A typo must never silently drop
coverage.

### Fresh spec listing (`internal/appctx/`)

New `SpecEntries(root) ([]IndexEntry, []string, error)` walks
`context/specs/` fresh — same file set `CoveredSpecs` sees today
(all non-dot files), parsing each file's front matter once for
status + covers. `IndexEntry` gains `Status` and `SupersededBy`
(`yaml:"..." json:"..." omitempty` — never populated by `Build`, so
`index.yaml` is unchanged). Returned entries carry `Path`
(`context/specs/<slug>.md`), `Kind: "spec"`, `Covers`, `Status`
(`active` when absent/invalid), `SupersededBy`.

`CoveredSpecs` is reimplemented on `SpecEntries`: it returns only
`active` specs, and appends a `lifecycleIssue` line per invalid file
beside the existing `coversInvalid` diagnostics. Signature and
semantics for callers (`internal/harness/specs.go`) are unchanged —
non-active specs simply stop producing coverage findings.

### Packet compile (`internal/appctx/packet.go`)

The `"spec"` kind branch stops using `Entries(root, "spec")` and uses
`SpecEntries` filtered to `Status == "active"`. Other kinds still use
`Entries`. `context.specs` therefore lists active specs only —
`README.md` (no front matter → active) stays, matching today.

### CLI (`internal/cli/spec.go`)

`ox-agent spec` gains three subcommands; `spec status` is unchanged
(it reports enforcement outcomes, a different axis).

- `ox-agent spec supersede <spec> --by <spec>` — sets
  `status: superseded`, `superseded_by: <successor>`; journals
  `spec.lifecycle` `{spec, from, to: "superseded", superseded_by}`.
  Warns (does not block) listing the old spec's `covers:` globs the
  successor does not re-declare.
- `ox-agent spec retire <spec>` — sets `status: retired`, clears
  `superseded_by`; journals `spec.lifecycle` `{spec, from, to:
  "retired"}`. Warns listing dropped `covers:` globs.
- `ox-agent spec activate <spec>` — sets `status: active`, clears
  `superseded_by`; journals `spec.lifecycle` `{spec, from, to:
  "active"}`. The clean undo for a mistaken transition.
- `ox-agent spec list` — audit view: every file under
  `context/specs/` with status, `superseded_by`, and covers count,
  read fresh from disk. Invalid lifecycle renders visibly.

`<spec>` arguments accept `context/specs/<slug>.md`,
`.ox-agent/context/specs/<slug>.md`, `<slug>`, or `<slug>.md`; they
normalize to the canonical `context/specs/<slug>.md` rel path and must
resolve to an existing regular file under `context/specs/`. The
`--by` successor must resolve the same way and must not be the spec
itself. Transitions are allowed from any state to any state (chains
like A→B, B→C are legal; `spec list` shows the chain).

Front-matter rewrite preserves the rest of the file byte-exact: only
the YAML block between the fences changes, unrelated keys keep their
order and comments (yaml.Node round-trip), body is untouched. Files
without front matter gain a minimal `---\nstatus: ...\n---\n` block
followed by the original content.

Lifecycle commands rebuild `context/index.yaml` via `appctx.Rebuild`
after writing, matching `promote`'s discipline, and journal through
`state.Append` with `Actor: "ox-agent"` and no `WorkItemID` (project-
level events; the field is `omitempty`). Journal failure after a
successful write is reported, not rolled back — same posture as
`spec.promoted`.

### Re-promote semantics

`context promote` is unchanged: it copies the work item's `spec.md`
verbatim. A spec.md carrying no lifecycle fields reactivates the spec
on re-promote — documented in `context/specs/README.md`, tested, and
deliberate (spec.md is the source of truth).

## Acceptance criteria

1. `parseSpecLifecycle`/`lifecycleIssue` cover: absent status →
   active; each valid status; superseded requiring `superseded_by`;
   `superseded_by` rejected on non-superseded; unknown status value.
2. `SpecEntries` returns every non-dot file under `context/specs/`
   with parsed status/covers; a file with invalid lifecycle reports
   an issue and reports `Status: "active"`.
3. `CoveredSpecs` excludes `superseded` and `retired` specs from
   coverage and emits an issue line for invalid lifecycle; existing
   coversInvalid diagnostics unchanged.
4. Packet `context.specs` contains only active specs; a superseded
   spec's path is absent, README.md still present.
5. `spec supersede` writes both front-matter fields, preserves body
   bytes and unrelated front-matter keys, journals `spec.lifecycle`,
   prints the uncovered-covers warning; `--by` missing/self/invalid
   errors cleanly.
6. `spec retire` and `spec activate` set/clear fields symmetrically
   and journal; `spec list` shows status, superseded_by, covers count
   for active, superseded, retired, and invalid files.
7. Re-promoting a work item whose spec.md lacks lifecycle fields over
   a superseded spec file yields an active spec (proves wholesale-copy
   reactivation).
8. `context/specs/README.md` documents the lifecycle fields, the
   commands, re-promote reactivation, and the fail-open rule.
   `docs/cli.md` and `docs/site/cli.mdx` document the new subcommands.
9. `go test ./...`, `go vet ./...`, `go build ./cmd/ox-agent` clean.

## Non-goals

- No lifecycle for standards, decisions, or discussions.
- No bulk lifecycle operations, no auto-supersede on promote.
- No `index.yaml` schema change (status is never stored there).
- No deletion or move of spec files — retired specs stay committed.
- `spec status` (enforcement outcomes) is untouched.
