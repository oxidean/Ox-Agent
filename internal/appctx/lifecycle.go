package appctx

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/oxidean/Ox-Agent/internal/state"
	"gopkg.in/yaml.v3"
)

// SetSpecLifecycle rewrites a spec's lifecycle front matter — status and
// superseded_by — journals the transition as spec.lifecycle, and rebuilds
// the context index. rel is the canonical context/specs/<slug>.md path.
// status must be active, superseded, or retired; supersededBy is the
// successor's canonical rel path and is required iff status is
// superseded. The file's body and unrelated front-matter keys are
// preserved byte-for-byte where the YAML round-trip allows.
//
// It returns the spec's previous effective status and the covers globs
// the transition drops from enforcement: on supersede, the old spec's
// covers not re-declared by the successor; on retire, all of them; on
// activate, none. Callers print the uncovered list as a warning — a
// dropped glob means coverage silently lapsed.
func SetSpecLifecycle(root, rel, status, supersededBy string) (from string, uncovered []string, err error) {
	if status != specStatusActive && status != specStatusSuperseded && status != specStatusRetired {
		return "", nil, fmt.Errorf("invalid lifecycle status %q — want active, superseded, or retired", status)
	}
	if status == specStatusSuperseded && supersededBy == "" {
		return "", nil, errors.New("status superseded requires a successor spec")
	}
	if status != specStatusSuperseded && supersededBy != "" {
		return "", nil, fmt.Errorf("superseded_by is only valid with status superseded, not %q", status)
	}
	rel = path.Clean(strings.ReplaceAll(rel, "\\", "/"))
	if !strings.HasPrefix(rel, "context/specs/") {
		return "", nil, fmt.Errorf("spec %q is not a context/specs path", rel)
	}
	target := filepath.Join(root, ".ox-agent", filepath.FromSlash(rel))
	data, err := os.ReadFile(target)
	if err != nil {
		return "", nil, fmt.Errorf("reading spec %s: %w", rel, err)
	}
	current, _, lifecycleOK := parseSpecLifecycle(data)
	if !lifecycleOK {
		current = specStatusActive
	}
	from = current

	oldCovers := parseCovers(data)
	switch status {
	case specStatusSuperseded:
		successorData, serr := os.ReadFile(filepath.Join(root, ".ox-agent", filepath.FromSlash(supersededBy)))
		if serr != nil {
			return "", nil, fmt.Errorf("reading successor spec %s: %w", supersededBy, serr)
		}
		successorCovers := map[string]bool{}
		for _, g := range parseCovers(successorData) {
			successorCovers[g] = true
		}
		for _, g := range oldCovers {
			if !successorCovers[g] {
				uncovered = append(uncovered, g)
			}
		}
	case specStatusRetired:
		uncovered = append(uncovered, oldCovers...)
	}

	rewritten, err := rewriteSpecLifecycle(data, status, supersededBy)
	if err != nil {
		return "", nil, fmt.Errorf("rewriting spec %s: %w", rel, err)
	}
	if err := writeSpecAtomically(target, rewritten); err != nil {
		return "", nil, err
	}
	if _, _, _, err := Rebuild(root); err != nil {
		return "", nil, err
	}
	eventData := map[string]any{"spec": rel, "from": from, "to": status}
	if supersededBy != "" {
		eventData["superseded_by"] = supersededBy
	}
	if err := state.Append(root, state.Event{
		Type:  "spec.lifecycle",
		Actor: "ox-agent",
		Data:  eventData,
	}); err != nil {
		return "", nil, fmt.Errorf("spec lifecycle updated but journaling failed: %w", err)
	}
	return from, uncovered, nil
}

// frontMatterSpan returns the byte offsets of a file's front-matter
// inner YAML block — after the opening fence line, before the closing
// fence line — plus whether the file opened and closed a block. It
// mirrors frontMatterBlock's rules (BOM tolerated, --- or ... close,
// CRLF tolerated) but reports positions so callers can splice the block
// back without touching fences or body.
func frontMatterSpan(data []byte) (start, end int, opened, closed bool) {
	off := 0
	if bytes.HasPrefix(data, []byte("\xef\xbb\xbf")) {
		off = 3
	}
	rest := data[off:]
	var openLen int
	switch {
	case bytes.HasPrefix(rest, []byte("---\n")):
		openLen = 4
	case bytes.HasPrefix(rest, []byte("---\r\n")):
		openLen = 5
	default:
		return 0, 0, false, false
	}
	start = off + openLen
	pos := start
	for pos < len(data) {
		lineEnd := bytes.IndexByte(data[pos:], '\n')
		var end int
		if lineEnd < 0 {
			end = len(data)
		} else {
			end = pos + lineEnd
		}
		line := bytes.TrimRight(data[pos:end], "\r")
		if bytes.Equal(line, []byte("---")) || bytes.Equal(line, []byte("...")) {
			return start, pos, true, true
		}
		if lineEnd < 0 {
			break
		}
		pos = end + 1
	}
	return start, len(data), true, false
}

// rewriteSpecLifecycle returns data with its lifecycle front matter set
// to status/supersededBy. An existing block is edited in place — a
// yaml.Node round-trip preserves unrelated keys' order and comments —
// and a file without front matter gains a minimal block. The body is
// never touched. An unclosed fence is an error: the file's front matter
// is already malformed and guessing would corrupt it.
func rewriteSpecLifecycle(data []byte, status, supersededBy string) ([]byte, error) {
	start, end, opened, closed := frontMatterSpan(data)
	if opened && !closed {
		return nil, errors.New("unclosed front-matter fence — fix it manually")
	}
	var inner []byte
	if opened {
		inner = data[start:end]
	}
	block, err := lifecycleBlock(inner, status, supersededBy)
	if err != nil {
		return nil, err
	}
	if opened {
		out := make([]byte, 0, len(data)-len(inner)+len(block))
		out = append(out, data[:start]...)
		out = append(out, block...)
		out = append(out, data[end:]...)
		return out, nil
	}
	var out bytes.Buffer
	out.WriteString("---\n")
	out.Write(block)
	out.WriteString("---\n\n")
	out.Write(data)
	return out.Bytes(), nil
}

// lifecycleBlock encodes the lifecycle keys as a front-matter YAML
// block. inner is the existing block's YAML (possibly empty); unrelated
// mapping keys survive the yaml.Node round-trip in order.
func lifecycleBlock(inner []byte, status, supersededBy string) ([]byte, error) {
	doc := &yaml.Node{Kind: yaml.DocumentNode}
	if len(bytes.TrimSpace(inner)) > 0 {
		if err := yaml.Unmarshal(inner, doc); err != nil {
			return nil, fmt.Errorf("parsing existing front matter: %w", err)
		}
	}
	if len(doc.Content) == 0 {
		doc.Content = []*yaml.Node{{Kind: yaml.MappingNode}}
	}
	root := doc.Content[0]
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
		root = &yaml.Node{Kind: yaml.MappingNode}
		doc.Content[0] = root
	}
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("front matter is not a YAML mapping")
	}
	mappingSet(root, "status", status)
	if supersededBy != "" {
		mappingSet(root, "superseded_by", supersededBy)
	} else {
		mappingDelete(root, "superseded_by")
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// mappingSet sets key to a string scalar on a YAML mapping node,
// updating in place or appending at the end.
func mappingSet(m *yaml.Node, key, value string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
			return
		}
	}
	m.Content = append(m.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
}

// mappingDelete removes key from a YAML mapping node.
func mappingDelete(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
}
