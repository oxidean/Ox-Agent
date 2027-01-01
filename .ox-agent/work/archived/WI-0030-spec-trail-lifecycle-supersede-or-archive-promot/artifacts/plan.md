# Plan — WI-0030 spec-trail lifecycle

Direction: ADR-0008. Spec: artifacts/spec.md.

Stage 1 — tdd (red→green, internal/appctx first):

- frontmatter_test.go additions:
  - parseSpecLifecycle: absent status → active; each valid status;
    superseded requires superseded_by; superseded_by on active/retired
    → invalid; unknown status value → invalid.
  - lifecycleIssue returns a diagnostic string for each invalid combo.
- specs_test.go (new or appctx_test.go) additions:
  - SpecEntries returns all non-dot files with parsed status/covers;
    invalid lifecycle → issue + Status "active".
  - CoveredSpecs excludes superseded/retired specs' covers; emits
    lifecycleIssue lines; coversInvalid diagnostics unchanged.
- packet compile test: context.specs contains only active specs;
  README.md still present.

Stage 2 — implementation (internal/appctx):

- frontmatter.go: extend specFrontMatter {Status, SupersededBy};
  add parseSpecLifecycle + lifecycleIssue beside parseCovers/
  coversInvalid. Keep signatures/behavior of existing helpers.
- New specEntries walk (share with CoveredSpecs): walk
  context/specs/, specFileBytes per file, parse covers + lifecycle
  once; return []IndexEntry{Path, Kind:"spec", Covers, Status,
  SupersededBy} + []string issues. IndexEntry gains Status/
  SupersededBy omitempty fields — Build does NOT populate them.
- CoveredSpecs reimplemented on the shared walk: active-only +
  coversInvalid + lifecycleIssue diagnostics. Signature unchanged.
- packet.go: "spec" kind uses SpecEntries(active) instead of
  Entries(root,"spec"); other kinds unchanged.

Stage 3 — implementation (internal/cli/spec.go):

- specArg normalization helper: accept context/specs/<s>.md,
  .ox-agent/context/specs/<s>.md, <s>, <s>.md → canonical rel path;
  must exist as regular file under context/specs/.
- setSpecLifecycle(root, rel, status, supersededBy): rewrite
  front-matter block only — yaml.Node round-trip preserves key
  order/comments; files without front matter gain a minimal block;
  body bytes untouched. Rebuild index via appctx.Rebuild; journal
  spec.lifecycle {spec, from, to, superseded_by?}.
- Subcommands: supersede (--by required, successor must resolve and
  != self; warn uncovered covers), retire (warn dropped covers),
  activate, list (path/status/superseded_by/covers count; invalid
  lifecycle visible).
- Covers-gap warning: parse old + successor covers, list old globs
  not literally re-declared by successor (string-set diff — glob
  equivalence is out of scope, warn-only).

Stage 4 — docs:

- context/specs/README.md: lifecycle section (fields, commands,
  re-promote reactivation, fail-open rule, spec list audit view).
- docs/cli.md + docs/site/cli.mdx: spec supersede|retire|activate|
  list entries.

Stage 5 — verify: go test ./... (harness suite ~77s), vet, build,
GOOS=windows cross-build for cli changes. Manual smoke: supersede a
throwaway spec in a temp .ox-agent project or this repo's specs dir
on a scratch file, then restore.

Risks:
- yaml.Node round-trip edge cases (comments, anchors) — tests cover
  common shapes; fallback is acceptable since front matter is
  machine-managed.
- specFileBytes window: lifecycle fields sit in the same front
  matter as covers — no read-path change needed.
- spec list vs spec status naming — documented distinction.
