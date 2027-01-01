// Package appctx builds the project context index and compiles work-item
// packets — the bounded context contracts handed to skills.
package appctx

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/oxidean/Ox-Agent/internal/filelock"
	"gopkg.in/yaml.v3"
)

// IndexEntry describes one context file in the index.
type IndexEntry struct {
	Path   string `yaml:"path" json:"path"`
	SHA256 string `yaml:"sha256" json:"sha256"`
	Bytes  int64  `yaml:"bytes" json:"bytes"`
	Kind   string `yaml:"kind" json:"kind"`
	// Covers carries the file's front-matter `covers:` globs — the repo
	// paths the entry governs. Only specs declare them today; collection
	// intersects a run's declared artifacts against them to detect
	// spec-governed changes that never consulted the spec.
	Covers []string `yaml:"covers,omitempty" json:"covers,omitempty"`
	// Status and SupersededBy carry a spec's lifecycle, parsed fresh by
	// SpecEntries — Build never populates them, so index.yaml stays
	// lifecycle-free and Entries remains the index view.
	Status       string `yaml:"status,omitempty" json:"status,omitempty"`
	SupersededBy string `yaml:"superseded_by,omitempty" json:"superseded_by,omitempty"`
	// LifecycleInvalid marks a spec whose lifecycle front matter failed
	// validation — SpecEntries only, never serialized into index.yaml.
	LifecycleInvalid bool `yaml:"-" json:"-"`
	// CoversInvalid marks a spec whose covers front matter failed
	// validation — SpecEntries only. Invalid covers mean coverage is
	// off for the file until fixed, matching the original CoveredSpecs
	// switch order.
	CoversInvalid bool `yaml:"-" json:"-"`
}

// Index mirrors context/index.yaml: the catalog of loadable project context.
type Index struct {
	SchemaVersion int          `yaml:"schema_version" json:"schema_version"`
	GeneratedAt   string       `yaml:"generated_at" json:"generated_at"`
	Files         []IndexEntry `yaml:"files" json:"files"`
}

// indexRoots are the .ox-agent subtrees the index catalogs.
var indexRoots = []string{"context", "discussions"}

// indexPath returns the context index file path under root.
func indexPath(root string) string {
	return filepath.Join(root, ".ox-agent", "context", "index.yaml")
}

// kindOf classifies an indexed path into its context kind.
func kindOf(rel string) string {
	switch {
	case rel == "context/project.yaml":
		return "project"
	case filepath.Dir(rel) == "context/standards" || hasPrefix(rel, "context/standards/"):
		return "standard"
	case hasPrefix(rel, "context/decisions/"):
		return "decision"
	case hasPrefix(rel, "context/specs/"):
		return "spec"
	case hasPrefix(rel, "discussions/"):
		return "discussion"
	default:
		return "other"
	}
}

// hasPrefix is filepath.ToSlash-aware strings.HasPrefix.
func hasPrefix(path, prefix string) bool {
	return len(path) > len(prefix) && path[:len(prefix)] == prefix
}

// Build scans the context roots under root and returns the index.
func Build(root string) (*Index, error) {
	base := filepath.Join(root, ".ox-agent")
	index := &Index{SchemaVersion: 1, GeneratedAt: time.Now().UTC().Format(time.RFC3339)}
	for _, dir := range indexRoots {
		rootDir := filepath.Join(base, dir)
		err := filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(base, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if rel == "context/index.yaml" {
				return nil
			}
			// Dot-prefixed paths are sentinels and OS noise, not context:
			// indexing a .gitkeep (or anything under a hidden directory)
			// would hand skills a placeholder as a standard or a thread.
			if strings.Contains("/"+rel, "/.") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			index.Files = append(index.Files, IndexEntry{
				Path:   rel,
				SHA256: hex.EncodeToString(sum[:]),
				Bytes:  info.Size(),
				Kind:   kindOf(rel),
				Covers: parseCovers(data),
			})
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	sort.Slice(index.Files, func(i, j int) bool { return index.Files[i].Path < index.Files[j].Path })
	return index, nil
}

// Write persists the index to context/index.yaml and returns the delta
// against the previous index (added, changed, removed counts).
func Write(root string, index *Index) (added, changed, removed int, err error) {
	previous, loadErr := Load(root)
	data, err := yaml.Marshal(index)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("encoding context index: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(indexPath(root)), 0o755); err != nil {
		return 0, 0, 0, err
	}
	if err := writeFileAtomically(indexPath(root), data, ".index-*.tmp"); err != nil {
		return 0, 0, 0, fmt.Errorf("writing context index: %w", err)
	}
	if loadErr != nil {
		return len(index.Files), 0, 0, nil
	}
	old := map[string]IndexEntry{}
	for _, f := range previous.Files {
		old[f.Path] = f
	}
	seen := map[string]bool{}
	for _, f := range index.Files {
		seen[f.Path] = true
		if o, ok := old[f.Path]; !ok {
			added++
		} else if o.SHA256 != f.SHA256 {
			changed++
		}
	}
	for path := range old {
		if !seen[path] {
			removed++
		}
	}
	return added, changed, removed, nil
}

func writeFileAtomically(target string, data []byte, pattern string) error {
	file, err := os.CreateTemp(filepath.Dir(target), pattern)
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if err := file.Chmod(0o644); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, target); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(target))
}

func syncDirectory(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	syncErr := dir.Sync()
	closeErr := dir.Close()
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

// Load reads context/index.yaml under root.
func Load(root string) (*Index, error) {
	data, err := os.ReadFile(indexPath(root))
	if err != nil {
		return nil, err
	}
	var index Index
	if err := yaml.Unmarshal(data, &index); err != nil {
		return nil, fmt.Errorf("parsing context index: %w", err)
	}
	return &index, nil
}

// Rebuild atomically rebuilds and writes context/index.yaml under a
// project lock. Every index writer — `context index`, init seeding,
// promote — must route through it: an unlocked Build+Write interleaves
// with promote's spec-file write and can overwrite a fresher index with
// one missing the new entry.
func Rebuild(root string) (added, changed, removed int, err error) {
	lockPath := filepath.Join(root, ".ox-agent", "runtime", "locks", "context-index.lock")
	err = filelock.With(lockPath, filelock.DefaultTimeout, func() error {
		index, berr := Build(root)
		if berr != nil {
			return berr
		}
		var werr error
		added, changed, removed, werr = Write(root, index)
		return werr
	})
	return added, changed, removed, err
}

// SpecEntries walks context/specs fresh — the same file set
// CoveredSpecs sees — parsing each file's front matter once for covers
// and lifecycle. Status is the declared lifecycle ("active" when absent
// or invalid — fail-open so a typo never silently drops coverage) and
// LifecycleInvalid marks the invalid case for audit surfaces. issues
// carries coversInvalid and lifecycleIssue diagnostics per file.
// Callers filter on Status; the context index is never consulted
// because it only refreshes on `context index`.
func SpecEntries(root string) (specs []IndexEntry, issues []string, err error) {
	specsDir := filepath.Join(root, ".ox-agent", "context", "specs")
	err = filepath.Walk(specsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(filepath.Join(root, ".ox-agent"), path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.Contains("/"+rel, "/.") {
			return nil
		}
		data, err := specFileBytes(path)
		if err != nil {
			return fmt.Errorf("reading spec %s: %w", rel, err)
		}
		entry := IndexEntry{
			Path:   rel,
			Kind:   "spec",
			Covers: parseCovers(data),
			Status: specStatusActive,
		}
		if status, supersededBy, issue := specLifecycle(data); issue != "" {
			entry.LifecycleInvalid = true
			issues = append(issues, fmt.Sprintf("%s has invalid lifecycle front matter (%s) — treated as active until fixed", rel, issue))
		} else {
			entry.Status = status
			entry.SupersededBy = supersededBy
		}
		if coversInvalid(data) {
			entry.CoversInvalid = true
			issues = append(issues, fmt.Sprintf("%s has invalid covers front matter — coverage for it is off until it is fixed", rel))
		}
		specs = append(specs, entry)
		return nil
	})
	return specs, issues, err
}

// CoveredSpecs returns the active specs' `covers:` globs plus one
// diagnostic line per file that declares a covers key but produces no
// globs, or lifecycle front matter that fails validation. Collection
// uses this instead of the stored index: the index only refreshes on
// `context index`, so index-driven coverage could miss a glob added (or
// retain one removed) since the last build. Superseded and retired specs
// no longer govern coverage; specs without covers are skipped.
func CoveredSpecs(root string) (specs []IndexEntry, issues []string, err error) {
	all, issues, err := SpecEntries(root)
	if err != nil {
		return nil, nil, err
	}
	for _, entry := range all {
		if entry.Status == specStatusActive && len(entry.Covers) > 0 && !entry.CoversInvalid {
			specs = append(specs, entry)
		}
	}
	return specs, issues, nil
}

// specFrontMatterWindow bounds how much of a spec file CoveredSpecs
// reads when the front-matter fence closes inside the head window.
const specFrontMatterWindow = 8 * 1024

// specFileBytes returns the bytes CoveredSpecs parses: the head window
// when it contains a newline-terminated closing fence, the whole file
// when it fits in the window, or a full read when the fence does not
// close inside the window (pathological large front matter). The
// newline-termination requirement keeps a fence candidate truncated at
// the window boundary from reading as a real close.
func specFileBytes(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, specFrontMatterWindow)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	head = head[:n]
	if n < specFrontMatterWindow {
		return head, nil
	}
	s := string(head)
	if strings.Contains(s, "\n---\n") || strings.Contains(s, "\n---\r\n") ||
		strings.Contains(s, "\n...\n") || strings.Contains(s, "\n...\r\n") {
		return head, nil
	}
	return os.ReadFile(path)
}

// Entries returns the index entries of one kind; loading the index fresh
// when it does not exist.
func Entries(root, kind string) ([]IndexEntry, error) {
	index, err := Load(root)
	if err != nil {
		index, err = Build(root)
		if err != nil {
			return nil, err
		}
	}
	var out []IndexEntry
	for _, f := range index.Files {
		// Stored indexes written before dotfile filtering can still carry
		// sentinel entries — filter on read too, not only at Build time.
		// ToSlash keeps the rule working on hand-edited or foreign-written
		// indexes that use backslash separators.
		p := filepath.ToSlash(f.Path)
		if f.Kind == kind && p != "context/index.yaml" && !strings.Contains("/"+p, "/.") {
			out = append(out, f)
		}
	}
	return out, nil
}
