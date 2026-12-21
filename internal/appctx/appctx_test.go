package appctx

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oxidean/Ox-Agent/internal/input"
	"github.com/oxidean/Ox-Agent/internal/project"
	"github.com/oxidean/Ox-Agent/internal/state"
)

// initProject scaffolds a temp project for context tests.
func initProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := project.Init(root); err != nil {
		t.Fatalf("project.Init() error = %v", err)
	}
	return root
}

// TestIndexClassifiesKinds verifies the index covers context and discussions
// files with the right kinds.
func TestIndexClassifiesKinds(t *testing.T) {
	root := initProject(t)
	base := filepath.Join(root, ".ox-agent")
	for path, content := range map[string]string{
		"context/standards/base.md": "# standards\n",
		"context/decisions/0001.md": "# use go\n",
		"context/specs/api-v2.md":   "# api spec\n",
		"discussions/d-001.yaml":    "thread_id: d-001\n",
		"context/notes/scratch.txt": "misc\n",
	} {
		full := filepath.Join(base, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	index, err := Build(root)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	kinds := map[string]string{}
	for _, f := range index.Files {
		kinds[f.Path] = f.Kind
	}
	want := map[string]string{
		"context/project.yaml":      "project",
		"context/standards/base.md": "standard",
		"context/decisions/0001.md": "decision",
		"context/specs/api-v2.md":   "spec",
		"context/specs/README.md":   "spec",
		"discussions/d-001.yaml":    "discussion",
		"context/notes/scratch.txt": "other",
	}
	for path, kind := range want {
		if kinds[path] != kind {
			t.Fatalf("kind(%s) = %q, want %q", path, kinds[path], kind)
		}
	}
	if _, changed, _, err := Write(root, index); err != nil || changed != 0 {
		t.Fatalf("first Write() = changed %d, err %v; want 0 additions counted as new", changed, err)
	}
}

// TestIndexSkipsDotfiles verifies sentinels and OS noise never index as
// context — a .gitkeep under standards/ or discussions/ must not reach
// packets as a standard or a thread.
func TestIndexSkipsDotfiles(t *testing.T) {
	root := initProject(t)
	base := filepath.Join(root, ".ox-agent")
	// Files under a hidden directory carry no dot-prefix on their leaf —
	// the skip must cover any dot-prefixed path segment.
	hidden := filepath.Join(base, "context", ".archive", "old.md")
	if err := os.MkdirAll(filepath.Dir(hidden), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(hidden, []byte("# old\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	index, err := Build(root)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, f := range index.Files {
		if strings.Contains("/"+f.Path, "/.") {
			t.Fatalf("dotfile indexed: %s", f.Path)
		}
	}
	// A stored index written before dotfile filtering can still carry a
	// sentinel — Entries must filter on read, not only at Build time.
	index.Files = append(index.Files,
		IndexEntry{
			Path:   "context/standards/.gitkeep",
			SHA256: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
			Kind:   "standard",
		},
		// Backslash separators and the index file itself can appear in
		// hand-edited or foreign-written stored indexes — the read filter
		// must drop both, not just slash-form dot paths.
		IndexEntry{
			Path:   "context\\standards\\.gitkeep",
			SHA256: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
			Kind:   "standard",
		},
		IndexEntry{
			Path:   "context/index.yaml",
			SHA256: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
			Kind:   "standard",
		},
	)
	if _, _, _, err := Write(root, index); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	entries, err := Entries(root, "standard")
	if err != nil {
		t.Fatalf("Entries() error = %v", err)
	}
	for _, e := range entries {
		if strings.Contains("/"+filepath.ToSlash(e.Path), "/.") {
			t.Fatalf("Entries returned dotfile: %s", e.Path)
		}
		if e.Path == "context/index.yaml" {
			t.Fatal("Entries returned the index itself")
		}
	}
}

// TestCompileBuildsContract verifies the compiled packet satisfies the
// packet contract fields.
func TestCompileBuildsContract(t *testing.T) {
	root := initProject(t)
	item, err := state.Start(root, "packet target")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	item, err = state.Resolve(root, item.ID)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	packet, err := Compile(root, item, "specify", "specification", 4000, "runtime/runs/run_x/output.json")
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	if packet.Skill != "ox-agent/specify" || packet.WorkItemID != item.ID || packet.Stage != "specification" {
		t.Fatalf("packet identity wrong: %+v", packet)
	}
	if packet.Constraints.TokenBudget != 4000 || packet.Output.Schema == "" || packet.Output.Path == "" {
		t.Fatalf("packet constraints/output wrong: %+v", packet)
	}
	data, err := packet.Bytes()
	if err != nil {
		t.Fatalf("Bytes() error = %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("packet not JSON: %v", err)
	}
	if _, err := Compile(root, item, "no-such-skill", "specification", 0, ""); err == nil {
		t.Fatal("Compile() with unknown skill succeeded; want error")
	}
}

// TestCompileIncludesSpecs verifies specs promoted under context/specs reach
// the packet under context.specs — the curated layer future work loads.
func TestCompileIncludesSpecs(t *testing.T) {
	root := initProject(t)
	item, err := state.Start(root, "spec consumer")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	packet, err := Compile(root, item, "specify", "specification", 0, "")
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	found := false
	for _, spec := range packet.Context.Specs {
		if spec == "context/specs/README.md" {
			found = true
		}
	}
	if !found {
		t.Fatalf("seeded spec missing from packet: %v", packet.Context.Specs)
	}
}

// TestCompileAcceptsNamespacedSkill verifies --skill accepts the ox-agent/<name>
// form that packets, runs, and the event journal use — not just the bare
// directory name.
func TestCompileAcceptsNamespacedSkill(t *testing.T) {
	root := initProject(t)
	item, err := state.Start(root, "namespaced target")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	item, err = state.Resolve(root, item.ID)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	packet, err := Compile(root, item, "ox-agent/specify", "specification", 0, "")
	if err != nil {
		t.Fatalf("Compile() with namespaced skill error = %v", err)
	}
	if packet.Skill != "ox-agent/specify" || packet.SkillDir != "skills/specify" {
		t.Fatalf("packet identity wrong for namespaced ref: %+v", packet)
	}
}

// TestCompileIncludesInputs verifies pending and answered input requests
// for the work item fold into the packet so a re-dispatched skill sees the
// human's answer.
func TestCompileIncludesInputs(t *testing.T) {
	root := initProject(t)
	item, err := state.Start(root, "input target")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	item, err = state.Resolve(root, item.ID)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	req, err := input.Create(root, input.Request{
		Kind:       input.KindClarification,
		WorkItemID: item.ID,
		Question:   "which option?",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := input.Respond(root, req.RequestID, "jesse", "the second one"); err != nil {
		t.Fatalf("Respond() error = %v", err)
	}
	// A request for a different work item must not leak into this packet.
	other, err := state.Start(root, "unrelated")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if _, err := input.Create(root, input.Request{Kind: input.KindClarification, WorkItemID: other.ID, Question: "unrelated q"}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	packet, err := Compile(root, item, "discover-context", "discovery", 0, "")
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	if len(packet.Context.Inputs) != 1 {
		t.Fatalf("inputs = %v, want exactly the answered request", packet.Context.Inputs)
	}
	got := packet.Context.Inputs[0]
	if got.RequestID != req.RequestID || got.Status != input.StatusAnswered || got.Answer != "the second one" || got.AnsweredBy != "jesse" {
		t.Fatalf("input = %+v", got)
	}
}

// TestCompileFailsOnUnloadableRequest verifies a corrupt input request
// fails compilation — it may be the very request the run is waiting on,
// so the packet must not proceed answerless.
func TestCompileFailsOnUnloadableRequest(t *testing.T) {
	root := initProject(t)
	item, err := state.Start(root, "corrupt input")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	item, err = state.Resolve(root, item.ID)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inputDir := filepath.Join(root, ".ox-agent", "state", "input")
	if err := os.MkdirAll(inputDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// Ownership evidence: the journal ties IN-0001 to this work item.
	if err := state.Append(root, state.Event{
		Type:       "input.requested",
		WorkItemID: item.ID,
		Data:       map[string]any{"request_id": "IN-0001"},
	}); err != nil {
		t.Fatalf("journal: %v", err)
	}
	if err := os.WriteFile(filepath.Join(inputDir, "IN-0001.yaml"), []byte("\tbad: [yaml"), 0o644); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	if _, err := Compile(root, item, "discover-context", "discovery", 0, ""); err == nil {
		t.Fatal("Compile() succeeded with an unloadable request; want error")
	}
}

// TestCompileFailsOnUnloadableScopedRequest verifies a corrupt request
// whose work-item ownership was backfilled — journaled as input.scoped
// rather than input.requested — still fails compilation: ownership proof
// survives both event kinds.
func TestCompileFailsOnUnloadableScopedRequest(t *testing.T) {
	root := initProject(t)
	item, err := state.Start(root, "scoped corrupt input")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	item, err = state.Resolve(root, item.ID)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inputDir := filepath.Join(root, ".ox-agent", "state", "input")
	if err := os.MkdirAll(inputDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// Ownership evidence from a backfill: the journal ties IN-0001 to
	// this work item via input.scoped.
	if err := state.Append(root, state.Event{
		Type:       "input.scoped",
		WorkItemID: item.ID,
		Data:       map[string]any{"request_id": "IN-0001"},
	}); err != nil {
		t.Fatalf("journal: %v", err)
	}
	if err := os.WriteFile(filepath.Join(inputDir, "IN-0001.yaml"), []byte("\tbad: [yaml"), 0o644); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	if _, err := Compile(root, item, "discover-context", "discovery", 0, ""); err == nil {
		t.Fatal("Compile() succeeded with an unloadable scoped request; want error")
	}
}

// writeRunDir fabricates a runtime/runs entry: run.json plus an optional
// output.json, so prior_outputs selection can be exercised without
// dispatching real runs.
func writeRunDir(t *testing.T, root, runID, workItemID, skill, status, createdAt string, withOutput bool) {
	t.Helper()
	dir := filepath.Join(root, ".ox-agent", "runtime", "runs", runID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir run dir: %v", err)
	}
	run := map[string]any{
		"schema_version": 1,
		"run_id":         runID,
		"work_item_id":   workItemID,
		"skill":          skill,
		"stage":          "implementation",
		"adapter":        "manual",
		"status":         status,
		"packet_path":    "runtime/runs/" + runID + "/packet.json",
		"created_at":     createdAt,
	}
	data, err := json.Marshal(run)
	if err != nil {
		t.Fatalf("marshal run: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.json"), append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write run.json: %v", err)
	}
	if withOutput {
		if err := os.WriteFile(filepath.Join(dir, "output.json"), []byte(`{}`), 0o644); err != nil {
			t.Fatalf("write output.json: %v", err)
		}
	}
}

// TestCompileCapsPriorOutputs verifies context.prior_outputs keeps only the
// latest two collected runs per skill, skips retry-status and
// missing-output runs, isolates other work items, and orders chronologically.
func TestCompileCapsPriorOutputs(t *testing.T) {
	root := initProject(t)
	item, err := state.Start(root, "prior target")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	item, err = state.Resolve(root, item.ID)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	other, err := state.Start(root, "unrelated")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	at := func(min int) string { return fmt.Sprintf("2026-01-01T00:%02d:00Z", min) }
	// Four collected specify runs — only the latest two may appear.
	for i, min := range []int{1, 2, 3, 4} {
		writeRunDir(t, root, fmt.Sprintf("run_s%d", i+1), item.ID, "ox-agent/specify", "collected", at(min), true)
	}
	// Three collected tdd runs interleaved in time — latest two survive.
	for i, min := range []int{5, 6, 20} {
		writeRunDir(t, root, fmt.Sprintf("run_d%d", i+1), item.ID, "ox-agent/tdd", "collected", at(min), true)
	}
	// Excluded: retry status, collected without output.json, other WI.
	writeRunDir(t, root, "run_retry", item.ID, "ox-agent/specify", "retry", at(30), true)
	writeRunDir(t, root, "run_noout", item.ID, "ox-agent/specify", "collected", at(31), false)
	writeRunDir(t, root, "run_other", other.ID, "ox-agent/specify", "collected", at(32), true)

	packet, err := Compile(root, item, "specify", "specification", 0, "")
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	var got []string
	for _, p := range packet.Context.PriorOutputs {
		got = append(got, p.RunID)
	}
	want := []string{"run_s3", "run_s4", "run_d2", "run_d3"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("prior_outputs run ids = %v, want %v", got, want)
	}
	for _, p := range packet.Context.PriorOutputs {
		if !strings.HasSuffix(p.Path, "/output.json") {
			t.Fatalf("prior path %q lacks output.json", p.Path)
		}
	}
}

// TestCompileWarnsOnUnrelatedCorruptRequest verifies an unloadable request
// NOT tied to this work item only warns — one project's corrupt file must
// not block every dispatch for unrelated work items.
func TestCompileWarnsOnUnrelatedCorruptRequest(t *testing.T) {
	root := initProject(t)
	item, err := state.Start(root, "unrelated corrupt")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	item, err = state.Resolve(root, item.ID)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inputDir := filepath.Join(root, ".ox-agent", "state", "input")
	if err := os.MkdirAll(inputDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// No journal entry ties IN-0001 to item — the corruption is stray.
	if err := os.WriteFile(filepath.Join(inputDir, "IN-0001.yaml"), []byte("\tbad: [yaml"), 0o644); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	if _, err := Compile(root, item, "discover-context", "discovery", 0, ""); err != nil {
		t.Fatalf("Compile() blocked on an unrelated request: %v", err)
	}
}
