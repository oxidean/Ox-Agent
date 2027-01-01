# Spec — WI-0028 CoveredSpecs front-matter window

## Intent
CoveredSpecs must not read entire spec files when only front matter
is needed; bound the read to the front-matter window with a
full-read fallback for pathological cases.

## Acceptance criteria
1. CoveredSpecs reads at most a bounded head window per spec file
   (e.g. 8KB) when the front-matter fence closes inside it.
2. If the closing fence is not found in the window, the file is
   read fully — semantics identical to today in all cases.
3. parseCovers/coversInvalid/frontMatterBlock signatures and
   behavior unchanged; BOM, CRLF, unclosed-fence, and malformed
   covers diagnostics all preserved.
4. Existing CoveredSpecs/frontmatter tests pass; a new test proves
   a spec whose covers live beyond the head window still resolves
   (fallback path) and that normal specs resolve from the window.

## Non-goals
- No caching, no index changes, no caller changes.
- No changes to matchSpecGlob or spec_impact evaluation.
