# Plan — WI-0028

Stage 1 — tdd (red→green in one):
- Test: spec file with covers in front matter resolves via window;
  spec file with >8KB padding BEFORE the closing fence still resolves
  via fallback (covers declared late in a huge front matter).
- Existing frontmatter/index tests must stay green.

Stage 2 — implementation:
- internal/appctx/index.go CoveredSpecs: replace os.ReadFile with
  readFrontMatterWindow(path) — read up to 8KB; if the bytes contain
  a closing `---`/`...` fence line after the opener, use them;
  else os.ReadFile full. Hand the resulting []byte to the existing
  parseCovers/coversInvalid unchanged.
- Keep it a small helper next to CoveredSpecs.

Stage 3 — verify: go test ./internal/appctx ./internal/harness -count=3,
build, vet.
