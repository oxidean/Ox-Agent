package harness

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestValidateRunOutputValid verifies a schema-valid pending run output
// validates cleanly and returns the parsed map.
func TestValidateRunOutputValid(t *testing.T) {
	root, item := initProject(t)
	run, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	writeOutput(t, root, run.RunID, validOutput("specify"))
	output, err := ValidateRunOutput(root, run.RunID)
	if err != nil {
		t.Fatalf("ValidateRunOutput() error = %v", err)
	}
	if output["verdict"] != "pass" {
		t.Fatalf("output verdict = %v", output["verdict"])
	}
}

// TestValidateRunOutputSchemaInvalid verifies a schema-invalid output
// errors WITHOUT mutating the run: status stays pending, no journal
// events appended.
func TestValidateRunOutputSchemaInvalid(t *testing.T) {
	root, item := initProject(t)
	run, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	writeOutput(t, root, run.RunID, map[string]any{"nonsense": true})
	if _, err := ValidateRunOutput(root, run.RunID); err == nil {
		t.Fatal("ValidateRunOutput() on invalid output succeeded; want error")
	}
	fresh, err := LoadRun(root, run.RunID)
	if err != nil {
		t.Fatalf("LoadRun() error = %v", err)
	}
	if fresh.Status != "pending" {
		t.Fatalf("run status = %s after validate; want pending (validate is read-only)", fresh.Status)
	}
	events, err := journalEvents(root, item.ID)
	if err != nil {
		t.Fatalf("journalEvents() error = %v", err)
	}
	for _, e := range events {
		if e == "skill.failed" {
			t.Fatal("validate appended skill.failed; validate must be read-only")
		}
	}
}

// TestValidateRunOutputArtifactPath verifies artifact-path violations
// are caught by validate.
func TestValidateRunOutputArtifactPath(t *testing.T) {
	root, item := initProject(t)
	run, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	out := validOutput("specify")
	out["artifacts"] = []any{map[string]any{"path": "WI-*/evil.md"}}
	writeOutput(t, root, run.RunID, out)
	if _, err := ValidateRunOutput(root, run.RunID); err == nil {
		t.Fatal("ValidateRunOutput() on bad artifact path succeeded; want error")
	}
}

// TestValidateRunOutputMissingFile verifies a pending run without
// output.json errors cleanly.
func TestValidateRunOutputMissingFile(t *testing.T) {
	root, item := initProject(t)
	run, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	if _, err := ValidateRunOutput(root, run.RunID); err == nil {
		t.Fatal("ValidateRunOutput() with no output.json succeeded; want error")
	}
}

// TestValidateRunOutputUnknownRun verifies an unknown run id errors.
func TestValidateRunOutputUnknownRun(t *testing.T) {
	root, _ := initProject(t)
	if _, err := ValidateRunOutput(root, "run_nonexistent"); err == nil {
		t.Fatal("ValidateRunOutput() on unknown run succeeded; want error")
	}
}

// TestValidateRunOutputNonPending verifies validate still checks the
// file on disk for non-pending runs (post-mortem debugging).
func TestValidateRunOutputNonPending(t *testing.T) {
	root, item := initProject(t)
	run, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	writeOutput(t, root, run.RunID, validOutput("specify"))
	if _, _, err := Collect(root, run.RunID); err != nil {
		t.Fatalf("Collect() error = %v", err)
	}
	if _, err := ValidateRunOutput(root, run.RunID); err != nil {
		t.Fatalf("ValidateRunOutput() on collected run error = %v", err)
	}
}

// TestValidateThenCollect verifies validate does not consume the run —
// a validated run still collects normally afterward.
func TestValidateThenCollect(t *testing.T) {
	root, item := initProject(t)
	run, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	writeOutput(t, root, run.RunID, validOutput("specify"))
	if _, err := ValidateRunOutput(root, run.RunID); err != nil {
		t.Fatalf("ValidateRunOutput() error = %v", err)
	}
	run, _, err = Collect(root, run.RunID)
	if err != nil {
		t.Fatalf("Collect() after validate error = %v", err)
	}
	if run.Status != "collected" {
		t.Fatalf("run status = %s, want collected", run.Status)
	}
}

// journalEvents returns event type strings for a work item — test helper
// for asserting validate wrote nothing.
func journalEvents(root, itemID string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(root, ".ox-agent", "state", "events.ndjson"))
	if err != nil {
		return nil, err
	}
	var types []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var ev struct {
			Type       string `json:"type"`
			WorkItemID string `json:"work_item_id"`
		}
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			return nil, err
		}
		if ev.WorkItemID == itemID {
			types = append(types, ev.Type)
		}
	}
	return types, nil
}
