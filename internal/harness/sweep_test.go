package harness

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/oxidean/Ox-Agent/internal/state"
	"gopkg.in/yaml.v3"
)

// sweepNow is the fixed clock sweep tests evaluate ages against.
var sweepNow = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

// writeSweepRun fabricates one runtime/runs/<id>/run.json for sweep tests.
func writeSweepRun(t *testing.T, root, runID string, fields map[string]any) {
	t.Helper()
	dir := filepath.Join(runsDir(root), runID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir run dir: %v", err)
	}
	run := map[string]any{
		"schema_version": 1,
		"run_id":         runID,
		"adapter":        "manual",
		"packet_path":    "runtime/runs/" + runID + "/packet.json",
	}
	for k, v := range fields {
		run[k] = v
	}
	data, err := json.Marshal(run)
	if err != nil {
		t.Fatalf("marshal run: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.json"), append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write run.json: %v", err)
	}
	// A collected run always has output.json — the prior_outputs keep-set
	// rule only counts runs a packet could actually reference.
	if run["status"] == "collected" {
		if err := os.WriteFile(filepath.Join(dir, "output.json"), []byte(`{}`), 0o644); err != nil {
			t.Fatalf("write output.json: %v", err)
		}
	}
}

func runExists(t *testing.T, root, runID string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(runsDir(root), runID))
	return err == nil
}

func oldAt(min int) string { return time.Date(2026, 1, 1, 0, min, 0, 0, time.UTC).Format(time.RFC3339) }
func newAt(min int) string { return time.Date(2026, 5, 30, 0, min, 0, 0, time.UTC).Format(time.RFC3339) }

// TestSweepRunsKeepSet verifies the retention sweep deletes only run dirs
// that are simultaneously older than the window and outside every keep-set
// rule: pending/retry, latest per (WI,skill,stage), latest per
// (WI,pipeline,step), and the latest two collected per (WI,skill) that
// prior_outputs can reference.
func TestSweepRunsKeepSet(t *testing.T) {
	root, item := initProject(t)
	otherItem, err := state.Start(root, "sweep sibling")
	if err != nil {
		t.Fatalf("second work item: %v", err)
	}
	write := func(id string, fields map[string]any) {
		writeSweepRun(t, root, id, fields)
	}
	base := func(skill, status, stage, created string) map[string]any {
		return map[string]any{
			"work_item_id": item.ID, "skill": skill, "status": status,
			"stage": stage, "created_at": created,
		}
	}
	// Pending and retry runs are undispatched work — always kept.
	write("run_pending", base("ox-agent/specify", "pending", "specification", oldAt(1)))
	write("run_retry", base("ox-agent/specify", "retry", "specification", oldAt(2)))
	// Three collected runs for one skill+stage: latest-per-key keeps the
	// newest, latest-2-per-skill keeps the middle, the oldest is pruned.
	write("run_s1", base("ox-agent/specify", "collected", "specification", oldAt(10)))
	write("run_s2", base("ox-agent/specify", "collected", "specification", oldAt(11)))
	write("run_s3", base("ox-agent/specify", "collected", "specification", oldAt(12)))
	// A lone old collected run stays: it is both latest-per-key and inside
	// the prior_outputs window.
	write("run_lone", base("ox-agent/adr", "collected", "brainstorming", oldAt(13)))
	// Pipeline step runs: v1 is the latest for (pipe,step) yet oldest and
	// outside latest-2-per-skill — the pipeline rule must still keep it.
	// v2 falls outside every keep rule and is pruned; v3/v4 are latest-2.
	pipeFields := base("ox-agent/verify", "collected", "verification", oldAt(20))
	pipeFields["pipeline"], pipeFields["step_id"] = "review", "scan"
	write("run_v1", pipeFields)
	write("run_v2", base("ox-agent/verify", "collected", "verification", oldAt(21)))
	write("run_v3", base("ox-agent/verify", "collected", "verification", oldAt(22)))
	write("run_v4", base("ox-agent/verify", "collected", "verification", oldAt(23)))
	// Fresh runs are never swept regardless of keep-set membership.
	write("run_fresh_a", base("ox-agent/fresh", "collected", "implementation", newAt(1)))
	write("run_fresh_b", base("ox-agent/fresh", "collected", "implementation", newAt(2)))
	write("run_fresh_c", base("ox-agent/fresh", "collected", "implementation", newAt(3)))
	// Unparseable run.json is kept — the sweep must not guess.
	corruptDir := filepath.Join(runsDir(root), "run_corrupt")
	if err := os.MkdirAll(corruptDir, 0o755); err != nil {
		t.Fatalf("mkdir corrupt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(corruptDir, "run.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	// Another work item's runs sweep independently — its own oldest
	// non-kept run is pruned while this item's stays.
	for i, id := range []string{"run_oa", "run_ob", "run_oc"} {
		writeSweepRun(t, root, id, map[string]any{
			"work_item_id": otherItem.ID, "skill": "ox-agent/specify", "status": "collected",
			"stage": "specification", "created_at": oldAt(i + 1),
		})
	}
	// eval outputs live outside runtime/runs and are never swept.
	evalDir := filepath.Join(root, ".ox-agent", "runtime", "evals", "eval_old")
	if err := os.MkdirAll(evalDir, 0o755); err != nil {
		t.Fatalf("mkdir evals: %v", err)
	}

	warnings := sweepRuns(root, 30, sweepNow)
	if len(warnings) != 0 {
		t.Fatalf("sweep warnings = %v, want none", warnings)
	}
	kept := []string{
		"run_pending", "run_retry", "run_s2", "run_s3", "run_lone",
		"run_v1", "run_v3", "run_v4",
		"run_fresh_a", "run_fresh_b", "run_fresh_c",
		"run_corrupt",
		"run_ob", "run_oc", // latest-2 per (other,specify); run_oa pruned
	}
	for _, id := range kept {
		if !runExists(t, root, id) {
			t.Fatalf("sweep deleted kept run %s", id)
		}
	}
	pruned := []string{"run_s1", "run_v2", "run_oa"}
	for _, id := range pruned {
		if runExists(t, root, id) {
			t.Fatalf("sweep kept prunable run %s", id)
		}
	}
	if _, err := os.Stat(evalDir); err != nil {
		t.Fatalf("eval dir touched by sweep: %v", err)
	}
}

// TestSweepRunsDisabled verifies a zero retention window sweeps nothing.
func TestSweepRunsDisabled(t *testing.T) {
	root, item := initProject(t)
	for i, id := range []string{"run_d1", "run_d2", "run_d3"} {
		writeSweepRun(t, root, id, map[string]any{
			"work_item_id": item.ID, "skill": "ox-agent/specify", "status": "collected",
			"stage": "specification", "created_at": oldAt(i + 1),
		})
	}
	if warnings := sweepRuns(root, 0, sweepNow); len(warnings) != 0 {
		t.Fatalf("disabled sweep warnings = %v", warnings)
	}
	for _, id := range []string{"run_d1", "run_d2", "run_d3"} {
		if !runExists(t, root, id) {
			t.Fatalf("disabled sweep deleted %s", id)
		}
	}
}

// TestSweepRunsPolicy verifies the exported sweep reads
// budgets.run_retention_days: absent defaults to 30, explicit 0 disables.
func TestSweepRunsPolicy(t *testing.T) {
	root, item := initProject(t)
	mkRuns := func(prefix string) {
		for i, id := range []string{"1", "2", "3"} {
			writeSweepRun(t, root, "run_"+prefix+id, map[string]any{
				"work_item_id": item.ID, "skill": "ox-agent/specify", "status": "collected",
				"stage": "specification", "created_at": oldAt(i + 1),
			})
		}
	}
	mkRuns("p")
	// Default policy (field absent) → 30-day window → oldest pruned.
	if warnings := SweepRuns(root); len(warnings) != 0 {
		t.Fatalf("SweepRuns warnings = %v", warnings)
	}
	if runExists(t, root, "run_p1") {
		t.Fatal("default 30-day sweep kept the oldest non-kept run")
	}
	if !runExists(t, root, "run_p2") || !runExists(t, root, "run_p3") {
		t.Fatal("default sweep deleted a keep-set run")
	}
	// Disable via policy and re-seed under new ids: nothing is pruned.
	policyPath := filepath.Join(root, ".ox-agent", "policy.yaml")
	data, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatalf("read policy: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse policy: %v", err)
	}
	doc["budgets"].(map[string]any)["run_retention_days"] = 0
	out, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal policy: %v", err)
	}
	if err := os.WriteFile(policyPath, out, 0o644); err != nil {
		t.Fatalf("write policy: %v", err)
	}
	mkRuns("q")
	if warnings := SweepRuns(root); len(warnings) != 0 {
		t.Fatalf("disabled SweepRuns warnings = %v", warnings)
	}
	for _, id := range []string{"run_q1", "run_q2", "run_q3"} {
		if !runExists(t, root, id) {
			t.Fatalf("disabled sweep deleted %s", id)
		}
	}
}

// TestCollectTriggersSweep verifies a successful collect runs the retention
// sweep, pruning old non-kept dirs project-wide.
func TestCollectTriggersSweep(t *testing.T) {
	root, item := initProject(t)
	// Three old collected runs for one fabricated skill: the oldest is
	// prunable once the collect-time sweep runs.
	for i, id := range []string{"run_old1", "run_old2", "run_old3"} {
		writeSweepRun(t, root, id, map[string]any{
			"work_item_id": item.ID, "skill": "ox-agent/specify", "status": "collected",
			"stage": "specification", "created_at": oldAt(i + 1),
		})
	}
	run, err := Dispatch(context.Background(), root, item, DispatchRequest{Skill: "specify", Stage: "specification"})
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	writeOutput(t, root, run.RunID, validOutput("specify"))
	collected, _, err := Collect(root, run.RunID)
	if err != nil {
		t.Fatalf("Collect() error = %v", err)
	}
	if len(collected.SweepWarnings) != 0 {
		t.Fatalf("collect sweep warnings = %v", collected.SweepWarnings)
	}
	if runExists(t, root, "run_old1") || runExists(t, root, "run_old2") {
		t.Fatal("collect did not sweep the prunable run dirs")
	}
	// The fresh collected run and the newest fabricated run are the
	// latest-2 per (work item, skill) — both survive.
	if !runExists(t, root, "run_old3") || !runExists(t, root, run.RunID) {
		t.Fatal("collect sweep deleted a keep-set run")
	}
}
