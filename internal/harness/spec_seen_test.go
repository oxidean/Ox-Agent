package harness

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/oxidean/Ox-Agent/internal/input"
	"github.com/oxidean/Ox-Agent/internal/project"
	"github.com/oxidean/Ox-Agent/internal/state"
)

// initProjectWithCommittedFile scaffolds a project whose initial commit
// already contains the given file, so work-item baseline includes it —
// needed to exercise deletion-of-tracked-path coverage.
func initProjectWithCommittedFile(t *testing.T, name, content string) (string, *state.WorkItem) {
	t.Helper()
	root := t.TempDir()
	if err := project.Init(root); err != nil {
		t.Fatalf("project.Init() error = %v", err)
	}
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	gitTest(t, root, "init", "--quiet")
	gitTest(t, root, "add", "-A")
	gitTest(t, root, "-c", "user.name=Ox-Agent Test", "-c", "user.email=test@example.invalid", "commit", "--quiet", "-m", "initial")
	item, err := state.Start(root, "harness target")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	item, err = state.Resolve(root, item.ID)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	return root, item
}

// collectSpecRun dispatches a specify run with the given output and
// collects it, returning the collected run.
func collectSpecRun(t *testing.T, root string, item *state.WorkItem, output map[string]any) *Run {
	t.Helper()
	run := dispatchSpecRun(t, root, item, output)
	collected, _, err := Collect(root, run.RunID)
	if err != nil {
		t.Fatalf("Collect() error = %v", err)
	}
	return collected
}

func reloadItem(t *testing.T, root string, item *state.WorkItem) *state.WorkItem {
	t.Helper()
	loaded, err := state.Resolve(root, item.ID)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	return loaded
}

// TestSpecSeenAbsorbsUnchangedCoveredPaths is the sibling-skew fix: a
// covered path reported once must not produce repeat findings while its
// content is unchanged — even when a later run omits it from artifacts.
func TestSpecSeenAbsorbsUnchangedCoveredPaths(t *testing.T) {
	root, item := initProject(t)
	writeCoveredSpec(t, root, "api.md", "internal/**")
	writeChangedPath(t, root, "internal/cli/context.go")
	output := validOutput("specify")
	output["artifacts"] = []any{"internal/cli/context.go"}

	first := collectSpecRun(t, root, item, output)
	if first.Status != "collected" {
		t.Fatalf("first run status = %s", first.Status)
	}
	if len(first.SpecWarnings) == 0 {
		t.Fatal("first collect produced no spec warnings — expected unacknowledged finding")
	}
	seen := reloadItem(t, root, item).SpecSeen
	if len(seen) != 1 || seen["internal/cli/context.go"] == "" {
		t.Fatalf("spec_seen after first collect = %v", seen)
	}

	// Second run omits the path from artifacts AND consulted — without
	// the seen-set this would re-fire underreported+unacknowledged.
	second := collectSpecRun(t, root, item, validOutput("specify"))
	if second.Status != "collected" {
		t.Fatalf("second run status = %s", second.Status)
	}
	if len(second.SpecWarnings) != 0 {
		t.Fatalf("second collect re-fired findings: %v", second.SpecWarnings)
	}
	// The second output declares no spec_impact, so a clean evaluation
	// journals nothing — the only spec event remains the first drift.
	events := specEvents(t, root, item.ID)
	if len(events) != 1 || events[0].Type != "spec.drift" {
		t.Fatalf("spec events = %v, want only the first drift", events)
	}
}

// TestSpecSeenPopulatedOnCleanCollect verifies absorb happens even when
// no findings fire — a consulted+declared path must still be recorded
// so later runs stay quiet.
func TestSpecSeenPopulatedOnCleanCollect(t *testing.T) {
	root, item := initProject(t)
	writeCoveredSpec(t, root, "api.md", "internal/**")
	writeChangedPath(t, root, "internal/cli/context.go")
	output := validOutput("specify")
	output["artifacts"] = []any{"internal/cli/context.go"}
	output["spec_impact"] = map[string]any{
		"consulted": []any{"context/specs/api.md"},
		"conforms":  true,
	}
	collectSpecRun(t, root, item, output)
	seen := reloadItem(t, root, item).SpecSeen
	if len(seen) != 1 {
		t.Fatalf("spec_seen after clean collect = %v", seen)
	}
}

// TestSpecSeenRefiresOnContentChange verifies a seen path becomes
// reportable again when its worktree content changes — the WI's own
// later touch is not masked by a sibling's earlier change.
func TestSpecSeenRefiresOnContentChange(t *testing.T) {
	root, item := initProject(t)
	writeCoveredSpec(t, root, "api.md", "internal/**")
	writeChangedPath(t, root, "internal/cli/context.go")
	output := validOutput("specify")
	output["artifacts"] = []any{"internal/cli/context.go"}
	collectSpecRun(t, root, item, output)

	if err := os.WriteFile(filepath.Join(root, "internal/cli/context.go"), []byte("changed again"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := collectSpecRun(t, root, item, validOutput("specify"))
	if len(second.SpecWarnings) == 0 {
		t.Fatal("content-modified seen path produced no findings")
	}
}

// TestSpecSeenRefiresOnDelete verifies a covered tracked path deleted
// from the worktree is reportable (unreadable content = novel).
func TestSpecSeenRefiresOnDelete(t *testing.T) {
	root, item := initProjectWithCommittedFile(t, "internal/cli/context.go", "original")
	writeCoveredSpec(t, root, "api.md", "internal/**")
	// Modify + commit so the path is changed-since-baseline AND tracked,
	// then delete it: the deletion is the since-baseline delta.
	if err := os.WriteFile(filepath.Join(root, "internal/cli/context.go"), []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitTest(t, root, "add", "-A")
	gitTest(t, root, "-c", "user.name=Ox-Agent Test", "-c", "user.email=test@example.invalid", "commit", "--quiet", "-m", "change")
	if err := os.Remove(filepath.Join(root, "internal/cli/context.go")); err != nil {
		t.Fatal(err)
	}
	// Absorb the committed content first via a clean collect... the file
	// is already deleted, so first collect reports the deletion itself.
	run := collectSpecRun(t, root, item, validOutput("specify"))
	if len(run.SpecWarnings) == 0 {
		t.Fatal("deleted covered path produced no findings")
	}
	seen := reloadItem(t, root, item).SpecSeen
	if seen["internal/cli/context.go"] != specSeenUnreadable {
		t.Fatalf("deleted path fingerprint = %q, want %q", seen["internal/cli/context.go"], specSeenUnreadable)
	}
	// The deletion itself must be absorbed: a second collect over the
	// still-deleted path stays quiet instead of re-firing forever.
	second := collectSpecRun(t, root, item, validOutput("specify"))
	if len(second.SpecWarnings) != 0 {
		t.Fatalf("persistently deleted path re-fired: %v", second.SpecWarnings)
	}
}

// TestSpecSeenExcludesUncoveredPaths verifies only covers:-matched
// paths enter spec_seen.
func TestSpecSeenExcludesUncoveredPaths(t *testing.T) {
	root, item := initProject(t)
	writeCoveredSpec(t, root, "api.md", "internal/**")
	writeChangedPath(t, root, "docs/guide.md")
	collectSpecRun(t, root, item, validOutput("specify"))
	if seen := reloadItem(t, root, item).SpecSeen; len(seen) != 0 {
		t.Fatalf("spec_seen = %v, want empty for uncovered path", seen)
	}
}

// TestSpecSeenNotPersistedOnStrictPark verifies a strict-blocked
// collect leaves spec_seen untouched so the retried collect re-derives
// identical findings.
func TestSpecSeenNotPersistedOnStrictPark(t *testing.T) {
	root, item := initProject(t)
	setEnforcement(t, root, "strict")
	writeCoveredSpec(t, root, "api.md", "internal/**")
	writeChangedPath(t, root, "internal/cli/context.go")
	output := validOutput("specify")
	output["artifacts"] = []any{"internal/cli/context.go"}
	run := collectSpecRun(t, root, item, output)
	if run.Status != "retry" || run.AwaitingInput == "" {
		t.Fatalf("run = %+v, want strict-parked retry", run)
	}
	if seen := reloadItem(t, root, item).SpecSeen; len(seen) != 0 {
		t.Fatalf("spec_seen persisted on parked collect: %v", seen)
	}
}

// TestSpecSeenPersistsAfterAccept verifies the full release path: human
// accepts the drift decision, re-collect applies, and spec_seen absorbs.
func TestSpecSeenPersistsAfterAccept(t *testing.T) {
	root, item := initProject(t)
	setEnforcement(t, root, "strict")
	writeCoveredSpec(t, root, "api.md", "internal/**")
	writeChangedPath(t, root, "internal/cli/context.go")
	output := validOutput("specify")
	output["artifacts"] = []any{"internal/cli/context.go"}
	run := collectSpecRun(t, root, item, output)
	if run.AwaitingInput == "" {
		t.Fatal("strict block filed no request")
	}
	if _, err := input.Respond(root, run.AwaitingInput, "Tester", "Accept the drift and proceed"); err != nil {
		t.Fatalf("Respond() error = %v", err)
	}
	// The parked run stays dispatchable: a fresh run collects a fresh
	// output, the identical finding set is released by the accepted
	// decision, and the outcome applies.
	collected := collectSpecRun(t, root, item, output)
	if collected.Status != "collected" {
		t.Fatalf("post-accept collect status = %s", collected.Status)
	}
	seen := reloadItem(t, root, item).SpecSeen
	if len(seen) != 1 {
		t.Fatalf("spec_seen after accepted re-collect = %v", seen)
	}
}

// TestSpecSeenPersistsOnAwaitInput verifies an await-input outcome —
// which applies via applyOutcome while the run stays dispatchable —
// still absorbs the evaluated hashes.
func TestSpecSeenPersistsOnAwaitInput(t *testing.T) {
	root, item := initProject(t)
	writeCoveredSpec(t, root, "api.md", "internal/**")
	writeChangedPath(t, root, "internal/cli/context.go")
	output := validOutput("specify")
	output["artifacts"] = []any{"internal/cli/context.go"}
	output["next_action"] = map[string]any{
		"type":   "await_input",
		"reason": "need a human answer before continuing",
	}
	run := collectSpecRun(t, root, item, output)
	if run.AwaitingInput == "" {
		t.Fatal("await_input filed no request")
	}
	seen := reloadItem(t, root, item).SpecSeen
	if len(seen) != 1 {
		t.Fatalf("spec_seen after await-input collect = %v", seen)
	}
}

// TestSpecSeenNotPersistedOnFailedCollect verifies a failed run does
// not absorb — the next collect must re-derive the same findings.
func TestSpecSeenNotPersistedOnFailedCollect(t *testing.T) {
	root, item := initProject(t)
	writeCoveredSpec(t, root, "api.md", "internal/**")
	writeChangedPath(t, root, "internal/cli/context.go")
	output := validOutput("specify")
	output["status"] = "failed"
	output["verdict"] = "blocked"
	output["artifacts"] = []any{"internal/cli/context.go"}
	run := dispatchSpecRun(t, root, item, output)
	collected, _, err := Collect(root, run.RunID)
	if err != nil {
		t.Fatalf("Collect() error = %v", err)
	}
	if collected.Status != "failed" {
		t.Fatalf("run status = %s, want failed", collected.Status)
	}
	if seen := reloadItem(t, root, item).SpecSeen; len(seen) != 0 {
		t.Fatalf("spec_seen persisted on failed collect: %v", seen)
	}
}

// TestSpecSeenRoundTrip verifies index.json persistence and legacy
// compatibility (absent field loads as empty seen-set).
func TestSpecSeenRoundTrip(t *testing.T) {
	root, item := initProject(t)
	loaded := reloadItem(t, root, item)
	if loaded.SpecSeen != nil {
		t.Fatalf("fresh item SpecSeen = %v, want nil", loaded.SpecSeen)
	}
	loaded.SpecSeen = map[string]string{"internal/x.go": "abc123"}
	if err := loaded.Save(); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	again := reloadItem(t, root, item)
	if again.SpecSeen["internal/x.go"] != "abc123" {
		t.Fatalf("spec_seen round-trip = %v", again.SpecSeen)
	}
	_ = context.Background()
}
