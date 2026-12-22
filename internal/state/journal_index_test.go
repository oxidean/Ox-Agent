package state

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func journalFile(root string) string {
	return filepath.Join(root, ".ox-agent", "state", "events.ndjson")
}

func writeRawJournal(t *testing.T, root, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(journalFile(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(journalFile(root), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// eventJSON builds one journal line. dataJSON may be "" for no data.
func eventJSON(id string, ms int64, typ, dataJSON string) string {
	data := ""
	if dataJSON != "" {
		data = `,"data":` + dataJSON
	}
	return fmt.Sprintf(`{"schema_version":1,"event_id":%q,"timestamp":"2026-01-01T00:00:%02dZ","type":%q,"work_item_id":"WI-0001","actor":"test"%s}`,
		id, ms%60, typ, data)
}

func mustEvents(t *testing.T, root string) []Event {
	t.Helper()
	events, err := ReadEvents(root)
	if err != nil {
		t.Fatalf("ReadEvents: %v", err)
	}
	return events
}

func fullParse(t *testing.T, root string) []Event {
	t.Helper()
	data, err := os.ReadFile(journalFile(root))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseJournal(data)
	if err != nil {
		t.Fatalf("parseJournal: %v", err)
	}
	return parsed.Events
}

func shrinkIndexThresholds(t *testing.T) {
	t.Helper()
	oldMin, oldTail := indexMinJournalBytes, indexRewriteTailBytes
	indexMinJournalBytes, indexRewriteTailBytes = 1, 1
	t.Cleanup(func() { indexMinJournalBytes, indexRewriteTailBytes = oldMin, oldTail })
}

// TestParseJournalCoverage pins the byte/line bookkeeping the index
// depends on: covered bytes end after the last newline, and NextLine is
// the logical (post-TrimSpace) line number of the first uncovered line.
func TestParseJournalCoverage(t *testing.T) {
	e1 := eventJSON("evt_1_aa", 1, "ta", "")
	e2 := eventJSON("evt_2_bb", 2, "tb", "")
	cases := []struct {
		name      string
		content   string
		wantNext  int
		wantCount int
	}{
		{"simple trailing newline", e1 + "\n" + e2 + "\n", 3, 2},
		{"no trailing newline", e1 + "\n" + e2, 2, 2},
		{"leading blank lines", "\n\n" + e1 + "\n", 2, 1},
		{"interior blanks", e1 + "\n\n\n" + e2 + "\n", 5, 2},
		{"blank only", "\n\n\n", 1, 0},
		{"empty", "", 1, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := parseJournal([]byte(tc.content))
			if err != nil {
				t.Fatalf("parseJournal: %v", err)
			}
			wantCov := int64(strings.LastIndex(tc.content, "\n") + 1)
			if parsed.Covered != wantCov {
				t.Fatalf("Covered = %d, want %d", parsed.Covered, wantCov)
			}
			if parsed.NextLine != tc.wantNext {
				t.Fatalf("NextLine = %d, want %d", parsed.NextLine, tc.wantNext)
			}
			if len(parsed.Events) != tc.wantCount {
				t.Fatalf("events = %d, want %d", len(parsed.Events), tc.wantCount)
			}
		})
	}
}

// TestReadEventsIndexMatchesFullParse exercises the whole pipeline:
// first read builds the index, an external append forces the
// index+tail path, and the result must deep-equal a fresh full parse.
func TestReadEventsIndexMatchesFullParse(t *testing.T) {
	shrinkIndexThresholds(t)
	root := initProject(t)
	var lines []string
	for i := 0; i < 30; i++ {
		lines = append(lines, eventJSON(
			fmt.Sprintf("evt_%d_%06x", 1000+int64(i)*7, i), int64(i),
			fmt.Sprintf("type-%d", i%5),
			fmt.Sprintf(`{"arr":[%d],"empty_arr":[],"empty_obj":{},"nul":null,"s":"v%d","n":%d.5}`,
				i, i, i)))
	}
	writeRawJournal(t, root, strings.Join(lines, "\n")+"\n")

	mustEvents(t, root)
	if _, err := os.Stat(journalIndexPath(root)); err != nil {
		t.Fatalf("index not written: %v", err)
	}

	// External append — simulates another process writing the journal.
	data, _ := os.ReadFile(journalFile(root))
	data = append(data, []byte(eventJSON("evt_1_tail", 1, "tail", `{"x":[1,2]}`)+"\n")...)
	if err := os.WriteFile(journalFile(root), data, 0o644); err != nil {
		t.Fatal(err)
	}

	journalIndexServed.Store(0)
	second := mustEvents(t, root)
	if journalIndexServed.Load() == 0 {
		t.Fatal("index path not served after external append")
	}
	if !reflect.DeepEqual(second, fullParse(t, root)) {
		t.Fatal("index-path result differs from full parse")
	}
}

// TestReadEventsIndexFallbacks verifies every corrupt/stale index
// shape degrades to a correct full parse.
func TestReadEventsIndexFallbacks(t *testing.T) {
	shrinkIndexThresholds(t)
	root := initProject(t)
	content := eventJSON("evt_1_aa", 1, "one", "") + "\n" +
		eventJSON("evt_2_bb", 2, "two", `{"k":"v"}`) + "\n"
	writeRawJournal(t, root, content)
	mustEvents(t, root) // builds index

	orig, err := os.ReadFile(journalIndexPath(root))
	if err != nil {
		t.Fatalf("index missing: %v", err)
	}

	cases := map[string][]byte{
		"corrupt gob": []byte("this is not gob data at all........"),
		"empty file":  {},
		"truncated":   orig[:len(orig)/2],
		"bit flipped": func() []byte { b := append([]byte(nil), orig...); b[len(b)/2] ^= 0xff; return b }(),
	}
	// A well-formed index carrying the wrong version must also fall back.
	var wrongPayloadBuf bytes.Buffer
	wrongEvents := fullParse(t, root)
	wrongPayload := journalPayload{Events: wrongEvents, Lines: []int{1, 2}}
	if err := gob.NewEncoder(&wrongPayloadBuf).Encode(wrongPayload); err != nil {
		t.Fatal(err)
	}
	var wrongFileBuf bytes.Buffer
	wrongFile := indexFile{
		Meta: indexMeta{
			Version:       indexVersion + 1,
			Offset:        int64(len(content)),
			PrefixSHA256:  "unused",
			PayloadSHA256: "unused",
			LineCount:     3,
			EventCount:    len(wrongEvents),
		},
		Payload: wrongPayloadBuf.Bytes(),
	}
	if err := gob.NewEncoder(&wrongFileBuf).Encode(wrongFile); err != nil {
		t.Fatal(err)
	}
	cases["wrong version"] = wrongFileBuf.Bytes()
	for name, blob := range cases {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(journalIndexPath(root), blob, 0o644); err != nil {
				t.Fatal(err)
			}
			journalMemo.Delete(journalPath(root))
			got := mustEvents(t, root)
			if !reflect.DeepEqual(got, fullParse(t, root)) {
				t.Fatalf("%s: result differs from full parse", name)
			}
		})
	}

	// Prefix mismatch: rewrite journal with different content — the
	// index prefix hash no longer matches, so full parse wins.
	if err := os.WriteFile(journalIndexPath(root), orig, 0o644); err != nil {
		t.Fatal(err)
	}
	journalMemo.Delete(journalPath(root))
	mutated := strings.Replace(content, `"type":"one"`, `"type":"won"`, 1)
	writeRawJournal(t, root, mutated)
	got := mustEvents(t, root)
	if !reflect.DeepEqual(got, fullParse(t, root)) {
		t.Fatal("prefix-mismatch fallback differs from full parse")
	}
}

// TestReadEventsIndexDedupeAcrossBoundary covers union-merge repeats
// and conflicts spanning the indexed/tail boundary.
func TestReadEventsIndexDedupeAcrossBoundary(t *testing.T) {
	shrinkIndexThresholds(t)
	root := initProject(t)
	base := eventJSON("evt_100_aa", 100, "base", `{"n":1}`) + "\n"
	writeRawJournal(t, root, base)
	mustEvents(t, root) // index covers evt_100

	// Identical repeat in tail — dropped.
	data, _ := os.ReadFile(journalFile(root))
	data = append(data, []byte(base+eventJSON("evt_200_bb", 200, "new", "")+"\n")...)
	if err := os.WriteFile(journalFile(root), data, 0o644); err != nil {
		t.Fatal(err)
	}
	journalMemo.Delete(journalPath(root))
	got := mustEvents(t, root)
	if len(got) != 2 {
		t.Fatalf("dedupe across boundary: got %d events, want 2", len(got))
	}

	// Conflicting repeat in tail — error cites the indexed line (1).
	data, _ = os.ReadFile(journalFile(root))
	conflict := `{"schema_version":1,"event_id":"evt_100_aa","timestamp":"2026-01-01T00:00:01Z","type":"DIFFERENT","actor":"test"}` + "\n"
	data = append(data, []byte(conflict)...)
	if err := os.WriteFile(journalFile(root), data, 0o644); err != nil {
		t.Fatal(err)
	}
	journalMemo.Delete(journalPath(root))
	_, err := ReadEvents(root)
	if err == nil || !strings.Contains(err.Error(), "duplicate event id") {
		t.Fatalf("conflict across boundary: err = %v", err)
	}
	if !strings.Contains(err.Error(), "line 1") {
		t.Fatalf("conflict error should cite indexed line 1: %v", err)
	}
}

// TestReadEventsIndexErrorLineNumbers verifies malformed tail lines
// report the same line numbers a full parse would.
func TestReadEventsIndexErrorLineNumbers(t *testing.T) {
	shrinkIndexThresholds(t)
	root := initProject(t)
	good := eventJSON("evt_1_aa", 1, "one", "") + "\n"
	writeRawJournal(t, root, good)
	mustEvents(t, root)

	// Append blank lines then a malformed line: logical line 4.
	data, _ := os.ReadFile(journalFile(root))
	data = append(data, []byte("\n\n{not json\n")...)
	if err := os.WriteFile(journalFile(root), data, 0o644); err != nil {
		t.Fatal(err)
	}
	journalMemo.Delete(journalPath(root))
	_, err := ReadEvents(root)
	if err == nil || !strings.Contains(err.Error(), "line 4") {
		t.Fatalf("tail error line number = %v, want line 4", err)
	}
	// Full parse agrees.
	fullData, _ := os.ReadFile(journalFile(root))
	_, perr := parseJournal(fullData)
	if perr == nil || !strings.Contains(perr.Error(), "line 4") {
		t.Fatalf("parseJournal line number = %v, want line 4", perr)
	}
}

// TestReadEventsMemoization verifies stat-keyed memo hits, invalidation
// on Append and external writes, and slice independence.
func TestReadEventsMemoization(t *testing.T) {
	shrinkIndexThresholds(t)
	root := initProject(t)
	writeRawJournal(t, root, eventJSON("evt_1_aa", 1, "one", "")+"\n")

	first := mustEvents(t, root)
	journalMemoServed.Store(0)
	second := mustEvents(t, root)
	if journalMemoServed.Load() == 0 {
		t.Fatal("second read was not memo-served")
	}
	// Mutating either returned slice must not corrupt the cache: the
	// memo stores its own clone and hits return clones.
	first[0].Type = "MUTATED-FIRST"
	second[0].Type = "MUTATED-SECOND"
	third := mustEvents(t, root)
	if third[0].Type != "one" {
		t.Fatal("memo returned shared backing array")
	}

	// Append via the real path invalidates.
	ev := Event{Type: "appended", Actor: "test", Data: map[string]any{"k": "v"}}
	if err := Append(root, ev); err != nil {
		t.Fatal(err)
	}
	fourth := mustEvents(t, root)
	if len(fourth) != 2 || fourth[1].Type != "appended" {
		t.Fatalf("post-Append read = %#v", fourth)
	}

	// External write invalidates via stat key.
	data, _ := os.ReadFile(journalFile(root))
	data = append(data, []byte(eventJSON("evt_3_cc", 3, "ext", "")+"\n")...)
	if err := os.WriteFile(journalFile(root), data, 0o644); err != nil {
		t.Fatal(err)
	}
	fifth := mustEvents(t, root)
	if len(fifth) != 3 {
		t.Fatalf("post-external-append read = %d events, want 3", len(fifth))
	}
}

// TestReadEventsIndexProperty hammers the index path with randomized
// journals, tails, duplicates, and payload shapes — the result must
// always deep-equal a fresh full parse.
func TestReadEventsIndexProperty(t *testing.T) {
	shrinkIndexThresholds(t)
	rng := rand.New(rand.NewPCG(42, 7))
	payloads := []string{
		``, `{"a":1}`, `{"arr":[1,"x",true],"empty":[],"obj":{},"nul":null}`,
		`{"nested":{"deep":[{"k":"v"}]},"f":1.5}`,
	}
	for iter := 0; iter < 25; iter++ {
		root := initProject(t)
		var b strings.Builder
		seenIDs := map[string]bool{}
		mkID := func() string {
			for {
				id := fmt.Sprintf("evt_%d_%06x", rng.Int64N(5000)+1, rng.Int64N(1<<20))
				if !seenIDs[id] {
					seenIDs[id] = true
					return id
				}
			}
		}
		n := 5 + rng.IntN(30)
		for i := 0; i < n; i++ {
			if rng.IntN(10) == 0 {
				b.WriteString("\n") // interior blank line
			}
			b.WriteString(eventJSON(mkID(), int64(rng.IntN(5000)),
				fmt.Sprintf("t%d", rng.IntN(4)), payloads[rng.IntN(len(payloads))]))
			b.WriteString("\n")
		}
		writeRawJournal(t, root, b.String())

		// First read builds the index; external touch forces index path.
		mustEvents(t, root)
		data, _ := os.ReadFile(journalFile(root))
		data = append(data, []byte(eventJSON(mkID(), int64(rng.IntN(5000))+6000,
			"tail", payloads[rng.IntN(len(payloads))])+"\n")...)
		if err := os.WriteFile(journalFile(root), data, 0o644); err != nil {
			t.Fatal(err)
		}
		journalMemo.Delete(journalPath(root))

		got := mustEvents(t, root)
		want := fullParse(t, root)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("iter %d: index result != full parse\ngot:  %#v\nwant: %#v", iter, got, want)
		}
	}
}

// TestReadEventsIndexEmptyShapes: missing and empty journals behave
// exactly as before and never produce an index.
func TestReadEventsIndexEmptyShapes(t *testing.T) {
	shrinkIndexThresholds(t)
	root := initProject(t)
	if got := mustEvents(t, root); got != nil {
		t.Fatalf("missing journal: got %#v, want nil", got)
	}
	writeRawJournal(t, root, "")
	if got := mustEvents(t, root); len(got) != 0 {
		t.Fatalf("empty journal: got %#v", got)
	}
	if _, err := os.Stat(journalIndexPath(root)); !os.IsNotExist(err) {
		t.Fatal("index written for empty journal")
	}
}

// TestNormalizeGobData pins the empty-vs-nil restoration directly.
func TestNormalizeGobData(t *testing.T) {
	in := map[string]any{
		"empty_arr": []any(nil),
		"empty_obj": map[string]any(nil),
		"null":      nil,
		"nested":    []any{map[string]any{"inner": []any(nil)}},
	}
	out := normalizeGobData(in).(map[string]any)
	if !reflect.DeepEqual(out["empty_arr"], []any{}) {
		t.Fatalf("empty_arr = %#v", out["empty_arr"])
	}
	if !reflect.DeepEqual(out["empty_obj"], map[string]any{}) {
		t.Fatalf("empty_obj = %#v", out["empty_obj"])
	}
	if out["null"] != nil {
		t.Fatalf("null = %#v", out["null"])
	}
	inner := out["nested"].([]any)[0].(map[string]any)["inner"]
	if !reflect.DeepEqual(inner, []any{}) {
		t.Fatalf("nested inner = %#v", inner)
	}
}

// TestJournalIndexGobRoundTrip verifies the on-disk encoding round-trips
// events including tricky data shapes (post-normalization).
func TestJournalIndexGobRoundTrip(t *testing.T) {
	shrinkIndexThresholds(t)
	root := initProject(t)
	writeRawJournal(t, root,
		eventJSON("evt_1_aa", 1, "one", `{"arr":[],"obj":{},"nul":null,"deep":{"x":[[]]}}`)+"\n"+
			eventJSON("evt_2_bb", 2, "two", "")+"\n")
	mustEvents(t, root)

	raw, err := os.ReadFile(journalIndexPath(root))
	if err != nil {
		t.Fatal(err)
	}
	var file indexFile
	if err := gob.NewDecoder(bytes.NewReader(raw)).Decode(&file); err != nil {
		t.Fatalf("index decode: %v", err)
	}
	if file.Meta.Version != 1 || file.Meta.EventCount < 1 {
		t.Fatalf("bad meta: %#v", file.Meta)
	}
	var payload journalPayload
	if err := gob.NewDecoder(bytes.NewReader(file.Payload)).Decode(&payload); err != nil {
		t.Fatalf("payload decode: %v", err)
	}
	if len(payload.Lines) != len(payload.Events) {
		t.Fatalf("lines/events mismatch: %d vs %d", len(payload.Lines), len(payload.Events))
	}
	// Raw gob loses empty-vs-nil inside data; normalize then compare.
	for i := range payload.Events {
		if payload.Events[i].Data != nil {
			payload.Events[i].Data = normalizeGobData(payload.Events[i].Data).(map[string]any)
		}
	}
	if !reflect.DeepEqual(payload.Events, fullParse(t, root)) {
		t.Fatal("indexed events differ from full parse")
	}
}
