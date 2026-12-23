package repochange

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func CleanBaseline(root string) string {
	// One porcelain v2 --branch call reports both HEAD (branch.oid) and
	// worktree cleanliness: any non-header record means dirty.
	out, err := runGit(root, "status", "--porcelain=v2", "--branch", "--untracked-files=all", "-z")
	if err != nil {
		return ""
	}
	headOID, changes, err := parseStatusV2(out)
	if err != nil || len(changes) > 0 {
		return ""
	}
	if !validBaseline(headOID) {
		return ""
	}
	return headOID
}

func ChangedPaths(root, baseline string) ([]string, error) {
	if !validBaseline(baseline) {
		return nil, fmt.Errorf("invalid Git baseline")
	}
	// One status call carries HEAD plus every worktree change and
	// untracked path. When HEAD is the baseline, status-vs-HEAD is the
	// same set diff-vs-baseline would report — the answer costs a single
	// invocation. Otherwise diff supplies tracked-since-baseline and only
	// the status's untracked records are kept: tracked status entries
	// compare against HEAD, not the baseline, so a file committed since
	// baseline then reverted to baseline content would false-positive.
	statusOut, err := runGit(root, "status", "--porcelain=v2", "--branch", "-uall", "-z", "--", ".")
	if err != nil {
		return nil, fmt.Errorf("reading worktree status: %w", err)
	}
	headOID, changes, err := parseStatusV2(statusOut)
	if err != nil {
		return nil, fmt.Errorf("parsing worktree status: %w", err)
	}
	// Porcelain paths are repository-root-relative; only status-derived
	// paths need translating to root-relative. The prefix costs a
	// subprocess for nested projects, so resolve it only when a status
	// path will actually be emitted.
	needsTranslation := headOID == baseline && len(changes) > 0
	if headOID != baseline {
		for _, change := range changes {
			if change.untracked {
				needsTranslation = true
				break
			}
		}
	}
	var prefix string
	if needsTranslation {
		p, err := worktreePrefix(root)
		if err != nil {
			return nil, err
		}
		prefix = p
	}
	toRootRelative := func(repoPath string) (string, bool) {
		if prefix == "" {
			return repoPath, true
		}
		if !strings.HasPrefix(repoPath, prefix) {
			return "", false
		}
		return strings.TrimPrefix(repoPath, prefix), true
	}
	var paths []string
	if headOID == baseline {
		for _, change := range changes {
			path, ok := toRootRelative(change.path)
			if !ok {
				return nil, fmt.Errorf("git status path %q outside project root %q", change.path, root)
			}
			paths = append(paths, path)
			// A rename may cross the project boundary: the new path is
			// in scope but the origin can live outside the prefix —
			// skip origins that do not translate rather than fail.
			if change.origPath != "" {
				if orig, ok := toRootRelative(change.origPath); ok {
					paths = append(paths, orig)
				}
			}
		}
	} else {
		diff, err := runGit(root, "diff", "--no-ext-diff", "--relative", "--name-status", "-z", "--find-renames", baseline, "--")
		if err != nil {
			return nil, fmt.Errorf("reading tracked changes since baseline: %w", err)
		}
		tracked, err := parseNameStatus(diff)
		if err != nil {
			return nil, err
		}
		paths = append(paths, tracked...)
		for _, change := range changes {
			if !change.untracked {
				continue
			}
			path, ok := toRootRelative(change.path)
			if !ok {
				return nil, fmt.Errorf("git status path %q outside project root %q", change.path, root)
			}
			paths = append(paths, path)
		}
	}
	unique := make(map[string]struct{}, len(paths))
	result := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" || path == ".." || strings.HasPrefix(path, "../") || strings.HasPrefix(path, "/") || excluded(path) {
			continue
		}
		if _, ok := unique[path]; ok {
			continue
		}
		unique[path] = struct{}{}
		result = append(result, path)
	}
	sort.Strings(result)
	return result, nil
}

// worktreePrefix returns root's path relative to the git worktree root,
// trailing slash included ("" at the root). Porcelain status paths are
// repository-root-relative, so a project nested inside a larger repo
// needs this prefix stripped to stay project-relative. A .git entry at
// root means root is itself a worktree root — the common case — and
// skips the rev-parse subprocess entirely.
func worktreePrefix(root string) (string, error) {
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		return "", nil
	}
	out, err := runGit(root, "rev-parse", "--show-prefix")
	if err != nil {
		return "", fmt.Errorf("reading worktree prefix: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// statusChange is one changed path reported by git status
// --porcelain=v2 -z. origPath carries the source path of a rename/copy
// record; untracked marks '?' records so callers can separate the
// worktree-change set from the untracked set.
type statusChange struct {
	path      string
	origPath  string
	untracked bool
}

// parseStatusV2 decodes `git status --porcelain=v2 --branch -z` output:
// NUL-separated records, `#`-prefixed headers, and per-type fixed field
// counts with the path (which may contain spaces) as the remainder.
// Rename/copy records carry their origin path in the following record.
func parseStatusV2(data []byte) (headOID string, changes []statusChange, err error) {
	records := bytes.Split(data, []byte{0})
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) == 0 {
			continue
		}
		if record[0] == '#' {
			if rest, ok := bytes.CutPrefix(record, []byte("# branch.oid ")); ok {
				headOID = string(rest)
			}
			continue
		}
		switch record[0] {
		case '?':
			if len(record) < 2 || record[1] != ' ' {
				return "", nil, fmt.Errorf("malformed Git status output")
			}
			changes = append(changes, statusChange{path: string(record[2:]), untracked: true})
		case '!':
			// Ignored entries never appear without --ignored; skip if they do.
			continue
		case '1', '2', 'u':
			// Space-separated fields between the type byte and the path
			// remainder: '1' has 7, '2' has 8 (incl. the rename score),
			// 'u' has 9.
			fields := 7
			if record[0] == '2' {
				fields = 8
			} else if record[0] == 'u' {
				fields = 9
			}
			parts := bytes.SplitN(record, []byte{' '}, fields+2)
			if len(parts) != fields+2 || len(parts[fields+1]) == 0 {
				return "", nil, fmt.Errorf("malformed Git status output")
			}
			change := statusChange{path: string(parts[fields+1])}
			if record[0] == '2' {
				if i+1 >= len(records) || len(records[i+1]) == 0 {
					return "", nil, fmt.Errorf("malformed Git status output")
				}
				i++
				change.origPath = string(records[i])
			}
			changes = append(changes, change)
		default:
			return "", nil, fmt.Errorf("malformed Git status output")
		}
	}
	return headOID, changes, nil
}

func parseNameStatus(data []byte) ([]string, error) {
	fields := bytes.Split(data, []byte{0})
	var paths []string
	for i := 0; i < len(fields); {
		if len(fields[i]) == 0 {
			i++
			continue
		}
		status := fields[i]
		i++
		count := 1
		if status[0] == 'R' || status[0] == 'C' {
			count = 2
		}
		if i+count > len(fields) || len(fields[i]) == 0 {
			return nil, fmt.Errorf("malformed Git name-status output")
		}
		for _, field := range fields[i : i+count] {
			if len(field) == 0 {
				return nil, fmt.Errorf("malformed Git name-status output")
			}
			paths = append(paths, string(field))
		}
		i += count
	}
	return paths, nil
}

func validBaseline(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	if value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func excluded(path string) bool {
	for _, prefix := range []string{".ox-agent/work/", ".ox-agent/state/", ".ox-agent/runtime/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func runGit(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
