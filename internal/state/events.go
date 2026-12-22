// Package state manages the project event journal and work-item records
// under .ox-agent/.
package state

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Event is one entry in the .ox-agent/state/events.ndjson journal.
type Event struct {
	SchemaVersion int            `json:"schema_version"`
	EventID       string         `json:"event_id"`
	Timestamp     string         `json:"timestamp"`
	Type          string         `json:"type"`
	WorkItemID    string         `json:"work_item_id,omitempty"`
	Actor         string         `json:"actor"`
	Data          map[string]any `json:"data,omitempty"`
}

// journalEntry pairs a surviving journal event with the 1-based logical
// line number of its first occurrence — the pair the derived index
// stores and merge operations carry together.
type journalEntry struct {
	Event Event
	Line  int
}

// journalParse is the result of parsing journal bytes: the surviving
// events plus the coverage bookkeeping a derived index needs.
type journalParse struct {
	Events   []Event
	Lines    []int // first-occurrence logical line per Events[i]
	Covered  int64 // bytes covered, always ending after a '\n'
	NextLine int   // logical line number of the first uncovered line
}

// journalMemoEntry caches one successful journal read keyed by file stat.
type journalMemoEntry struct {
	size    int64
	mtimeNS int64
	events  []Event
}

// journalMemo memoizes ReadEvents results per process, keyed by absolute
// journal path. Stat-keyed entries catch external appends; Append deletes
// its entry explicitly. Only successes are stored; hits return clones.
var journalMemo sync.Map // journalPath -> journalMemoEntry

// journalMemoServed counts memo hits (test observability).
var journalMemoServed atomic.Int64

// journalPath returns the project event journal path.
func journalPath(root string) string {
	return filepath.Join(root, ".ox-agent", "state", "events.ndjson")
}

// Append journals event to the project's append-only event journal,
// stamping schema_version, event_id, and timestamp.
func Append(root string, event Event) error {
	event.SchemaVersion = 1
	event.EventID = fmt.Sprintf("evt_%d_%06x", time.Now().UnixMilli(), rand.Uint64N(1<<24))
	event.Timestamp = time.Now().UTC().Format(time.RFC3339)
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encoding lifecycle event: %w", err)
	}
	file, err := os.OpenFile(journalPath(root), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("opening event journal: %w", err)
	}
	defer file.Close()
	if _, err := file.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("appending lifecycle event: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("syncing event journal: %w", err)
	}
	journalMemo.Delete(journalPath(root))
	return nil
}

// ReadEvents parses unique entries in the project event journal in timestamp
// order. The journal merges with the union driver across branches, which can
// interleave appends and repeat identical event IDs; readers sort by recorded
// timestamp and ignore identical repeats. Conflicting events with the same ID
// are malformed. A missing journal reads as empty; malformed lines report
// their line number.
//
// Reads are served from a verified derived index (runtime/events.index)
// plus a per-process memo when available; every failure mode falls back
// to the full parse below, which remains the semantic source of truth.
func ReadEvents(root string) ([]Event, error) {
	jpath := journalPath(root)
	if st, err := os.Stat(jpath); err == nil {
		if v, ok := journalMemo.Load(jpath); ok {
			if e, ok := v.(journalMemoEntry); ok && e.size == st.Size() && e.mtimeNS == st.ModTime().UnixNano() {
				journalMemoServed.Add(1)
				return slices.Clone(e.events), nil
			}
		}
	} else if os.IsNotExist(err) {
		journalMemo.Delete(jpath)
		return nil, nil
	}

	data, err := os.ReadFile(jpath)
	if err != nil {
		if os.IsNotExist(err) {
			journalMemo.Delete(jpath)
			return nil, nil
		}
		return nil, fmt.Errorf("reading event journal: %w", err)
	}

	var events []Event
	if idx, ok := readIndex(root, data); ok {
		indexed := entriesOf(idx.Payload.Events, idx.Payload.Lines)
		tail, err := parseTailEvents(data[idx.Meta.Offset:], idx.Meta.LineCount, indexed)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(tail, func(i, j int) bool {
			return eventOrderKey(tail[i].Event) < eventOrderKey(tail[j].Event)
		})
		merged := mergeEntries(indexed, tail)
		events = eventsOf(merged)
		journalIndexServed.Add(1)
		if int64(len(data))-idx.Meta.Offset > int64(indexRewriteTailBytes) {
			covered, nextLine := coverageOf(data)
			writeIndex(root, data, covered, nextLine, merged)
		}
	} else {
		parsed, err := parseJournal(data)
		if err != nil {
			return nil, err
		}
		events = parsed.Events
		maybeWriteIndex(root, data, entriesOf(parsed.Events, parsed.Lines))
	}

	if st, err := os.Stat(jpath); err == nil {
		journalMemo.Store(jpath, journalMemoEntry{
			size:    st.Size(),
			mtimeNS: st.ModTime().UnixNano(),
			events:  slices.Clone(events),
		})
	}
	return events, nil
}

// parseJournal is the full-parse reference implementation: it reads,
// parses, dedupes, and stable-sorts journal bytes exactly as ReadEvents
// always has, and additionally reports the coverage bookkeeping a derived
// index stores (covered bytes through the last newline, the logical line
// number of the first uncovered line, and each survivor's first-occurrence
// line).
func parseJournal(data []byte) (journalParse, error) {
	var out journalParse
	out.Covered, out.NextLine = coverageOf(data)

	seen := make(map[string]journalEntry)
	for i, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var event Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			return journalParse{}, fmt.Errorf("event journal line %d: %w", i+1, err)
		}
		if event.EventID != "" {
			if previous, ok := seen[event.EventID]; ok {
				if !reflect.DeepEqual(previous.Event, event) {
					return journalParse{}, fmt.Errorf("event journal line %d: duplicate event id %q differs from line %d", i+1, event.EventID, previous.Line)
				}
				continue
			}
			seen[event.EventID] = journalEntry{Event: event, Line: i + 1}
		}
		out.Events = append(out.Events, event)
		out.Lines = append(out.Lines, i+1)
	}
	entries := entriesOf(out.Events, out.Lines)
	sort.SliceStable(entries, func(i, j int) bool {
		return eventOrderKey(entries[i].Event) < eventOrderKey(entries[j].Event)
	})
	out.Events = eventsOf(entries)
	out.Lines = linesOf(entries)
	return out, nil
}

// eventOrderKey returns a millisecond ordering key for an event. The
// millisecond value embedded in evt_<millis>_<suffix> ids is the primary
// key so same-second events order by creation sequence rather than by
// journal position after a union merge; the second-precision timestamp is
// the fallback for events without a parseable id.
func eventOrderKey(event Event) int64 {
	if rest, ok := strings.CutPrefix(event.EventID, "evt_"); ok {
		if i := strings.IndexByte(rest, '_'); i > 0 {
			if ms, err := strconv.ParseInt(rest[:i], 10, 64); err == nil {
				return ms
			}
		}
	}
	if t, err := time.Parse(time.RFC3339, event.Timestamp); err == nil {
		return t.UnixMilli()
	}
	return 0
}
