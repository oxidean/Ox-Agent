package repochange

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCleanBaselineRequiresCleanGitCommit(t *testing.T) {
	root := initRepo(t, map[string]string{"tracked.txt": "initial"})
	if baseline := CleanBaseline(root); len(baseline) != 40 && len(baseline) != 64 {
		t.Fatalf("CleanBaseline() = %q, want a commit ID", baseline)
	}
	if err := os.WriteFile(filepath.Join(root, "tracked.txt"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if baseline := CleanBaseline(root); baseline != "" {
		t.Fatalf("dirty CleanBaseline() = %q, want empty", baseline)
	}
	if err := git(root, "add", "tracked.txt"); err != nil {
		t.Fatal(err)
	}
	if baseline := CleanBaseline(root); baseline != "" {
		t.Fatalf("staged CleanBaseline() = %q, want empty", baseline)
	}
	if err := os.WriteFile(filepath.Join(root, "untracked.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if baseline := CleanBaseline(root); baseline != "" {
		t.Fatalf("untracked CleanBaseline() = %q, want empty", baseline)
	}
}

func TestCleanBaselineUnavailableWithoutRepositoryOrCommit(t *testing.T) {
	root := t.TempDir()
	if baseline := CleanBaseline(root); baseline != "" {
		t.Fatalf("non-Git CleanBaseline() = %q, want empty", baseline)
	}
	if err := git(root, "init", "--quiet"); err != nil {
		t.Fatal(err)
	}
	if baseline := CleanBaseline(root); baseline != "" {
		t.Fatalf("unborn CleanBaseline() = %q, want empty", baseline)
	}
}

func TestChangedPathsIncludesTrackedUntrackedDeletesAndRenames(t *testing.T) {
	root := initRepo(t, map[string]string{
		"covered/modify.go":      "old",
		"covered/delete.go":      "delete",
		"covered/rename.go":      "rename",
		"generated/tracked.go":   "generated",
		".ox-agent/work/item.md": "work",
		".ox-agent/state/events": "state",
		".ox-agent/runtime/run":  "runtime",
		".gitignore":             "ignored/\n",
	})
	baseline := CleanBaseline(root)
	if baseline == "" {
		t.Fatal("baseline unavailable for clean repository")
	}
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("covered/modify.go", "modified")
	write("covered/committed.go", "committed")
	if err := git(root, "add", "covered/committed.go"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "-c", "user.name=Ox-Agent Test", "-c", "user.email=test@example.invalid", "commit", "--quiet", "-m", "later change"); err != nil {
		t.Fatal(err)
	}
	write("covered/staged.go", "staged")
	if err := git(root, "add", "covered/staged.go"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "covered/delete.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "covered/rename.go"), filepath.Join(root, "covered/renamed.go")); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	write("covered/untracked.go", "untracked")
	write(".ox-agent/work/new.md", "work")
	write(".ox-agent/state/new.ndjson", "state")
	write(".ox-agent/runtime/new.json", "runtime")
	write("ignored/new.bin", "ignored")
	write("generated/tracked.go", "regenerated")

	got, err := ChangedPaths(root, baseline)
	if err != nil {
		t.Fatalf("ChangedPaths() error = %v", err)
	}
	want := []string{
		"covered/committed.go",
		"covered/delete.go",
		"covered/modify.go",
		"covered/rename.go",
		"covered/renamed.go",
		"covered/staged.go",
		"covered/untracked.go",
		"generated/tracked.go",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChangedPaths() = %v, want %v", got, want)
	}
}

func TestChangedPathsUsesProjectRelativePathsInNestedWorktree(t *testing.T) {
	repo := initRepo(t, map[string]string{
		"root.go":                        "initial",
		"project/internal/tracked.go":    "initial",
		"project/.ox-agent/work/item.md": "work",
	})
	project := filepath.Join(repo, "project")
	baseline := CleanBaseline(project)
	if baseline == "" {
		t.Fatal("baseline unavailable for clean nested project")
	}
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(project, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("internal/tracked.go", "changed")
	write("internal/new.go", "untracked")
	write(".ox-agent/work/item.md", "changed work")
	write(".ox-agent/work/new.md", "untracked work")
	if err := os.WriteFile(filepath.Join(repo, "root.go"), []byte("changed outside project"), 0o644); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(repo, "sibling")
	if err := os.MkdirAll(sibling, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sibling, "untracked.go"), []byte("outside project"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := ChangedPaths(project, baseline)
	if err != nil {
		t.Fatalf("ChangedPaths() error = %v", err)
	}
	want := []string{"internal/new.go", "internal/tracked.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChangedPaths() = %v, want project-relative %v", got, want)
	}
}

func TestChangedPathsRejectsInvalidOrMissingBaseline(t *testing.T) {
	root := initRepo(t, map[string]string{"tracked.txt": "initial"})
	for _, baseline := range []string{"--help", strings.Repeat("0", 40)} {
		if _, err := ChangedPaths(root, baseline); err == nil {
			t.Errorf("ChangedPaths(%q) succeeded, want error", baseline)
		}
	}
}

func TestValidBaselineRequiresLowercaseHex(t *testing.T) {
	if validBaseline(strings.Repeat("A", 40)) {
		t.Fatal("validBaseline accepted uppercase hexadecimal")
	}
	if !validBaseline(strings.Repeat("a", 40)) {
		t.Fatal("validBaseline rejected lowercase hexadecimal")
	}
}

func initRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := git(root, "init", "--quiet"); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := git(root, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "-c", "user.name=Ox-Agent Test", "-c", "user.email=test@example.invalid", "commit", "--quiet", "-m", "initial"); err != nil {
		t.Fatal(err)
	}
	return root
}

func git(root string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}

// traceGit installs a GIT_TRACE2_EVENT sink and returns its path. Git
// appends one JSON record per event to the file; every spawned git
// process writes an "event":"start" record carrying its argv. Tests
// truncate the file immediately before the call under test so only that
// call's invocations are counted.
func traceGit(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "git-trace.json")
	t.Setenv("GIT_TRACE2_EVENT", path)
	return path
}

func resetTrace(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func gitInvocations(t *testing.T, path string) [][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var invocations [][]string
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.Contains(line, `"event":"start"`) {
			continue
		}
		var event struct {
			Argv []string `json:"argv"`
		}
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("malformed trace line %q: %v", line, err)
		}
		invocations = append(invocations, event.Argv)
	}
	return invocations
}

func TestCleanBaselineUsesSingleGitInvocation(t *testing.T) {
	root := initRepo(t, map[string]string{"tracked.txt": "initial"})
	trace := traceGit(t)
	resetTrace(t, trace)
	if baseline := CleanBaseline(root); baseline == "" {
		t.Fatal("CleanBaseline() = empty on a clean committed repo")
	}
	invocations := gitInvocations(t, trace)
	if len(invocations) != 1 {
		t.Fatalf("CleanBaseline spawned %d git processes %v, want 1", len(invocations), invocations)
	}
	if len(invocations[0]) < 2 || invocations[0][1] != "status" {
		t.Fatalf("CleanBaseline invoked %v, want a single git status call", invocations[0])
	}
}

func TestChangedPathsFastPathUsesSingleGitInvocation(t *testing.T) {
	root := initRepo(t, map[string]string{
		"covered/modify.go": "old",
		"covered/rename.go": "rename",
		".gitignore":        "ignored/\n",
	})
	baseline := CleanBaseline(root)
	if baseline == "" {
		t.Fatal("baseline unavailable for clean repository")
	}
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// All changes stay uncommitted so baseline == HEAD: the fast path.
	write("covered/modify.go", "modified")
	write("covered/new.go", "untracked")
	write("dir with space/file.go", "spaced")
	write("ignored/new.bin", "ignored")
	write(".ox-agent/work/new.md", "work")
	if err := os.Rename(filepath.Join(root, "covered/rename.go"), filepath.Join(root, "covered/renamed.go")); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "add", "-A", "covered"); err != nil {
		t.Fatal(err)
	}

	trace := traceGit(t)
	resetTrace(t, trace)
	got, err := ChangedPaths(root, baseline)
	if err != nil {
		t.Fatalf("ChangedPaths() error = %v", err)
	}
	want := []string{
		"covered/modify.go",
		"covered/new.go",
		"covered/rename.go",
		"covered/renamed.go",
		"dir with space/file.go",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChangedPaths() = %v, want %v", got, want)
	}
	invocations := gitInvocations(t, trace)
	if len(invocations) != 1 {
		t.Fatalf("ChangedPaths(fast path) spawned %d git processes %v, want 1", len(invocations), invocations)
	}
	for _, argv := range invocations {
		for _, arg := range argv {
			if arg == "ls-files" {
				t.Fatalf("ChangedPaths invoked ls-files: %v", argv)
			}
		}
	}
}

func TestChangedPathsAncestorBaselineUsesTwoGitInvocations(t *testing.T) {
	root := initRepo(t, map[string]string{
		"covered/committed.go": "old",
		"covered/revert.go":    "base",
	})
	baseline := CleanBaseline(root)
	if baseline == "" {
		t.Fatal("baseline unavailable for clean repository")
	}
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Move HEAD past the baseline, then stage a worktree-only change.
	write("covered/committed.go", "committed")
	write("covered/revert.go", "changed")
	if err := git(root, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "-c", "user.name=Ox-Agent Test", "-c", "user.email=test@example.invalid", "commit", "--quiet", "-m", "later"); err != nil {
		t.Fatal(err)
	}
	// Revert one file to its baseline content: status reports it modified
	// vs HEAD, but it is clean vs the baseline and must not appear.
	write("covered/revert.go", "base")
	write("covered/worktree.go", "worktree")
	write("covered/untracked.go", "untracked")

	trace := traceGit(t)
	resetTrace(t, trace)
	got, err := ChangedPaths(root, baseline)
	if err != nil {
		t.Fatalf("ChangedPaths() error = %v", err)
	}
	want := []string{
		"covered/committed.go",
		"covered/untracked.go",
		"covered/worktree.go",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChangedPaths() = %v, want %v", got, want)
	}
	invocations := gitInvocations(t, trace)
	if len(invocations) != 2 {
		t.Fatalf("ChangedPaths(slow path) spawned %d git processes %v, want 2", len(invocations), invocations)
	}
	sawStatus, sawDiff := false, false
	for _, argv := range invocations {
		if len(argv) < 2 {
			t.Fatalf("short git argv: %v", argv)
		}
		switch argv[1] {
		case "status":
			sawStatus = true
		case "diff":
			sawDiff = true
		case "ls-files":
			t.Fatalf("ChangedPaths invoked ls-files: %v", argv)
		}
	}
	if !sawStatus || !sawDiff {
		t.Fatalf("slow path invocations = %v, want one status and one diff", invocations)
	}
}

func TestChangedPathsNestedProjectPrefixCostsOneExtraInvocation(t *testing.T) {
	repo := initRepo(t, map[string]string{
		"root.go":                     "initial",
		"project/internal/tracked.go": "initial",
	})
	project := filepath.Join(repo, "project")
	baseline := CleanBaseline(project)
	if baseline == "" {
		t.Fatal("baseline unavailable for clean nested project")
	}
	if err := os.WriteFile(filepath.Join(project, "internal", "tracked.go"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "internal", "new.go"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}

	trace := traceGit(t)
	resetTrace(t, trace)
	got, err := ChangedPaths(project, baseline)
	if err != nil {
		t.Fatalf("ChangedPaths() error = %v", err)
	}
	want := []string{"internal/new.go", "internal/tracked.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChangedPaths() = %v, want %v", got, want)
	}
	invocations := gitInvocations(t, trace)
	// status + rev-parse --show-prefix: the prefix call is the price of
	// nested-project path translation; ls-files must never appear.
	if len(invocations) != 2 {
		t.Fatalf("nested ChangedPaths spawned %d git processes %v, want 2", len(invocations), invocations)
	}
	for _, argv := range invocations {
		for _, arg := range argv {
			if arg == "ls-files" {
				t.Fatalf("ChangedPaths invoked ls-files: %v", argv)
			}
		}
	}
}
