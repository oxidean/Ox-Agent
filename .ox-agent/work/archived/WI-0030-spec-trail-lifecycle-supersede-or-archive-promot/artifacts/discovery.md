# Discovery — WI-0030 spec-trail lifecycle

## Trigger

WI-0011 brainstorm Option E, deferred "premature — only 3 spec files;
revisit when trail >~15". The trail is now at the threshold: 15 promoted
specs plus `README.md` in `.ox-agent/context/specs/`.

## Current mechanics (as built)

- **Promotion** (`internal/appctx/promote.go`): `ox-agent context promote
  <wi>` copies `work/<wi>/artifacts/spec.md` to
  `context/specs/<slug>.md`, journals `spec.promoting` → `spec.promoted` /
  `spec.updated`, rebuilds `context/index.yaml` under `promote.lock` +
  the shared index lock. Re-promote overwrites the file wholesale —
  whatever front matter the work item's spec.md carries is what lands.
- **Packet compile** (`internal/appctx/packet.go:135-151`):
  `Entries(root, "spec")` reads `index.yaml` and lists every spec path
  under `packet.Context.Specs` — all 16 files today, including
  `README.md` (kindOf classifies anything under `context/specs/` as
  `spec`). No filtering exists.
- **Coverage enforcement** (`internal/harness/specs.go:137` →
  `appctx.CoveredSpecs`): walks `context/specs/` fresh on every collect
  (deliberately bypasses the index — it can be stale), reads a bounded
  8KB head window via `specFileBytes` (WI-0028), parses `covers:` via
  `parseCovers`/`frontMatterBlock` (`internal/appctx/frontmatter.go`).
  Specs without covers are skipped; invalid covers produce an issue line.
- **Front matter** (`internal/appctx/frontmatter.go`):
  `specFrontMatter` decodes only `covers`. `status:`/`superseded_by:`
  fields do not exist.
- **`spec status` CLI** (`internal/cli/spec.go`): reports *enforcement*
  outcomes per work item (spec.checked/drift events, pending decisions).
  The name is taken — lifecycle commands need distinct naming
  (`supersede`, `retire`, `list`?) or a different grouping.
- **Audit/journal**: `state.Append` events; `promotionState` derives spec
  ownership from `spec.promoting/promoted/updated`. No spec-lifecycle
  event types exist.
- **Policy**: `policy.yaml specs.enforcement: strict` — drift parks
  outcomes behind durable input decisions.

## Gaps Option E must close

1. No way to mark a spec superseded/retired — the trail only grows and
   every packet pays for all of it (couples to the token-growth concern
   behind Option D).
2. No lifecycle event types — supersession must be journaled like
   promotion for audit.
3. Superseded specs must stay visible to audit (`spec status`-adjacent
   listing) while leaving packets and coverage enforcement.
4. Re-promote hazard: `promote` copies spec.md wholesale; a lifecycle
   field written only into the promoted file is lost on re-promote.
   Either promote preserves/merges it, or spec.md is declared the source
   of truth (re-promote = reactivate).
5. Successor spec should inherit/declare the `covers:` globs the retired
   spec enforced — otherwise coverage silently drops.

## Constraints / conventions to honor

- `.ox-agent/` append-only event semantics; lifecycle = journaled
  transition, never file deletion (specs of record are the contract).
- Index staleness precedent: `CoveredSpecs` reads fresh because
  `index.yaml` only refreshes on `context index`. Any packet-side filter
  needs the same freshness guarantee or a command that rebuilds the
  index atomically.
- `specFileBytes` head-window read bounds front-matter parsing — new
  fields ride the same window for free.
- README.md is itself indexed as a spec and handed to packets; a
  lifecycle design should say whether non-spec docs in the dir are
  exempt (status field defaults active → README stays, fine).
- AGENTS.md materialized-assets rule: changes to skills/schemas are
  asset edits, not in-place — but `internal/` code and
  `.ox-agent/context/*` are ordinary repo files.

## Open questions for brainstorm

- Status vocabulary: `active|superseded|retired`? `superseded_by:`
  required for superseded, forbidden/ignored otherwise?
- Mechanism: front-matter field (travels with file, git-visible) vs
  journal-only vs move to `context/specs/archived/` subdir.
- Packet filtering: extend `IndexEntry` with status (index-driven,
  needs rebuild discipline) vs fresh walk like `CoveredSpecs`.
- Command shape and naming given `spec status` is taken.
- Does superseding require the successor to already be promoted?
- Should `spec supersede` warn when the old spec's `covers:` aren't
  re-declared by the successor?
