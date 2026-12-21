package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/oxidean/Ox-Agent/internal/project"
)

// SweepRuns prunes runtime/runs/ directories older than the project's
// budgets.run_retention_days window, except runs a keep-set rule protects.
// It is best-effort by contract: problems surface as warnings and never
// fail the caller — the event journal remains the durable audit trail.
func SweepRuns(root string) []string {
	policy, err := project.LoadPolicy(root)
	if err != nil {
		return []string{fmt.Sprintf("run retention: loading policy: %v", err)}
	}
	days := policy.RunRetentionWindow()
	if days <= 0 {
		return nil
	}
	return sweepRuns(root, days, time.Now().UTC())
}

// sweepRuns deletes run dirs whose CreatedAt is older than the retention
// window and which no keep-set rule protects. Runs with unparseable or
// missing run.json are kept — the sweep never guesses at ownership.
func sweepRuns(root string, retentionDays int, now time.Time) []string {
	if retentionDays <= 0 {
		return nil
	}
	entries, err := os.ReadDir(runsDir(root))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []string{fmt.Sprintf("run retention: listing runs: %v", err)}
	}
	var runs []*Run
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		run, err := LoadRun(root, entry.Name())
		if err != nil {
			continue
		}
		runs = append(runs, run)
	}
	keep := retentionKeepSet(runs)
	cutoff := now.AddDate(0, 0, -retentionDays)
	var warnings []string
	for _, run := range runs {
		if keep[run.Dir] {
			continue
		}
		created, err := time.Parse(time.RFC3339, run.CreatedAt)
		if err != nil || !created.Before(cutoff) {
			continue
		}
		if err := os.RemoveAll(run.Dir); err != nil {
			warnings = append(warnings, fmt.Sprintf("run retention: removing %s: %v", run.RunID, err))
		}
	}
	return warnings
}

// retentionKeepSet computes the run dirs the sweep must never delete:
//
//   - pending/retry runs — undispatched or unresolved work;
//   - the latest run per (work_item_id, skill, stage) — collectedSkills
//     decides stage advancement from it;
//   - the latest run per (work_item_id, pipeline, step) — pipeline.Progress
//     decides step status from it;
//   - the latest two collected runs per (work_item_id, skill) with an
//     output.json on disk — exactly the set appctx's prior_outputs can
//     reference, so a compiled packet never points at a pruned dir.
//
// "Latest" uses laterRun ordering, matching collectedSkills and
// pipeline.Progress. The keep set is keyed by run directory so a run.json
// whose run_id disagrees with its directory still maps to the dir scanned.
func retentionKeepSet(runs []*Run) map[string]bool {
	keep := map[string]bool{}
	latestSkillStage := map[string]*Run{}
	latestPipeStep := map[string]*Run{}
	collectedBySkill := map[string][]*Run{}
	for _, run := range runs {
		if run.Status == "pending" || run.Status == "retry" {
			keep[run.Dir] = true
		}
		key := run.WorkItemID + "|" + run.Skill + "|" + run.Stage
		if laterRun(run, latestSkillStage[key]) {
			latestSkillStage[key] = run
		}
		if run.Pipeline != "" && run.StepID != "" {
			key := run.WorkItemID + "|" + run.Pipeline + "|" + run.StepID
			if laterRun(run, latestPipeStep[key]) {
				latestPipeStep[key] = run
			}
		}
		if run.Status == "collected" {
			if _, err := os.Stat(filepath.Join(run.Dir, "output.json")); err == nil {
				key := run.WorkItemID + "|" + run.Skill
				collectedBySkill[key] = append(collectedBySkill[key], run)
			}
		}
	}
	for _, run := range latestSkillStage {
		keep[run.Dir] = true
	}
	for _, run := range latestPipeStep {
		keep[run.Dir] = true
	}
	for _, group := range collectedBySkill {
		var top [2]*Run
		for _, run := range group {
			switch {
			case top[0] == nil || laterRun(run, top[0]):
				top[1], top[0] = top[0], run
			case top[1] == nil || laterRun(run, top[1]):
				top[1] = run
			}
		}
		for _, run := range top {
			if run != nil {
				keep[run.Dir] = true
			}
		}
	}
	return keep
}
