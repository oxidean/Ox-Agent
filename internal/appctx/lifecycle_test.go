package appctx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oxidean/Ox-Agent/internal/state"
)

// writeSpecFile drops a spec file under context/specs for lifecycle tests.
func writeSpecFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, ".ox-agent", "context", "specs", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseSpecLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name       string
		data       string
		wantStatus string
		wantBy     string
		wantOK     bool
		wantIssue  bool
	}{
		{"no front matter", "# spec\n", specStatusActive, "", true, false},
		{"covers only", "---\ncovers:\n  - a/**\n---\n", specStatusActive, "", true, false},
		{"explicit active", "---\nstatus: active\n---\n", specStatusActive, "", true, false},
		{"superseded", "---\nstatus: superseded\nsuperseded_by: context/specs/b.md\n---\n", specStatusSuperseded, "context/specs/b.md", true, false},
		{"retired", "---\nstatus: retired\n---\n", specStatusRetired, "", true, false},
		{"superseded missing by", "---\nstatus: superseded\n---\n", "", "", false, true},
		{"superseded empty by", "---\nstatus: superseded\nsuperseded_by: ''\n---\n", "", "", false, true},
		{"by without superseded", "---\nstatus: active\nsuperseded_by: context/specs/b.md\n---\n", "", "", false, true},
		{"by on retired", "---\nstatus: retired\nsuperseded_by: context/specs/b.md\n---\n", "", "", false, true},
		{"by without status", "---\nsuperseded_by: context/specs/b.md\n---\n", "", "", false, true},
		{"unknown status", "---\nstatus: archived\n---\n", "", "", false, true},
		{"non-string status", "---\nstatus: 123\n---\n", "", "", false, true},
		{"empty status", "---\nstatus: ''\n---\n", "", "", false, true},
		{"unclosed fence", "---\nstatus: retired\n", specStatusActive, "", true, false},
		{"malformed yaml", "---\nstatus: [unclosed\n---\n", specStatusActive, "", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, by, ok := parseSpecLifecycle([]byte(tc.data))
			if ok != tc.wantOK {
				t.Fatalf("parseSpecLifecycle ok = %v, want %v", ok, tc.wantOK)
			}
			if status != tc.wantStatus || by != tc.wantBy {
				t.Fatalf("parseSpecLifecycle = %q %q, want %q %q", status, by, tc.wantStatus, tc.wantBy)
			}
			issue := lifecycleIssue([]byte(tc.data))
			if (issue != "") != tc.wantIssue {
				t.Fatalf("lifecycleIssue = %q, wantIssue %v", issue, tc.wantIssue)
			}
		})
	}
}

// TestSpecLifecycleDoesNotBreakCovers proves a non-string status cannot
// break covers decoding — lifecycle parses from a generic map while
// parseCovers keeps its own struct.
func TestSpecLifecycleDoesNotBreakCovers(t *testing.T) {
	data := []byte("---\nstatus: 123\ncovers:\n  - a/**\n---\n")
	if got := parseCovers(data); len(got) != 1 || got[0] != "a/**" {
		t.Fatalf("parseCovers = %v, want [a/**]", got)
	}
	if _, _, ok := parseSpecLifecycle(data); ok {
		t.Fatal("parseSpecLifecycle ok = true for non-string status")
	}
}

func TestSpecEntriesLifecycle(t *testing.T) {
	root := initProject(t)
	writeSpecFile(t, root, "active.md", "---\ncovers:\n  - a/**\n---\n# a\n")
	writeSpecFile(t, root, "old.md", "---\nstatus: superseded\nsuperseded_by: context/specs/new.md\ncovers:\n  - b/**\n---\n# old\n")
	writeSpecFile(t, root, "dead.md", "---\nstatus: retired\ncovers:\n  - c/**\n---\n# dead\n")
	writeSpecFile(t, root, "bad.md", "---\nstatus: bogus\n---\n# bad\n")

	entries, issues, err := SpecEntries(root)
	if err != nil {
		t.Fatalf("SpecEntries() error = %v", err)
	}
	byPath := map[string]IndexEntry{}
	for _, e := range entries {
		byPath[e.Path] = e
	}
	if e := byPath["context/specs/active.md"]; e.Status != specStatusActive {
		t.Fatalf("active.md status = %q", e.Status)
	}
	if e := byPath["context/specs/old.md"]; e.Status != specStatusSuperseded || e.SupersededBy != "context/specs/new.md" {
		t.Fatalf("old.md = %+v", e)
	}
	if e := byPath["context/specs/dead.md"]; e.Status != specStatusRetired {
		t.Fatalf("dead.md status = %q", e.Status)
	}
	if e := byPath["context/specs/bad.md"]; e.Status != specStatusActive || !e.LifecycleInvalid {
		t.Fatalf("bad.md = %+v, want active+invalid", e)
	}
	if len(issues) != 1 || !strings.Contains(issues[0], "context/specs/bad.md") {
		t.Fatalf("issues = %v", issues)
	}
}

// TestCoveredSpecsExcludesNonActive proves superseded and retired specs
// stop governing coverage while invalid lifecycle still counts as
// active (fail-open).
func TestCoveredSpecsExcludesNonActive(t *testing.T) {
	root := initProject(t)
	writeSpecFile(t, root, "active.md", "---\ncovers:\n  - a/**\n---\n# a\n")
	writeSpecFile(t, root, "old.md", "---\nstatus: superseded\nsuperseded_by: context/specs/active.md\ncovers:\n  - b/**\n---\n# old\n")
	writeSpecFile(t, root, "dead.md", "---\nstatus: retired\ncovers:\n  - c/**\n---\n# dead\n")
	writeSpecFile(t, root, "bad.md", "---\nstatus: bogus\ncovers:\n  - d/**\n---\n# bad\n")

	specs, issues, err := CoveredSpecs(root)
	if err != nil {
		t.Fatalf("CoveredSpecs() error = %v", err)
	}
	got := map[string]bool{}
	for _, s := range specs {
		got[s.Path] = true
	}
	if !got["context/specs/active.md"] || !got["context/specs/bad.md"] {
		t.Fatalf("CoveredSpecs = %v, want active+invalid(bad) only", got)
	}
	if got["context/specs/old.md"] || got["context/specs/dead.md"] {
		t.Fatal("non-active spec still governs coverage")
	}
	if len(issues) != 1 {
		t.Fatalf("issues = %v", issues)
	}
}

// TestCompileExcludesNonActiveSpecs proves packet context.specs lists
// active specs only.
func TestCompileExcludesNonActiveSpecs(t *testing.T) {
	root := initProject(t)
	writeSpecFile(t, root, "old.md", "---\nstatus: superseded\nsuperseded_by: context/specs/README.md\n---\n# old\n")
	writeSpecFile(t, root, "dead.md", "---\nstatus: retired\n---\n# dead\n")
	item, err := state.Start(root, "spec consumer")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	packet, err := Compile(root, item, "specify", "specification", 0, "")
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	for _, s := range packet.Context.Specs {
		if strings.HasSuffix(s, "old.md") || strings.HasSuffix(s, "dead.md") {
			t.Fatalf("non-active spec in packet: %v", packet.Context.Specs)
		}
	}
	found := false
	for _, s := range packet.Context.Specs {
		if s == "context/specs/README.md" {
			found = true
		}
	}
	if !found {
		t.Fatal("README.md missing from packet specs")
	}
}

func TestSetSpecLifecycleSupersede(t *testing.T) {
	root := initProject(t)
	body := "# Old Spec\n\nBody stays.\n"
	writeSpecFile(t, root, "old.md", "---\n# a comment\ncovers:\n  - a/**\n  - shared/**\n---\n"+body)
	writeSpecFile(t, root, "new.md", "---\ncovers:\n  - shared/**\n  - b/**\n---\n# New\n")

	from, uncovered, err := SetSpecLifecycle(root, "context/specs/old.md", "superseded", "context/specs/new.md")
	if err != nil {
		t.Fatalf("SetSpecLifecycle() error = %v", err)
	}
	if from != specStatusActive {
		t.Fatalf("from = %q", from)
	}
	if len(uncovered) != 1 || uncovered[0] != "a/**" {
		t.Fatalf("uncovered = %v, want [a/**]", uncovered)
	}
	data, err := os.ReadFile(filepath.Join(root, ".ox-agent", "context", "specs", "old.md"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if !strings.Contains(got, "status: superseded") || !strings.Contains(got, "superseded_by: context/specs/new.md") {
		t.Fatalf("front matter missing lifecycle fields:\n%s", got)
	}
	if !strings.Contains(got, "covers:") || !strings.Contains(got, "- a/**") {
		t.Fatalf("covers lost in rewrite:\n%s", got)
	}
	if !strings.HasSuffix(got, body) {
		t.Fatalf("body not preserved:\n%s", got)
	}
	if !strings.Contains(got, "# a comment") {
		t.Fatalf("comment lost in rewrite:\n%s", got)
	}
	entries, _, err := SpecEntries(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Path == "context/specs/old.md" && e.Status != specStatusSuperseded {
			t.Fatalf("old.md status after supersede = %q", e.Status)
		}
	}
	events, err := state.ReadEvents(root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range events {
		if e.Type == "spec.lifecycle" && e.Data["spec"] == "context/specs/old.md" && e.Data["to"] == "superseded" {
			found = true
		}
	}
	if !found {
		t.Fatal("spec.lifecycle event not journaled")
	}
}

func TestSetSpecLifecycleRetireActivate(t *testing.T) {
	root := initProject(t)
	writeSpecFile(t, root, "dead.md", "---\ncovers:\n  - a/**\n---\n# dead\n")

	from, uncovered, err := SetSpecLifecycle(root, "context/specs/dead.md", "retired", "")
	if err != nil {
		t.Fatalf("retire error = %v", err)
	}
	if from != specStatusActive || len(uncovered) != 1 {
		t.Fatalf("retire = from %q uncovered %v", from, uncovered)
	}
	data, _ := os.ReadFile(filepath.Join(root, ".ox-agent", "context", "specs", "dead.md"))
	if !strings.Contains(string(data), "status: retired") || strings.Contains(string(data), "superseded_by") {
		t.Fatalf("retired front matter wrong:\n%s", data)
	}

	from, uncovered, err = SetSpecLifecycle(root, "context/specs/dead.md", "active", "")
	if err != nil {
		t.Fatalf("activate error = %v", err)
	}
	if from != specStatusRetired || len(uncovered) != 0 {
		t.Fatalf("activate = from %q uncovered %v", from, uncovered)
	}
	data, _ = os.ReadFile(filepath.Join(root, ".ox-agent", "context", "specs", "dead.md"))
	if !strings.Contains(string(data), "status: active") || strings.Contains(string(data), "superseded_by") {
		t.Fatalf("activated front matter wrong:\n%s", data)
	}
}

// TestSetSpecLifecycleNoFrontMatter proves a spec without front matter
// gains a minimal block and keeps its body.
func TestSetSpecLifecycleNoFrontMatter(t *testing.T) {
	root := initProject(t)
	writeSpecFile(t, root, "plain.md", "# Plain\n\nNo front matter.\n")
	if _, _, err := SetSpecLifecycle(root, "context/specs/plain.md", "retired", ""); err != nil {
		t.Fatalf("SetSpecLifecycle() error = %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(root, ".ox-agent", "context", "specs", "plain.md"))
	got := string(data)
	if !strings.HasPrefix(got, "---\nstatus: retired\n---\n") {
		t.Fatalf("missing prepended block:\n%s", got)
	}
	if !strings.HasSuffix(got, "# Plain\n\nNo front matter.\n") {
		t.Fatalf("body not preserved:\n%s", got)
	}
}

func TestSetSpecLifecycleValidation(t *testing.T) {
	root := initProject(t)
	writeSpecFile(t, root, "a.md", "# a\n")
	for _, tc := range []struct {
		name string
		rel  string
		st   string
		by   string
	}{
		{"bad status", "context/specs/a.md", "archived", ""},
		{"superseded no by", "context/specs/a.md", "superseded", ""},
		{"by on retire", "context/specs/a.md", "retired", "context/specs/a.md"},
		{"outside specs", "context/standards/a.md", "retired", ""},
		{"traversal", "context/specs/../standards/a.md", "retired", ""},
	} {
		if _, _, err := SetSpecLifecycle(root, tc.rel, tc.st, tc.by); err == nil {
			t.Fatalf("%s: SetSpecLifecycle succeeded, want error", tc.name)
		}
	}
	// Missing file errors too.
	if _, _, err := SetSpecLifecycle(root, "context/specs/missing.md", "retired", ""); err == nil {
		t.Fatal("missing spec succeeded")
	}
	// Supersede onto a missing successor errors before writing.
	writeSpecFile(t, root, "b.md", "# b\n")
	if _, _, err := SetSpecLifecycle(root, "context/specs/b.md", "superseded", "context/specs/nope.md"); err == nil {
		t.Fatal("supersede with missing successor succeeded")
	}
	data, _ := os.ReadFile(filepath.Join(root, ".ox-agent", "context", "specs", "b.md"))
	if strings.Contains(string(data), "status:") {
		t.Fatal("failed supersede still rewrote the file")
	}
}

// TestPromoteReactivatesSpec proves re-promoting a spec.md without
// lifecycle fields resets a superseded spec to active — spec.md is the
// source of truth.
func TestPromoteReactivatesSpec(t *testing.T) {
	root := initProject(t)
	item := startWithSpec(t, root, "Old spec", "# v1\n")
	if _, _, err := Promote(root, item, ""); err != nil {
		t.Fatalf("Promote() error = %v", err)
	}
	writeSpecFile(t, root, "other.md", "# other\n")
	if _, _, err := SetSpecLifecycle(root, "context/specs/old-spec.md", "superseded", "context/specs/other.md"); err != nil {
		t.Fatalf("supersede error = %v", err)
	}
	if _, _, err := Promote(root, item, ""); err != nil {
		t.Fatalf("re-Promote() error = %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(root, ".ox-agent", "context", "specs", "old-spec.md"))
	if strings.Contains(string(data), "status:") {
		t.Fatalf("re-promote kept lifecycle fields:\n%s", data)
	}
	entries, _, err := SpecEntries(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Path == "context/specs/old-spec.md" && e.Status != specStatusActive {
			t.Fatalf("re-promoted spec status = %q, want active", e.Status)
		}
	}
}
