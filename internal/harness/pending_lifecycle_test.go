package harness

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oxidean/Ox-Agent/internal/state"
)

// TestDispatchRefusesPendingDuplicate verifies a second dispatch for the
// same (work item, skill) is refused while a run is pending, naming the
// existing run id and leaving no trace (no run dir, no journal event).
func TestDispatchRefusesPendingDuplicate(t *testing.T) {
	root, item := initProject(t)
	first, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("first Dispatch() error = %v", err)
	}
	before, err := os.ReadDir(runsDir(root))
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	_, err = Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err == nil {
		t.Fatal("second Dispatch() succeeded; want pending-duplicate refusal")
	}
	if !strings.Contains(err.Error(), first.RunID) {
		t.Fatalf("error %q does not name pending run %s", err, first.RunID)
	}
	after, err := os.ReadDir(runsDir(root))
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	if len(after) != len(before) {
		t.Fatalf("run dir count changed %d → %d; refusal must be side-effect free", len(before), len(after))
	}
}

// TestDispatchForceBypassesPendingDedup verifies Force re-dispatches over
// a pending run for the same (work item, skill).
func TestDispatchForceBypassesPendingDedup(t *testing.T) {
	root, item := initProject(t)
	if _, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"}); err != nil {
		t.Fatalf("first Dispatch() error = %v", err)
	}
	run, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification", Force: true})
	if err != nil {
		t.Fatalf("forced Dispatch() error = %v", err)
	}
	if run.Status != "pending" {
		t.Fatalf("forced run status = %s, want pending", run.Status)
	}
}

// TestDispatchPendingDifferentSkillAllowed verifies a pending run for one
// skill does not block dispatching a different skill on the same item.
func TestDispatchPendingDifferentSkillAllowed(t *testing.T) {
	root, item := initProject(t)
	if _, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"}); err != nil {
		t.Fatalf("first Dispatch() error = %v", err)
	}
	if _, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "adr", Stage: "specification"}); err != nil {
		t.Fatalf("Dispatch() for different skill error = %v", err)
	}
}

// TestDispatchPendingDifferentItemAllowed verifies a pending run on one
// work item does not block the same skill on another item.
func TestDispatchPendingDifferentItemAllowed(t *testing.T) {
	root, item := initProject(t)
	other, err := state.Start(root, "second item")
	if err != nil {
		t.Fatalf("second Start() error = %v", err)
	}
	other, err = state.Resolve(root, other.ID)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if _, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"}); err != nil {
		t.Fatalf("first Dispatch() error = %v", err)
	}
	if _, err := Dispatch(context.Background(), root, other, DispatchRequest{Skill: "specify", Stage: "specification"}); err != nil {
		t.Fatalf("Dispatch() for different item error = %v", err)
	}
}

// TestDispatchCollectedRunDoesNotBlock verifies a collected run for the
// same (work item, skill) does not block re-dispatch (retry semantics).
func TestDispatchCollectedRunDoesNotBlock(t *testing.T) {
	root, item := initProject(t)
	run, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	writeOutput(t, root, run.RunID, validOutput("specify"))
	if _, _, err := Collect(root, run.RunID); err != nil {
		t.Fatalf("Collect() error = %v", err)
	}
	if _, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"}); err != nil {
		t.Fatalf("Dispatch() after collect error = %v", err)
	}
}

// TestDispatchFailedRunDoesNotBlock verifies a failed run does not block
// re-dispatch of the same (work item, skill).
func TestDispatchFailedRunDoesNotBlock(t *testing.T) {
	root, item := initProject(t)
	run, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	writeOutput(t, root, run.RunID, map[string]any{"nonsense": true})
	if _, _, err := Collect(root, run.RunID); err == nil {
		t.Fatal("Collect() on invalid output succeeded; want error")
	}
	if _, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"}); err != nil {
		t.Fatalf("Dispatch() after failure error = %v", err)
	}
}

// TestPendingRunsReturnsRunDetails verifies PendingRuns returns loaded
// runs with work item, skill, and stage populated, oldest first.
func TestPendingRunsReturnsRunDetails(t *testing.T) {
	root, item := initProject(t)
	first, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("first Dispatch() error = %v", err)
	}
	second, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "adr", Stage: "specification"})
	if err != nil {
		t.Fatalf("second Dispatch() error = %v", err)
	}
	pending, err := PendingRuns(root)
	if err != nil {
		t.Fatalf("PendingRuns() error = %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("PendingRuns() returned %d runs, want 2", len(pending))
	}
	if pending[0].RunID != first.RunID || pending[1].RunID != second.RunID {
		t.Fatalf("PendingRuns() order = %s, %s; want %s, %s (oldest first)",
			pending[0].RunID, pending[1].RunID, first.RunID, second.RunID)
	}
	for _, run := range pending {
		if run.WorkItemID != item.ID || run.Stage != "specification" || run.Status != "pending" {
			t.Fatalf("pending run missing fields: %+v", run)
		}
	}
}

// TestPendingRunsForItem verifies the per-item filter.
func TestPendingRunsForItem(t *testing.T) {
	root, item := initProject(t)
	other, err := state.Start(root, "second item")
	if err != nil {
		t.Fatalf("second Start() error = %v", err)
	}
	other, err = state.Resolve(root, other.ID)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if _, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"}); err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	if _, err := Dispatch(context.Background(), root, other, DispatchRequest{Skill: "specify", Stage: "specification"}); err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	mine, err := PendingRunsForItem(root, item.ID)
	if err != nil {
		t.Fatalf("PendingRunsForItem() error = %v", err)
	}
	if len(mine) != 1 || mine[0].WorkItemID != item.ID {
		t.Fatalf("PendingRunsForItem() = %+v, want one run for %s", mine, item.ID)
	}
	if got, err := PendingRunsForItem(root, "WI-9999"); err != nil || len(got) != 0 {
		t.Fatalf("PendingRunsForItem() for unknown item = %v, %v; want empty", got, err)
	}
}

// TestPendingRunsExcludesNonPending verifies collected and failed runs
// are not listed.
func TestPendingRunsExcludesNonPending(t *testing.T) {
	root, item := initProject(t)
	done, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	writeOutput(t, root, done.RunID, validOutput("specify"))
	if _, _, err := Collect(root, done.RunID); err != nil {
		t.Fatalf("Collect() error = %v", err)
	}
	failed, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "adr", Stage: "specification"})
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	writeOutput(t, root, failed.RunID, map[string]any{"nonsense": true})
	if _, _, err := Collect(root, failed.RunID); err == nil {
		t.Fatal("Collect() on invalid output succeeded; want error")
	}
	pending, err := PendingRuns(root)
	if err != nil {
		t.Fatalf("PendingRuns() error = %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("PendingRuns() = %v, want empty", pending)
	}
}

// TestPendingRunsIgnoresNonRunDirs verifies stray directories under
// runtime/runs don't break listing.
func TestPendingRunsIgnoresNonRunDirs(t *testing.T) {
	root, _ := initProject(t)
	if err := os.MkdirAll(filepath.Join(runsDir(root), "not-a-run"), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	pending, err := PendingRuns(root)
	if err != nil {
		t.Fatalf("PendingRuns() error = %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("PendingRuns() = %v, want empty", pending)
	}
}

// TestPendingRunsOrdersMixedPrecisionTimestamps verifies PendingRuns
// orders by parsed creation time rather than raw string order: a
// legacy second-precision CreatedAt and a nanosecond one inside the
// same second must sort chronologically even though lexical string
// order disagrees ("." < "Z"). Regression for same-second dispatch
// ordering flakes (#53 follow-up).
func TestPendingRunsOrdersMixedPrecisionTimestamps(t *testing.T) {
	root, _ := initProject(t)
	// Nano entry is chronologically LATER but lexically SMALLER, so a
	// string sort would invert the two.
	writeSweepRun(t, root, "run_1_aaaaaa", map[string]any{
		"work_item_id": "WI-0001", "skill": "specify", "stage": "specification",
		"status": "pending", "created_at": "2027-01-01T00:00:01.500000000Z",
	})
	writeSweepRun(t, root, "run_1_bbbbbb", map[string]any{
		"work_item_id": "WI-0001", "skill": "adr", "stage": "specification",
		"status": "pending", "created_at": "2027-01-01T00:00:01Z",
	})
	pending, err := PendingRuns(root)
	if err != nil {
		t.Fatalf("PendingRuns() error = %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("PendingRuns() returned %d runs, want 2", len(pending))
	}
	if pending[0].RunID != "run_1_bbbbbb" || pending[1].RunID != "run_1_aaaaaa" {
		t.Fatalf("PendingRuns() order = %s, %s; want run_1_bbbbbb, run_1_aaaaaa (chronological)",
			pending[0].RunID, pending[1].RunID)
	}
}
