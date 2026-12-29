package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// initRunProject scaffolds a project with a git work tree and one work
// item, returning the temp root.
func initRunProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	if _, err := runCLI(t, "init"); err != nil {
		t.Fatalf("init: %v", err)
	}
	gitCmd := exec.Command("git", "init", "-q")
	gitCmd.Dir = dir
	if out, err := gitCmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	gitCmd = exec.Command("git", "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "seed", "--allow-empty")
	gitCmd.Dir = dir
	if out, err := gitCmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
	if _, err := runCLI(t, "start", "pending lifecycle"); err != nil {
		t.Fatalf("start: %v", err)
	}
	return dir
}

// TestRunRefusesDuplicateDispatch verifies the CLI surfaces the harness
// dedup refusal and --force overrides it.
func TestRunRefusesDuplicateDispatch(t *testing.T) {
	initRunProject(t)
	out, err := runCLI(t, "run", "WI-0001")
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if !strings.Contains(out, "dispatched") {
		t.Fatalf("first run output = %q", out)
	}
	_, err = runCLI(t, "run", "WI-0001")
	if err == nil {
		t.Fatal("second run succeeded; want dedup refusal")
	}
	if !strings.Contains(err.Error(), "already dispatched") || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("dedup error = %v, want pending-run guidance", err)
	}
	out, err = runCLI(t, "run", "WI-0001", "--force")
	if err != nil {
		t.Fatalf("forced run: %v", err)
	}
	if !strings.Contains(out, "dispatched") {
		t.Fatalf("forced run output = %q", out)
	}
}

// TestRunPendingShowsContext verifies the pending listing carries
// work item, skill, stage, and timestamp.
func TestRunPendingShowsContext(t *testing.T) {
	dir := initRunProject(t)
	if _, err := runCLI(t, "run", "WI-0001"); err != nil {
		t.Fatalf("run: %v", err)
	}
	out, err := runCLI(t, "run", "pending")
	if err != nil {
		t.Fatalf("run pending: %v", err)
	}
	for _, want := range []string{"pending:", "run_", "WI-0001", "ox-agent/", "discovery"} {
		if !strings.Contains(out, want) {
			t.Fatalf("run pending output missing %q:\n%s", want, out)
		}
	}
	// Collect the run so the archive gate sees a clean item.
	runID := ""
	for _, field := range strings.Fields(out) {
		if strings.HasPrefix(field, "run_") {
			runID = field
			break
		}
	}
	if runID == "" {
		t.Fatalf("no run id in output:\n%s", out)
	}
	writeCLIOutput(t, dir, runID)
	if _, err := runCLI(t, "run", "collect", runID); err != nil {
		t.Fatalf("collect: %v", err)
	}
}

// TestRunPendingFlagsArchivedItem verifies runs whose work item is
// archived are flagged for triage.
func TestRunPendingFlagsArchivedItem(t *testing.T) {
	initRunProject(t)
	if _, err := runCLI(t, "run", "WI-0001"); err != nil {
		t.Fatalf("run: %v", err)
	}
	// Force-archive despite the pending run, then check the flag.
	if _, err := runCLI(t, "archive", "WI-0001", "--force"); err != nil {
		t.Fatalf("archive --force: %v", err)
	}
	out, err := runCLI(t, "run", "pending")
	if err != nil {
		t.Fatalf("run pending: %v", err)
	}
	if !strings.Contains(out, "[archived]") {
		t.Fatalf("run pending output missing archived flag:\n%s", out)
	}
}

// TestArchiveRefusesPendingRuns verifies archive refuses while the item
// has pending runs and --force overrides.
func TestArchiveRefusesPendingRuns(t *testing.T) {
	initRunProject(t)
	if _, err := runCLI(t, "run", "WI-0001"); err != nil {
		t.Fatalf("run: %v", err)
	}
	_, err := runCLI(t, "archive", "WI-0001")
	if err == nil {
		t.Fatal("archive succeeded with pending run; want refusal")
	}
	if !strings.Contains(err.Error(), "pending run") || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("archive error = %v, want pending-run guidance", err)
	}
	out, err := runCLI(t, "archive", "WI-0001", "--force")
	if err != nil {
		t.Fatalf("archive --force: %v", err)
	}
	if !strings.Contains(out, "archived") {
		t.Fatalf("archive --force output = %q", out)
	}
}

// TestArchiveCleanItemUnaffected verifies archive works normally with no
// pending runs.
func TestArchiveCleanItemUnaffected(t *testing.T) {
	initRunProject(t)
	out, err := runCLI(t, "archive", "WI-0001")
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	if !strings.Contains(out, "archived") {
		t.Fatalf("archive output = %q", out)
	}
}

// writeCLIOutput drops a schema-valid output for the named skill into a
// pending run directory.
func writeCLIOutput(t *testing.T, root, runID string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".ox-agent", "runtime", "runs", runID, "run.json"))
	if err != nil {
		t.Fatalf("reading run.json: %v", err)
	}
	var run struct {
		Skill string `json:"skill"`
	}
	if err := json.Unmarshal(data, &run); err != nil {
		t.Fatalf("parsing run.json: %v", err)
	}
	output, err := json.Marshal(map[string]any{
		"schema_version": 1,
		"invocation_id":  "cli-" + runID,
		"skill":          run.Skill,
		"status":         "complete",
		"verdict":        "pass",
		"summary":        "cli test",
		"artifacts":      []any{},
		"findings":       []any{},
		"next_action":    map[string]any{"type": "advance_stage", "reason": "done"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".ox-agent", "runtime", "runs", runID, "output.json"), output, 0o644); err != nil {
		t.Fatalf("writing output.json: %v", err)
	}
}
