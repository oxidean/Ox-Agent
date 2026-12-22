package state

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"unicode"
)

// Derived read index for the event journal (ADR-0003). The journal stays
// the source of truth; runtime/events.index is a rebuildable cache that
// lets reads decode a gob snapshot of the covered prefix and parse only
// the appended tail. Every failure mode falls back to the full parse.

const indexVersion = 1

// indexMinJournalBytes is the smallest journal worth indexing; below it
// the full parse is already cheap. indexRewriteTailBytes bounds how much
// uncovered tail an index-assisted read tolerates before rebuilding.
// Both are package vars so tests can shrink them.
var (
	indexMinJournalBytes  = 32 << 10
	indexRewriteTailBytes = 64 << 10
)

// journalIndexServed counts index-assisted reads (test observability).
var journalIndexServed atomic.Int64

func init() {
	// gob cannot transmit interface values without registered concrete
	// types; these are exactly the types encoding/json produces inside
	// Event.Data.
	gob.Register("")
	gob.Register(float64(0))
	gob.Register(true)
	gob.Register([]any{})
	gob.Register(map[string]any{})
}

// indexMeta describes the journal prefix an index covers.
type indexMeta struct {
	Version       int    // must equal indexVersion
	Offset        int64  // bytes of journal covered; always ends after a '\n'
	PrefixSHA256  string // hex sha256 of journal[:Offset]
	PayloadSHA256 string // hex sha256 of the gob-encoded payload
	LineCount     int    // logical line number of the first uncovered line
	EventCount    int    // must equal len(Events)
}

// journalPayload is the gob-encoded event set inside an index; it is
// hashed separately so payload corruption is detected, not just
// journal-prefix mismatch.
type journalPayload struct {
	Events []Event
	Lines  []int
}

// indexFile is the on-disk envelope: meta plus the opaque payload bytes.
type indexFile struct {
	Meta    indexMeta
	Payload []byte
}

// loadedIndex is a verified index: meta plus the decoded payload.
type loadedIndex struct {
	Meta    indexMeta
	Payload journalPayload
}

// journalIndexPath returns the derived index path under gitignored runtime/.
func journalIndexPath(root string) string {
	return filepath.Join(root, ".ox-agent", "runtime", "events.index")
}

// coverageOf computes the index coverage boundary for journal bytes:
// covered ends immediately after the last '\n', and NextLine is the
// logical line number (under today's TrimSpace-then-Split semantics) of
// the first uncovered line. Leading blank lines trimmed by TrimSpace are
// subtracted so numbering matches the full parse exactly.
func coverageOf(data []byte) (covered int64, nextLine int) {
	covered = int64(bytes.LastIndexByte(data, '\n') + 1)
	leadTrimmed := bytes.TrimLeftFunc(data, unicode.IsSpace)
	leading := data[:len(data)-len(leadTrimmed)]
	leadLines := bytes.Count(leading, []byte{'\n'})
	coveredLines := bytes.Count(data[:covered], []byte{'\n'})
	nextLine = coveredLines + 1 - leadLines
	if nextLine < 1 {
		nextLine = 1
	}
	return covered, nextLine
}

// readIndex loads and verifies the derived index against the journal
// bytes just read. Any defect — missing file, decode error, version or
// count mismatch, prefix hash mismatch, unsorted events — returns false
// so the caller falls back to the full parse.
func readIndex(root string, data []byte) (loadedIndex, bool) {
	var file indexFile
	raw, err := os.ReadFile(journalIndexPath(root))
	if err != nil {
		return loadedIndex{}, false
	}
	if err := gob.NewDecoder(bytes.NewReader(raw)).Decode(&file); err != nil {
		return loadedIndex{}, false
	}
	m := file.Meta
	if m.Version != indexVersion || m.Offset < 0 || m.Offset > int64(len(data)) {
		return loadedIndex{}, false
	}
	sum := sha256.Sum256(data[:m.Offset])
	if hex.EncodeToString(sum[:]) != m.PrefixSHA256 {
		return loadedIndex{}, false
	}
	payloadSum := sha256.Sum256(file.Payload)
	if hex.EncodeToString(payloadSum[:]) != m.PayloadSHA256 {
		return loadedIndex{}, false
	}
	var payload journalPayload
	if err := gob.NewDecoder(bytes.NewReader(file.Payload)).Decode(&payload); err != nil {
		return loadedIndex{}, false
	}
	if m.EventCount != len(payload.Events) || len(payload.Lines) != len(payload.Events) {
		return loadedIndex{}, false
	}
	for i := range payload.Events {
		if payload.Events[i].Data != nil {
			payload.Events[i].Data = normalizeGobData(payload.Events[i].Data).(map[string]any)
		}
	}
	for i := 1; i < len(payload.Events); i++ {
		if eventOrderKey(payload.Events[i]) < eventOrderKey(payload.Events[i-1]) {
			return loadedIndex{}, false
		}
	}
	return loadedIndex{Meta: m, Payload: payload}, true
}

// parseTailEvents parses the uncovered journal tail with the same
// unmarshal/dedupe/line-number rules as parseJournal, seeded with the
// indexed entries so duplicates spanning the boundary resolve
// identically. It returns survivors in journal order (unsorted).
func parseTailEvents(tail []byte, firstLine int, seed []journalEntry) ([]journalEntry, error) {
	seen := make(map[string]journalEntry, len(seed))
	for _, e := range seed {
		if e.Event.EventID != "" {
			seen[e.Event.EventID] = e
		}
	}
	trimmed := strings.TrimRightFunc(string(tail), unicode.IsSpace)
	var out []journalEntry
	for j, line := range strings.Split(trimmed, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		lineNo := firstLine + j
		var event Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			return nil, fmt.Errorf("event journal line %d: %w", lineNo, err)
		}
		if event.EventID != "" {
			if previous, ok := seen[event.EventID]; ok {
				if !reflect.DeepEqual(previous.Event, event) {
					return nil, fmt.Errorf("event journal line %d: duplicate event id %q differs from line %d", lineNo, event.EventID, previous.Line)
				}
				continue
			}
			seen[event.EventID] = journalEntry{Event: event, Line: lineNo}
		}
		out = append(out, journalEntry{Event: event, Line: lineNo})
	}
	return out, nil
}

// mergeEntries stable-merges two orderKey-sorted entry slices, preferring
// the left (indexed) side on ties. Correct because every indexed event
// precedes every tail event in journal order.
func mergeEntries(indexed, tail []journalEntry) []journalEntry {
	out := make([]journalEntry, 0, len(indexed)+len(tail))
	i, j := 0, 0
	for i < len(indexed) && j < len(tail) {
		if eventOrderKey(tail[j].Event) < eventOrderKey(indexed[i].Event) {
			out = append(out, tail[j])
			j++
		} else {
			out = append(out, indexed[i])
			i++
		}
	}
	return append(append(out, indexed[i:]...), tail[j:]...)
}

// maybeWriteIndex persists a fresh index after a full parse when the
// journal is large enough to be worth indexing.
func maybeWriteIndex(root string, data []byte, entries []journalEntry) {
	if len(data) < indexMinJournalBytes || len(entries) == 0 {
		return
	}
	covered, nextLine := coverageOf(data)
	if covered == 0 {
		return
	}
	writeIndex(root, data, covered, nextLine, entries)
}

// writeIndex gob-encodes the index atomically (temp file + rename).
// Best-effort: every failure is swallowed — the index is a cache.
func writeIndex(root string, data []byte, covered int64, nextLine int, entries []journalEntry) {
	payload := journalPayload{
		Events: eventsOf(entries),
		Lines:  linesOf(entries),
	}
	var payloadBuf bytes.Buffer
	if err := gob.NewEncoder(&payloadBuf).Encode(payload); err != nil {
		return
	}
	prefixSum := sha256.Sum256(data[:covered])
	payloadSum := sha256.Sum256(payloadBuf.Bytes())
	file := indexFile{
		Meta: indexMeta{
			Version:       indexVersion,
			Offset:        covered,
			PrefixSHA256:  hex.EncodeToString(prefixSum[:]),
			PayloadSHA256: hex.EncodeToString(payloadSum[:]),
			LineCount:     nextLine,
			EventCount:    len(entries),
		},
		Payload: payloadBuf.Bytes(),
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(file); err != nil {
		return
	}
	dir := filepath.Dir(journalIndexPath(root))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "events.index.*")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return
	}
	if err := os.Rename(tmpName, journalIndexPath(root)); err != nil {
		os.Remove(tmpName)
	}
}

// normalizeGobData restores the empty-vs-nil distinction gob loses for
// composite values inside interface{}: a typed-nil []any or
// map[string]any can only have come from an empty composite (JSON never
// produces typed-nil composites — [] and {} decode non-nil, null decodes
// to untyped nil), so nil composites normalize back to empty ones. This
// keeps indexed events DeepEqual to full-parse events.
func normalizeGobData(v any) any {
	switch t := v.(type) {
	case []any:
		if t == nil {
			return []any{}
		}
		for i := range t {
			t[i] = normalizeGobData(t[i])
		}
		return t
	case map[string]any:
		if t == nil {
			return map[string]any{}
		}
		for k, e := range t {
			t[k] = normalizeGobData(e)
		}
		return t
	default:
		return v
	}
}

// entriesOf zips parallel event/line slices into journal entries.
func entriesOf(events []Event, lines []int) []journalEntry {
	if len(events) == 0 {
		return nil
	}
	out := make([]journalEntry, len(events))
	for i := range events {
		out[i] = journalEntry{Event: events[i], Line: lines[i]}
	}
	return out
}

// eventsOf extracts the event slice from entries, preserving nil for
// empty input (the full parse returns nil for an empty journal).
func eventsOf(entries []journalEntry) []Event {
	if len(entries) == 0 {
		return nil
	}
	out := make([]Event, len(entries))
	for i := range entries {
		out[i] = entries[i].Event
	}
	return out
}

// linesOf extracts the line slice from entries.
func linesOf(entries []journalEntry) []int {
	if len(entries) == 0 {
		return nil
	}
	out := make([]int, len(entries))
	for i := range entries {
		out[i] = entries[i].Line
	}
	return out
}
