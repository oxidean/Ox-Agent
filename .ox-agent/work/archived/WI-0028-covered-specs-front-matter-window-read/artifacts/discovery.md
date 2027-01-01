# Discovery — WI-0028 CoveredSpecs front-matter window

## Current behavior
appctx.CoveredSpecs (internal/appctx/index.go:241) walks
context/specs/*.md and os.ReadFile's each ENTIRE file, then
parseCovers extracts only the front-matter block. 14 specs = 84KB,
~1155 lines read+parsed per collect; grows linearly forever.

## Design
- Read only until the front-matter fence closes: buffered read of the
  file head, stop at the `---`/`...` closing line (or EOF). Front
  matter is always at the top; anything past the close is body.
- Must preserve exact semantics: BOM handling, `---\r\n`, unclosed
  fence → no covers, `coversInvalid` diagnostics on malformed blocks.
- Safest shape: read first N bytes (e.g. 8KB) — if the closing fence
  isn't in the window, fall back to full read (front matter >8KB is
  pathological but correctness first). Or line-scan until close with
  a sane cap.
- Callers: specs.go collect path (per collect) — the hot path.
- spec_impact: internal/appctx covered by which specs? check covers.
