package appctx

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// specFrontMatter models the YAML front-matter block a context file may
// open with. Only the fields the runtime reads are decoded; everything
// else passes through untouched. Lifecycle fields (status,
// superseded_by) deliberately stay out of this struct: a non-string
// status must not break covers decoding, so specLifecycle parses them
// from a generic map instead.
type specFrontMatter struct {
	Covers []string `yaml:"covers"`
}

// Spec lifecycle statuses a spec's front matter may declare. An absent
// status reads as active; invalid combinations fail open — the spec is
// treated as active and lifecycleIssue reports why.
const (
	specStatusActive     = "active"
	specStatusSuperseded = "superseded"
	specStatusRetired    = "retired"
)

// frontMatterBlock returns the raw YAML inside a file's opening
// front-matter fence, or false when the file does not open with `---`.
// The block must close with a `---` or `...` line; an unclosed fence
// reads as ordinary content, not metadata.
func frontMatterBlock(data []byte) (block string, opened, closed bool) {
	text := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
	if !strings.HasPrefix(text, "---\n") && !strings.HasPrefix(text, "---\r\n") {
		return "", false, false
	}
	var b strings.Builder
	for _, line := range strings.Split(text, "\n")[1:] {
		line = strings.TrimRight(line, "\r")
		if line == "---" || line == "..." {
			return b.String(), true, true
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String(), true, false
}

// parseCovers returns the `covers:` path globs declared in a file's YAML
// front matter, or nil when the file has no front-matter block. The block
// must open on the file's first line as `---` and close with a `---` or
// `...` line — anything else reads as ordinary content, not metadata.
// A malformed block yields no covers; collection diagnoses invalid covers.
func parseCovers(data []byte) []string {
	block, opened, closed := frontMatterBlock(data)
	if !opened || !closed {
		return nil
	}
	var fm specFrontMatter
	if err := yaml.Unmarshal([]byte(block), &fm); err != nil {
		return nil
	}
	var covers []string
	for _, glob := range fm.Covers {
		if glob = strings.TrimSpace(glob); glob != "" {
			covers = append(covers, glob)
		}
	}
	return covers
}

// coversInvalid reports whether front matter declares a malformed
// `covers` value or a value that contains no usable globs.
func coversInvalid(data []byte) bool {
	block, opened, closed := frontMatterBlock(data)
	if !opened {
		return false
	}
	if !closed {
		return hasCoversKey(block)
	}
	var fm map[string]any
	if err := yaml.Unmarshal([]byte(block), &fm); err != nil {
		return hasCoversKey(block)
	}
	raw, has := fm["covers"]
	if !has {
		return false
	}
	values, ok := raw.([]any)
	if !ok {
		return true
	}
	if len(values) == 0 {
		return true
	}
	valid := false
	for _, value := range values {
		glob, ok := value.(string)
		if !ok {
			return true
		}
		if strings.TrimSpace(glob) != "" {
			valid = true
		}
	}
	return !valid
}

func hasCoversKey(block string) bool {
	for _, line := range strings.Split(block, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "covers:") {
			return true
		}
	}
	return false
}

// specLifecycle reads the lifecycle fields (`status`, `superseded_by`)
// from a spec file's front matter. It returns the normalized status
// (specStatusActive when absent or invalid), the successor path, and an
// issue string describing invalid combinations ("" when valid). The
// parse is deliberately separate from specFrontMatter: lifecycle uses a
// generic map so a malformed status value cannot break covers decoding.
// Malformed YAML overall yields no lifecycle claim — coversInvalid owns
// that diagnostic.
func specLifecycle(data []byte) (status, supersededBy, issue string) {
	block, opened, closed := frontMatterBlock(data)
	if !opened || !closed {
		return specStatusActive, "", ""
	}
	var fm map[string]any
	if err := yaml.Unmarshal([]byte(block), &fm); err != nil {
		return specStatusActive, "", ""
	}
	rawStatus, hasStatus := fm["status"]
	rawBy, hasBy := fm["superseded_by"]
	statusValue, statusIsString := rawStatus.(string)
	byValue, byIsString := rawBy.(string)
	if !hasStatus && !hasBy {
		return specStatusActive, "", ""
	}
	if hasStatus && !statusIsString {
		return "", "", "status is not a string"
	}
	if hasBy && !byIsString {
		return "", "", "superseded_by is not a string"
	}
	switch statusValue {
	case "":
		if hasStatus {
			return "", "", "status is empty"
		}
		return "", "", "superseded_by requires status: superseded"
	case specStatusActive, specStatusRetired:
		if hasBy {
			return "", "", "superseded_by is only valid with status: superseded"
		}
		return statusValue, "", ""
	case specStatusSuperseded:
		if !hasBy || strings.TrimSpace(byValue) == "" {
			return "", "", "status: superseded requires superseded_by"
		}
		return statusValue, strings.TrimSpace(byValue), ""
	default:
		return "", "", fmt.Sprintf("unknown status %q", statusValue)
	}
}

// parseSpecLifecycle returns the spec's lifecycle status and successor.
// ok is false when the front matter declares an invalid combination —
// callers treat the spec as active and surface lifecycleIssue.
func parseSpecLifecycle(data []byte) (status, supersededBy string, ok bool) {
	s, b, issue := specLifecycle(data)
	if issue != "" {
		return "", "", false
	}
	return s, b, true
}

// lifecycleIssue returns the diagnostic for invalid lifecycle front
// matter, or "" when the declaration is valid or absent.
func lifecycleIssue(data []byte) string {
	_, _, issue := specLifecycle(data)
	return issue
}
