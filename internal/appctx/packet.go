package appctx

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/oxidean/Ox-Agent/internal/input"
	"github.com/oxidean/Ox-Agent/internal/project"
	"github.com/oxidean/Ox-Agent/internal/state"
)

// Packet is the work-item context contract handed to a skill, matching
// packet.schema.json. skill, work_item_id, context, and constraints align
// with every skill's input schema.
type Packet struct {
	SchemaVersion int           `json:"schema_version"`
	PacketID      string        `json:"packet_id"`
	CreatedAt     string        `json:"created_at"`
	WorkItemID    string        `json:"work_item_id"`
	WorkItemDir   string        `json:"work_item_dir,omitempty"`
	ArtifactsDir  string        `json:"artifacts_dir,omitempty"`
	Skill         string        `json:"skill"`
	SkillDir      string        `json:"skill_dir"`
	Stage         string        `json:"stage"`
	Context       PacketContext `json:"context"`
	Constraints   PacketLimits  `json:"constraints"`
	Output        PacketOutput  `json:"output"`
}

// PacketContext lists the project context the skill may load.
type PacketContext struct {
	Project      map[string]any `json:"project"`
	Standards    []string       `json:"standards,omitempty"`
	Decisions    []string       `json:"decisions,omitempty"`
	Specs        []string       `json:"specs,omitempty"`
	References   []string       `json:"references,omitempty"`
	PriorOutputs []PriorOutput  `json:"prior_outputs,omitempty"`
	Inputs       []PacketInput  `json:"inputs,omitempty"`
}

// PacketInput carries a human-input request (and its answer when given)
// into the packet so a re-dispatched skill sees what the human said.
type PacketInput struct {
	RequestID  string `json:"request_id"`
	Kind       string `json:"kind"`
	Question   string `json:"question"`
	Status     string `json:"status"`
	Answer     string `json:"answer,omitempty"`
	AnsweredBy string `json:"answered_by,omitempty"`
}

// PriorOutput points at a collected run's output for reuse as context.
type PriorOutput struct {
	Skill string `json:"skill"`
	RunID string `json:"run_id"`
	Path  string `json:"path"`
}

// PacketLimits bounds what the skill may spend and touch.
type PacketLimits struct {
	TokenBudget  int      `json:"token_budget"`
	AllowedPaths []string `json:"allowed_paths,omitempty"`
	MaxFixCycles int      `json:"max_fix_cycles"`
}

// PacketOutput tells the skill where its output contract and file live.
type PacketOutput struct {
	Schema string `json:"schema"`
	Path   string `json:"path"`
}

// defaultTokenBudget applies when the caller sets no explicit budget.
const defaultTokenBudget = 8000

// Compile builds the packet for invoking skill on the work item at stage.
// outputPath is the .ox-agent-relative path where the skill's output JSON is
// expected; it is empty for standalone packet compilation.
func Compile(root string, item *state.WorkItem, skill, stage string, budget int, outputPath string) (*Packet, error) {
	base := filepath.Join(root, ".ox-agent")
	skill = strings.TrimPrefix(skill, "ox-agent/")
	if _, err := os.Stat(filepath.Join(base, "skills", skill, "skill.yaml")); err != nil {
		return nil, fmt.Errorf("skill %q is not materialized in this project", skill)
	}
	settings, err := project.LoadSettings(root)
	if err != nil {
		return nil, fmt.Errorf("loading project settings: %w", err)
	}
	policy, err := project.LoadPolicy(root)
	if err != nil {
		return nil, fmt.Errorf("loading project policy: %w", err)
	}
	if budget <= 0 {
		budget = defaultTokenBudget
	}
	packet := &Packet{
		SchemaVersion: 1,
		PacketID:      fmt.Sprintf("pkt_%d_%06x", time.Now().UnixMilli(), rand.Uint64N(1<<24)),
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		WorkItemID:    item.ID,
		Skill:         "ox-agent/" + skill,
		SkillDir:      "skills/" + skill,
		Stage:         stage,
		Context: PacketContext{
			Project: map[string]any{
				"name":         settings.Project.Name,
				"test_command": settings.Project.TestCommand,
			},
		},
		Constraints: PacketLimits{
			TokenBudget:  budget,
			MaxFixCycles: policy.Budgets.MaxFixCycles,
		},
		Output: PacketOutput{
			Schema: "skills/" + skill + "/schemas/output.schema.json",
			Path:   outputPath,
		},
	}
	// Hand the skill the resolved work-item paths so it never has to derive
	// or glob them — an unexpanded "WI-0005*" glob becomes a literal-star
	// directory that breaks Windows checkouts (#52). Paths are
	// .ox-agent-relative like every other packet path.
	if item.Dir != "" {
		if rel, err := filepath.Rel(base, item.Dir); err == nil && filepath.IsLocal(rel) {
			packet.WorkItemDir = filepath.ToSlash(rel)
			packet.ArtifactsDir = filepath.ToSlash(filepath.Join(rel, "artifacts"))
		}
	}
	for _, kind := range []struct {
		kind string
		out  *[]string
	}{
		{"standard", &packet.Context.Standards},
		{"decision", &packet.Context.Decisions},
		{"other", &packet.Context.References},
	} {
		entries, err := Entries(root, kind.kind)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			*kind.out = append(*kind.out, entry.Path)
		}
	}
	// Specs list fresh rather than from the index: lifecycle status lives
	// in front matter and index.yaml only refreshes on `context index`,
	// so an index-driven list could hand a superseded spec to the packet.
	// Active specs only — retired records stay on disk for audit.
	specEntries, specIssues, err := SpecEntries(root)
	if err != nil {
		return nil, err
	}
	for _, issue := range specIssues {
		fmt.Fprintf(os.Stderr, "warning: %s\n", issue)
	}
	for _, entry := range specEntries {
		if entry.Status == specStatusActive {
			packet.Context.Specs = append(packet.Context.Specs, entry.Path)
		}
	}
	priors, err := collectedRuns(root, item.ID)
	if err != nil {
		return nil, err
	}
	packet.Context.PriorOutputs = priors
	requests, issues := input.List(root)
	if len(issues) > 0 {
		// Fail only when an unloadable file could be one of THIS item's
		// requests — an unreadable file can't declare its work item, but
		// the journal's input.requested events record durable ownership.
		// Stray corrupt files from other items warn instead of blocking
		// every dispatch in the project.
		owned, err := ownedRequestIDs(root, item.ID)
		if err != nil {
			return nil, fmt.Errorf("cannot compile packet — %w", err)
		}
		for _, issue := range issues {
			id := ""
			var ie *input.IssueError
			if errors.As(issue, &ie) {
				id = strings.TrimSuffix(ie.File, ".yaml")
			}
			if owned[id] {
				return nil, fmt.Errorf("cannot compile packet — unloadable input request for %s: %v", item.ID, issue)
			}
			fmt.Fprintf(os.Stderr, "warning: %v\n", issue)
		}
	}
	for _, r := range requests {
		if r.WorkItemID != item.ID {
			continue
		}
		switch r.Status {
		case input.StatusPending, input.StatusAnswered, input.StatusApproved, input.StatusRejected:
			packet.Context.Inputs = append(packet.Context.Inputs, PacketInput{
				RequestID:  r.RequestID,
				Kind:       r.Kind,
				Question:   r.Question,
				Status:     r.Status,
				Answer:     r.Answer,
				AnsweredBy: r.AnsweredBy,
			})
		}
	}
	_ = state.Append(root, state.Event{
		Type:       "context.compiled",
		WorkItemID: item.ID,
		Actor:      "ox-agent",
		Data:       map[string]any{"packet_id": packet.PacketID, "skill": packet.Skill, "stage": stage},
	})
	return packet, nil
}

// maxPriorsPerSkill bounds how many collected runs per skill a packet
// lists under context.prior_outputs — enough history for continuity
// without unbounded growth as retries and re-dispatches accumulate.
const maxPriorsPerSkill = 2

// priorCandidate pairs a PriorOutput with the ordering fields laterRun
// uses, so selection can rank runs before emitting the contract shape.
type priorCandidate struct {
	out       PriorOutput
	createdAt string
	runID     string
}

// laterCandidate mirrors harness.laterRun's ordering — creation time,
// then run ID — duplicated here because appctx sits below harness in the
// import graph and cannot share the comparator.
func laterCandidate(a, b priorCandidate) bool {
	if a.createdAt != b.createdAt {
		return a.createdAt > b.createdAt
	}
	return a.runID > b.runID
}

// collectedRuns lists the latest collected run outputs per skill for the
// work item: collected status only (a retry never had an applied outcome),
// an existing output.json on disk, capped at maxPriorsPerSkill per skill,
// ordered chronologically. The sweep's keep-set retains exactly this set
// so a compiled packet never references a pruned run dir.
func collectedRuns(root, workItemID string) ([]PriorOutput, error) {
	runsDir := filepath.Join(root, ".ox-agent", "runtime", "runs")
	entries, err := os.ReadDir(runsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	bySkill := map[string][]priorCandidate{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(runsDir, entry.Name(), "run.json"))
		if err != nil {
			continue
		}
		var run struct {
			WorkItemID string `json:"work_item_id"`
			Skill      string `json:"skill"`
			Status     string `json:"status"`
			CreatedAt  string `json:"created_at"`
		}
		if json.Unmarshal(data, &run) != nil || run.WorkItemID != workItemID || run.Status != "collected" {
			continue
		}
		if _, err := os.Stat(filepath.Join(runsDir, entry.Name(), "output.json")); err != nil {
			continue
		}
		bySkill[run.Skill] = append(bySkill[run.Skill], priorCandidate{
			out: PriorOutput{
				Skill: run.Skill,
				RunID: entry.Name(),
				Path:  "runtime/runs/" + entry.Name() + "/output.json",
			},
			createdAt: run.CreatedAt,
			runID:     entry.Name(),
		})
	}
	var selected []priorCandidate
	for _, candidates := range bySkill {
		sort.Slice(candidates, func(i, j int) bool { return laterCandidate(candidates[i], candidates[j]) })
		if len(candidates) > maxPriorsPerSkill {
			candidates = candidates[:maxPriorsPerSkill]
		}
		selected = append(selected, candidates...)
	}
	sort.Slice(selected, func(i, j int) bool { return laterCandidate(selected[j], selected[i]) })
	priors := make([]PriorOutput, 0, len(selected))
	for _, c := range selected {
		priors = append(priors, c.out)
	}
	return priors, nil
}

// Bytes reports the packet as indented JSON.
func (p *Packet) Bytes() ([]byte, error) {
	return json.MarshalIndent(p, "", "  ")
}

// ownedRequestIDs returns the request IDs the journal ties to this work
// item — the ownership evidence that survives even when a request file
// itself can no longer be read.
func ownedRequestIDs(root, workItemID string) (map[string]bool, error) {
	events, err := state.ReadEvents(root)
	if err != nil {
		return nil, fmt.Errorf("cannot verify input ownership — journal unreadable: %w", err)
	}
	owned := map[string]bool{}
	for _, e := range events {
		// input.scoped carries the same ownership proof for requests whose
		// work-item scope was backfilled after creation — the original
		// input.requested event for those predates scope recording.
		if (e.Type != "input.requested" && e.Type != "input.scoped") || e.WorkItemID != workItemID {
			continue
		}
		if id, ok := e.Data["request_id"].(string); ok {
			owned[id] = true
		}
	}
	return owned, nil
}
