package transcript

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestSlugify_ReplacesSlashesAndDots(t *testing.T) {
	got := Slugify("/Users/david/dev/gx/main")
	want := "-Users-david-dev-gx-main"
	if got != want {
		t.Errorf("Slugify() = %q, want %q", got, want)
	}
}

func TestSlugify_DotDirectory(t *testing.T) {
	got := Slugify("/Users/david/.dotfiles")
	want := "-Users-david--dotfiles"
	if got != want {
		t.Errorf("Slugify() = %q, want %q", got, want)
	}
}

func TestSlugify_Table(t *testing.T) {
	t.Parallel()
	long := "/" + strings.Repeat("a", 250)
	// Java-style hash of long, wrapped to int32 by hand: h = h*31 + c.
	var h int32
	for _, c := range long {
		h = h*31 + int32(c)
	}
	if h < 0 {
		h = -h
	}
	longSlug := "-" + strings.Repeat("a", 199) + "-" + strconv.FormatInt(int64(h), 36)
	cases := []struct{ cwd, want string }{
		{"/Users/david/dev/gx/main", "-Users-david-dev-gx-main"},
		{"/Users/david/.local/share/gx/tickets", "-Users-david--local-share-gx-tickets"},
		{"/Users/david/dev/gx/agent-actionable-detect-item-01", "-Users-david-dev-gx-agent-actionable-detect-item-01"},
		{"/tmp/my_dir", "-tmp-my-dir"},
		{"/tmp/my dir", "-tmp-my-dir"},
		{long, longSlug},
	}
	for _, c := range cases {
		if got := Slugify(c.cwd); got != c.want {
			t.Errorf("Slugify(%.30q) = %q, want %q", c.cwd, got, c.want)
		}
	}
}

func TestLocator_DirectHitDoesNotGlob(t *testing.T) {
	t.Parallel()
	projects, cwd := t.TempDir(), t.TempDir()
	resolved, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(projects, Slugify(resolved))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "s1.jsonl")
	if err := os.WriteFile(want, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	globs := 0
	l := &Locator{ProjectsDir: projects, Cwd: cwd, SessionID: "s1",
		Glob: func(string, string) ([]string, error) { globs++; return nil, nil }}
	for range 3 {
		if got, ok, err := l.Find(); err != nil || !ok || got != want {
			t.Fatalf("Find() = %q, %v, %v; want %q", got, ok, err, want)
		}
	}
	if globs != 0 {
		t.Errorf("globs = %d, want 0", globs)
	}
}

func TestLocator_FallbackGlobsAtMostOncePerSecond(t *testing.T) {
	t.Parallel()
	projects := t.TempDir()
	other := filepath.Join(projects, "wrong-slug")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	globs := 0
	l := &Locator{ProjectsDir: projects, Cwd: t.TempDir(), SessionID: "s2",
		Now: func() time.Time { return now },
		Glob: func(dir, id string) ([]string, error) {
			globs++
			return FindByIDIn(dir, id)
		}}
	if _, ok, _ := l.Find(); ok || globs != 1 {
		t.Fatalf("first Find: ok=%v globs=%d, want not found after one glob", ok, globs)
	}
	want := filepath.Join(other, "s2.jsonl")
	if err := os.WriteFile(want, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	now = now.Add(500 * time.Millisecond)
	if _, ok, _ := l.Find(); ok || globs != 1 {
		t.Fatalf("within a second: ok=%v globs=%d, want no new glob", ok, globs)
	}
	now = now.Add(600 * time.Millisecond)
	if got, ok, _ := l.Find(); !ok || got != want || globs != 2 {
		t.Fatalf("after a second: got %q ok=%v globs=%d, want %q after a second glob", got, ok, globs, want)
	}
	if _, ok, _ := l.Find(); !ok || globs != 2 {
		t.Errorf("found path should be reused without globbing, globs=%d", globs)
	}
}

func TestPathIn_JoinsHomeSlugAndSessionID(t *testing.T) {
	got := PathIn("/home/fake", "/repo/worktree", "session-123")
	want := filepath.Join("/home/fake", ".claude", "projects", "-repo-worktree", "session-123.jsonl")
	if got != want {
		t.Errorf("PathIn() = %q, want %q", got, want)
	}
}

func writeTranscript(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

func TestLastAssistantUsage_ReturnsOnlyTheLastAssistantLine(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"user","message":{}}`,
		`{"type":"assistant","message":{"model":"claude-sonnet-5","usage":{"input_tokens":1,"cache_read_input_tokens":100,"cache_creation_input_tokens":0,"output_tokens":50}}}`,
		`{"type":"assistant","message":{"model":"claude-sonnet-5","usage":{"input_tokens":2,"cache_read_input_tokens":200000,"cache_creation_input_tokens":1000,"output_tokens":60}}}`,
	)

	usage, ok, err := LastAssistantUsage(path)
	if err != nil {
		t.Fatalf("LastAssistantUsage() error = %v", err)
	}
	if !ok {
		t.Fatal("LastAssistantUsage() ok = false, want true")
	}
	if usage.InputTokens != 2 || usage.CacheReadInputTokens != 200000 || usage.CacheCreationInputTokens != 1000 {
		t.Errorf("usage = %+v, want the last assistant line's fields, not summed across lines", usage)
	}
}

func TestReadAll_FillsTheCacheWriteSplit(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"id":"old","model":"claude-sonnet-4-5","usage":{"cache_creation_input_tokens":70}}}`,
		`{"type":"assistant","timestamp":"2026-01-01T00:00:01Z","message":{"id":"new","model":"claude-opus-5-5","usage":{"cache_creation_input_tokens":70,"cache_creation":{"ephemeral_5m_input_tokens":30,"ephemeral_1h_input_tokens":40}}}}`,
	)

	lines, _, err := ReadAll(path)
	if err != nil || len(lines) != 2 {
		t.Fatalf("ReadAll() = %d lines, error %v, want 2 lines", len(lines), err)
	}
	for i, want := range []struct{ total, write5m, write1h int }{{70, 0, 0}, {70, 30, 40}} {
		u := lines[i].Usage
		if u.CacheCreationInputTokens != want.total || u.CacheCreation5mInputTokens != want.write5m || u.CacheCreation1hInputTokens != want.write1h {
			t.Errorf("line %d usage = %+v, want %+v", i, u, want)
		}
	}
}

func TestLastAssistantReading_SkipsZeroOccupancyLineButKeepsItsModel(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"assistant","message":{"model":"claude-opus-5","usage":{"input_tokens":3,"cache_read_input_tokens":90000,"cache_creation_input_tokens":0}}}`,
		`{"type":"assistant","message":{"model":"<synthetic>","usage":{"input_tokens":0,"output_tokens":0}}}`,
	)
	usage, ok, err := LastAssistantReading(path)
	if err != nil || !ok {
		t.Fatalf("LastAssistantReading() ok=%v err=%v, want ok", ok, err)
	}
	if usage.Occupancy() != 90003 {
		t.Errorf("occupancy = %d, want the real reply's 90003", usage.Occupancy())
	}
	if usage.Model != "<synthetic>" {
		t.Errorf("model = %q, want the newest line's model", usage.Model)
	}
}

func TestLastAssistantReading_OnlyZeroLines_ZeroOccupancy(t *testing.T) {
	path := writeTranscript(t, `{"type":"assistant","message":{"model":"<synthetic>"}}`)
	usage, ok, err := LastAssistantReading(path)
	if err != nil || !ok || usage.Occupancy() != 0 {
		t.Errorf("got occupancy=%d ok=%v err=%v, want 0/true/nil", usage.Occupancy(), ok, err)
	}
	_, ok, _ = LastAssistantReading(filepath.Join(t.TempDir(), "missing.jsonl"))
	if ok {
		t.Error("missing file ok = true, want false")
	}
}

// Claude Code writes one assistant line per content block of an API response.
func TestReadAll_KeepsTheLastLineOfEachMessageID(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"assistant","timestamp":"2026-01-01T10:00:00Z","message":{"id":"msg_a","usage":{"output_tokens":1}}}`,
		`{"type":"assistant","timestamp":"2026-01-01T10:00:01Z","message":{"usage":{"output_tokens":2}}}`,
		`{"type":"assistant","timestamp":"2026-01-01T10:00:02Z","message":{"id":"msg_a","usage":{"output_tokens":3}}}`,
		`{"type":"assistant","timestamp":"2026-01-01T10:00:03Z","message":{"usage":{"output_tokens":4}}}`,
		`{"type":"assistant","timestamp":"2026-01-01T10:00:04Z","message":{"id":"msg_b","usage":{"output_tokens":5}}}`,
	)

	lines, _, err := ReadAll(path)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	var got []int
	for _, l := range lines {
		got = append(got, l.Usage.OutputTokens)
	}
	if want := []int{2, 3, 4, 5}; !slices.Equal(got, want) {
		t.Errorf("output tokens = %v, want %v", got, want)
	}
	if turns := CountTurns(lines, time.Time{}); turns.Count != 4 {
		t.Errorf("turns = %d, want 4", turns.Count)
	}
}

func turnsFixture(t *testing.T) string {
	return writeTranscript(t,
		`{"type":"user","timestamp":"2026-01-01T10:00:00Z","message":{}}`,
		`{"type":"assistant","timestamp":"2026-01-01T10:00:01Z","message":{"model":"claude-opus-5"}}`,
		`{"type":"assistant","timestamp":"2026-01-01T10:00:02Z","isSidechain":true,"message":{"model":"claude-haiku-5"}}`,
		`{"type":"assistant","timestamp":"2026-01-01T10:05:00Z","message":{"model":"claude-sonnet-5"}}`,
	)
}

// Line does not mark sidechain lines, so a subagent turn counts.
func TestReadTurns_CountsAssistantLinesAndTakesFirstModel(t *testing.T) {
	turns, ok, err := ReadTurns(turnsFixture(t), time.Time{})
	if err != nil || !ok {
		t.Fatalf("ReadTurns() ok = %v, err = %v", ok, err)
	}
	if turns.Count != 3 || turns.Model != "claude-opus-5" {
		t.Errorf("turns = %+v, want 3 turns, first model claude-opus-5", turns)
	}
}

func TestReadTurns_ResumedLaunchCountsFromSince(t *testing.T) {
	since := time.Date(2026, 1, 1, 10, 3, 0, 0, time.UTC)
	turns, ok, err := ReadTurns(turnsFixture(t), since)
	if err != nil || !ok {
		t.Fatalf("ReadTurns() ok = %v, err = %v", ok, err)
	}
	if turns.Count != 1 || turns.Model != "claude-sonnet-5" {
		t.Errorf("turns = %+v, want 1 turn on claude-sonnet-5", turns)
	}
}

// Claude Code writes a login error as a synthetic assistant line.
func TestReadTurns_SkipsSyntheticLines(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"assistant","timestamp":"2026-01-01T10:00:00Z","message":{"model":"<synthetic>"}}`,
		`{"type":"assistant","timestamp":"2026-01-01T10:00:01Z","message":{"model":"claude-opus-5"}}`,
	)
	turns, ok, err := ReadTurns(path, time.Time{})
	if err != nil || !ok {
		t.Fatalf("ReadTurns() ok = %v, err = %v", ok, err)
	}
	if turns.Count != 1 || turns.Model != "claude-opus-5" {
		t.Errorf("turns = %+v, want 1 turn on claude-opus-5", turns)
	}
}

func TestReadTurns_NoAssistantLineIsNotOK(t *testing.T) {
	path := writeTranscript(t, `{"type":"user","timestamp":"2026-01-01T10:00:00Z","message":{}}`)
	if _, ok, err := ReadTurns(path, time.Time{}); ok || err != nil {
		t.Errorf("ReadTurns() ok = %v, err = %v; want not ok, no error", ok, err)
	}
}

func TestLastAssistantUsage_NoAssistantLines_NotOK(t *testing.T) {
	path := writeTranscript(t, `{"type":"user","message":{}}`)

	_, ok, err := LastAssistantUsage(path)
	if err != nil {
		t.Fatalf("LastAssistantUsage() error = %v", err)
	}
	if ok {
		t.Error("LastAssistantUsage() ok = true, want false with no assistant lines")
	}
}

func TestLastAssistantUsage_LastLineFarBeforeInitialTailWindow_StillFound(t *testing.T) {
	lines := []string{
		`{"type":"assistant","message":{"model":"claude-sonnet-5","usage":{"input_tokens":1,"cache_read_input_tokens":42,"cache_creation_input_tokens":0,"output_tokens":1}}}`,
	}
	// Pad well past initialTailBytes so the first (smallest) tail read
	// can't possibly contain the assistant line above, forcing at least
	// one doubling pass.
	padding := strings.Repeat("x", initialTailBytes*3)
	for range 500 {
		lines = append(lines, `{"type":"user","message":{}}`+"// "+padding)
	}
	path := writeTranscript(t, lines...)

	usage, ok, err := LastAssistantUsage(path)
	if err != nil {
		t.Fatalf("LastAssistantUsage() error = %v", err)
	}
	if !ok {
		t.Fatal("LastAssistantUsage() ok = false, want true")
	}
	if usage.CacheReadInputTokens != 42 {
		t.Errorf("usage.CacheReadInputTokens = %d, want 42 (found across the doubling passes)", usage.CacheReadInputTokens)
	}
}

func TestLastAssistantUsage_NoAssistantLineAnywhere_ScansWholeFile(t *testing.T) {
	padding := strings.Repeat("x", initialTailBytes*3)
	lines := make([]string, 0, 500)
	for range 500 {
		lines = append(lines, `{"type":"user","message":{}}`+"// "+padding)
	}
	path := writeTranscript(t, lines...)

	_, ok, err := LastAssistantUsage(path)
	if err != nil {
		t.Fatalf("LastAssistantUsage() error = %v", err)
	}
	if ok {
		t.Error("LastAssistantUsage() ok = true, want false with no assistant line anywhere")
	}
}

func TestLastAssistantUsage_MissingFile_NotOKNoError(t *testing.T) {
	_, ok, err := LastAssistantUsage(filepath.Join(t.TempDir(), "missing.jsonl"))
	if err != nil {
		t.Fatalf("LastAssistantUsage() error = %v, want nil for a missing file", err)
	}
	if ok {
		t.Error("LastAssistantUsage() ok = true, want false for a missing file")
	}
}

func TestReadAll_ParsesEveryLineInOrder(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"user","timestamp":"2026-01-01T00:00:00.000Z","message":{}}`,
		`{"type":"assistant","timestamp":"2026-01-01T00:00:05.000Z","message":{"model":"claude-sonnet-5","usage":{"input_tokens":1,"cache_read_input_tokens":100,"output_tokens":50}}}`,
		`{"type":"assistant","timestamp":"2026-01-01T00:00:10.000Z","message":{"model":"claude-opus-5","usage":{"input_tokens":2,"cache_read_input_tokens":200,"output_tokens":60}}}`,
	)

	lines, ok, err := ReadAll(path)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if !ok {
		t.Fatal("ReadAll() ok = false, want true")
	}
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3", len(lines))
	}
	if lines[0].Type != "user" || lines[1].Type != "assistant" || lines[2].Type != "assistant" {
		t.Errorf("lines types = [%q %q %q], want [user assistant assistant]", lines[0].Type, lines[1].Type, lines[2].Type)
	}
	if lines[2].Usage.Model != "claude-opus-5" || lines[2].Usage.InputTokens != 2 {
		t.Errorf("lines[2].Usage = %+v, want the third line's own usage fields", lines[2].Usage)
	}
	if !lines[2].Timestamp.After(lines[0].Timestamp) {
		t.Errorf("lines[2].Timestamp = %v, want it after lines[0].Timestamp = %v", lines[2].Timestamp, lines[0].Timestamp)
	}
}

func TestReadAll_SkipsMalformedAndUntimestampedLines(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"assistant","timestamp":"2026-01-01T00:00:00.000Z","message":{"usage":{"input_tokens":1}}}`,
		`not json at all`,
		`{"type":"assistant","message":{"usage":{"input_tokens":2}}}`, // no timestamp field
		`{"type":"assistant","timestamp":"2026-01-01T00:00:05.000Z","message":{"usage":{"input_tokens":3}}}`,
	)

	lines, ok, err := ReadAll(path)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if !ok {
		t.Fatal("ReadAll() ok = false, want true")
	}
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2 (malformed/untimestamped lines skipped): %+v", len(lines), lines)
	}
	if lines[0].Usage.InputTokens != 1 || lines[1].Usage.InputTokens != 3 {
		t.Errorf("lines = %+v, want input_tokens [1 3]", lines)
	}
}

func TestReadAll_MissingFile_NotOKNoError(t *testing.T) {
	lines, ok, err := ReadAll(filepath.Join(t.TempDir(), "missing.jsonl"))
	if err != nil {
		t.Fatalf("ReadAll() error = %v, want nil for a missing file", err)
	}
	if ok || lines != nil {
		t.Errorf("ReadAll() = (%v, %v), want (nil, false) for a missing file", lines, ok)
	}
}

func TestCountCompactions_MixedTriggers(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"user","timestamp":"2026-01-01T00:00:00.000Z","message":{}}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-01-01T00:00:01.000Z","compactMetadata":{"trigger":"manual"}}`,
		`{"type":"assistant","timestamp":"2026-01-01T00:00:02.000Z","message":{"usage":{"input_tokens":1}}}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-01-01T00:00:03.000Z","compactMetadata":{"trigger":"auto"}}`,
	)

	lines, ok, err := ReadAll(path)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if !ok {
		t.Fatal("ReadAll() ok = false, want true")
	}
	if got := CountCompactions(lines); got != 2 {
		t.Errorf("CountCompactions() = %d, want 2", got)
	}

	var triggers []string
	for _, l := range lines {
		if l.IsCompactBoundary() {
			triggers = append(triggers, l.CompactTrigger)
		}
	}
	if want := []string{"manual", "auto"}; !strings.EqualFold(strings.Join(triggers, ","), strings.Join(want, ",")) {
		t.Errorf("triggers = %v, want %v", triggers, want)
	}
}

func TestCountCompactions_NoCompactionLines_Zero(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"user","timestamp":"2026-01-01T00:00:00.000Z","message":{}}`,
		`{"type":"assistant","timestamp":"2026-01-01T00:00:01.000Z","message":{"usage":{"input_tokens":1}}}`,
	)

	lines, ok, err := ReadAll(path)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if !ok {
		t.Fatal("ReadAll() ok = false, want true")
	}
	if got := CountCompactions(lines); got != 0 {
		t.Errorf("CountCompactions() = %d, want 0", got)
	}
}

func TestCountCompactionsAfter_CountsOnlyNewerBoundaries(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-01-01T00:00:01.000Z","compactMetadata":{"trigger":"auto"}}`,
		`{"type":"assistant","timestamp":"2026-01-01T00:00:02.000Z","message":{"usage":{"input_tokens":1}}}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-01-01T00:00:03.000Z","compactMetadata":{"trigger":"manual"}}`,
	)

	lines, ok, err := ReadAll(path)
	if err != nil || !ok {
		t.Fatalf("ReadAll() = (ok %v, err %v), want (true, nil)", ok, err)
	}

	since := time.Date(2026, 1, 1, 0, 0, 2, 0, time.UTC)
	if got := CountCompactionsAfter(lines, since); got != 1 {
		t.Errorf("CountCompactionsAfter(since 00:00:02) = %d, want 1", got)
	}
	if got := CountCompactionsAfter(lines, time.Date(2026, 1, 1, 0, 0, 3, 0, time.UTC)); got != 1 {
		t.Errorf("CountCompactionsAfter(since 00:00:03) = %d, want 1: a boundary stamped at since counts", got)
	}
	if got := CountCompactionsAfter(lines, time.Date(2026, 1, 1, 0, 0, 4, 0, time.UTC)); got != 0 {
		t.Errorf("CountCompactionsAfter(since 00:00:04) = %d, want 0", got)
	}
	if got := CountCompactionsAfter(lines, time.Time{}); got != 2 {
		t.Errorf("CountCompactionsAfter(zero time) = %d, want 2", got)
	}
}

func TestCountCompactionsAfter_UndatedBoundaryCounts(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"user","timestamp":"not-a-time","message":{}}`,
		`{"type":"system","subtype":"compact_boundary","compactMetadata":{"trigger":"manual"}}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"garbage","compactMetadata":{"trigger":"manual"}}`,
	)

	lines, ok, err := ReadAll(path)
	if err != nil || !ok {
		t.Fatalf("ReadAll() = (ok %v, err %v), want (true, nil)", ok, err)
	}
	if len(lines) != 2 {
		t.Fatalf("ReadAll() kept %d lines, want 2: undated boundaries kept, the undated user line dropped", len(lines))
	}
	if got := CountCompactions(lines); got != 2 {
		t.Errorf("CountCompactions() = %d, want 2", got)
	}
	if got := CountCompactionsAfter(lines, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); got != 2 {
		t.Errorf("CountCompactionsAfter() = %d, want 2: a boundary gx can't date still proves a compaction", got)
	}
}

func TestCompactionsAfter_ReadsThroughPath(t *testing.T) {
	dir := t.TempDir()
	cwd := "/repo/worktree"
	slugDir := filepath.Join(dir, ".claude", "projects", Slugify(cwd))
	if err := os.MkdirAll(slugDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	content := strings.Join([]string{
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-01-01T00:00:00.000Z","compactMetadata":{"trigger":"auto"}}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-01-01T00:00:05.000Z","compactMetadata":{"trigger":"manual"}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(slugDir, "sess-1.jsonl"), []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	count, ok, err := CompactionsAfter(dir, cwd, "sess-1", time.Date(2026, 1, 1, 0, 0, 1, 0, time.UTC))
	if err != nil || !ok {
		t.Fatalf("CompactionsAfter() = (ok %v, err %v), want (true, nil)", ok, err)
	}
	if count != 1 {
		t.Errorf("CompactionsAfter() = %d, want 1", count)
	}

	count, ok, err = CompactionsAfter(dir, "/repo/worktree", "missing-session", time.Time{})
	if err != nil {
		t.Fatalf("CompactionsAfter() error = %v, want nil for a missing file", err)
	}
	if ok || count != 0 {
		t.Errorf("CompactionsAfter() = (%d, %v), want (0, false) for a missing file", count, ok)
	}
}

func TestCompactions_ReadsThroughPath(t *testing.T) {
	dir := t.TempDir()
	cwd := "/repo/worktree"
	slugDir := filepath.Join(dir, ".claude", "projects", Slugify(cwd))
	if err := os.MkdirAll(slugDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	sessionPath := filepath.Join(slugDir, "sess-1.jsonl")
	content := strings.Join([]string{
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-01-01T00:00:00.000Z","compactMetadata":{"trigger":"manual"}}`,
		`{"type":"assistant","timestamp":"2026-01-01T00:00:01.000Z","message":{"usage":{"input_tokens":1}}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(sessionPath, []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	count, ok, err := Compactions(dir, cwd, "sess-1")
	if err != nil {
		t.Fatalf("Compactions() error = %v", err)
	}
	if !ok {
		t.Fatal("Compactions() ok = false, want true")
	}
	if count != 1 {
		t.Errorf("Compactions() = %d, want 1", count)
	}
}

func TestCompactions_MissingFile_NotOKNoError(t *testing.T) {
	count, ok, err := Compactions(t.TempDir(), "/repo/worktree", "missing-session")
	if err != nil {
		t.Fatalf("Compactions() error = %v, want nil for a missing file", err)
	}
	if ok || count != 0 {
		t.Errorf("Compactions() = (%d, %v), want (0, false) for a missing file", count, ok)
	}
}

func TestUsage_Occupancy_SumsInputSideFieldsOnly(t *testing.T) {
	u := Usage{InputTokens: 10, CacheReadInputTokens: 20000, CacheCreationInputTokens: 500, OutputTokens: 9999}
	if got, want := u.Occupancy(), 10+20000+500; got != want {
		t.Errorf("Occupancy() = %d, want %d (excluding OutputTokens)", got, want)
	}
}

func TestFirstLineTimestamp_ReturnsEarliestParseableLine(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"user","timestamp":"2026-01-01T00:00:00.000Z","message":{}}`,
		`{"type":"assistant","timestamp":"2026-01-01T00:00:05.000Z","message":{}}`,
	)

	ts, ok, err := FirstLineTimestamp(path)
	if err != nil {
		t.Fatalf("FirstLineTimestamp() error = %v", err)
	}
	if !ok {
		t.Fatal("FirstLineTimestamp() ok = false, want true")
	}
	want := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if !ts.Equal(want) {
		t.Errorf("FirstLineTimestamp() = %v, want %v", ts, want)
	}
}

func TestFirstTimestampIn_StopsReadingAfterFirstTimestamp(t *testing.T) {
	// A read past the first line fails, so reading on would surface as an error.
	r := io.MultiReader(
		strings.NewReader(`{"type":"user","timestamp":"2026-01-01T00:00:00.000Z","message":{}}`+"\n"),
		iotest.ErrReader(errors.New("read past the first line")),
	)

	ts, ok, err := firstTimestampIn(r)
	if err != nil {
		t.Fatalf("firstTimestampIn() error = %v, want nil: it read past the first timestamp", err)
	}
	if !ok || !ts.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("firstTimestampIn() = (%v, %v)", ts, ok)
	}
}

func TestFirstLineTimestamp_SkipsMalformedAndUntimestampedLeadingLines(t *testing.T) {
	path := writeTranscript(t,
		`not json at all`,
		`{"type":"user","message":{}}`, // no timestamp field
		`{"type":"assistant","timestamp":"2026-01-01T00:00:05.000Z","message":{}}`,
	)

	ts, ok, err := FirstLineTimestamp(path)
	if err != nil {
		t.Fatalf("FirstLineTimestamp() error = %v", err)
	}
	if !ok {
		t.Fatal("FirstLineTimestamp() ok = false, want true")
	}
	want := time.Date(2026, 1, 1, 0, 0, 5, 0, time.UTC)
	if !ts.Equal(want) {
		t.Errorf("FirstLineTimestamp() = %v, want %v", ts, want)
	}
}

func TestFirstLineTimestamp_MissingFile_NotOKNoError(t *testing.T) {
	ts, ok, err := FirstLineTimestamp(filepath.Join(t.TempDir(), "missing.jsonl"))
	if err != nil {
		t.Fatalf("FirstLineTimestamp() error = %v, want nil for a missing file", err)
	}
	if ok || !ts.IsZero() {
		t.Errorf("FirstLineTimestamp() = (%v, %v), want (zero, false) for a missing file", ts, ok)
	}
}

func TestElapsed_ComputesNowMinusFirstLineTimestamp(t *testing.T) {
	dir := t.TempDir()
	cwd := "/repo/worktree"
	slugDir := filepath.Join(dir, ".claude", "projects", Slugify(cwd))
	if err := os.MkdirAll(slugDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	start := time.Now().Add(-5 * time.Minute).UTC()
	sessionPath := filepath.Join(slugDir, "sess-1.jsonl")
	line := `{"type":"assistant","timestamp":"` + start.Format(time.RFC3339Nano) + `","message":{}}` + "\n"
	if err := os.WriteFile(sessionPath, []byte(line), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	elapsed, ok, err := Elapsed(dir, cwd, "sess-1")
	if err != nil {
		t.Fatalf("Elapsed() error = %v", err)
	}
	if !ok {
		t.Fatal("Elapsed() ok = false, want true")
	}
	if elapsed < 5*time.Minute || elapsed > 6*time.Minute {
		t.Errorf("Elapsed() = %v, want approximately 5m", elapsed)
	}
}

func TestElapsed_EmptyCwdOrSessionID_NotOKNoError(t *testing.T) {
	elapsed, ok, err := Elapsed(t.TempDir(), "", "sess-1")
	if err != nil || ok || elapsed != 0 {
		t.Errorf("Elapsed(\"\", ...) = (%v, %v, %v), want (0, false, nil)", elapsed, ok, err)
	}
	elapsed, ok, err = Elapsed(t.TempDir(), "/repo/worktree", "")
	if err != nil || ok || elapsed != 0 {
		t.Errorf("Elapsed(..., \"\") = (%v, %v, %v), want (0, false, nil)", elapsed, ok, err)
	}
}

func TestLastAssistantOccupancyIn_ReadsThroughPath(t *testing.T) {
	dir := t.TempDir()
	cwd := "/repo/worktree"
	slugDir := filepath.Join(dir, ".claude", "projects", Slugify(cwd))
	if err := os.MkdirAll(slugDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	sessionPath := filepath.Join(slugDir, "sess-1.jsonl")
	if err := os.WriteFile(sessionPath, []byte(`{"type":"assistant","message":{"usage":{"input_tokens":1,"cache_read_input_tokens":2,"cache_creation_input_tokens":3}}}`+"\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	occ, ok, err := LastAssistantOccupancyIn(dir, cwd, "sess-1")
	if err != nil {
		t.Fatalf("LastAssistantOccupancy() error = %v", err)
	}
	if !ok {
		t.Fatal("LastAssistantOccupancy() ok = false, want true")
	}
	if occ != 6 {
		t.Errorf("LastAssistantOccupancy() = %d, want 6", occ)
	}
}

func TestLastAssistantOccupancyIn_FindsTranscriptUnderAnotherProjectFolder(t *testing.T) {
	dir := t.TempDir()
	projects := filepath.Join(dir, ".claude", "projects")
	line := func(input int) []byte {
		return []byte(`{"type":"assistant","message":{"usage":{"input_tokens":` + strconv.Itoa(input) + `}}}` + "\n")
	}
	write := func(folder string, input int, mod time.Time) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(projects, folder), 0755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		p := filepath.Join(projects, folder, "sess-1.jsonl")
		if err := os.WriteFile(p, line(input), 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatalf("Chtimes: %v", err)
		}
	}
	now := time.Now()
	write("-old-start-dir", 11, now.Add(-time.Hour))
	write("-newer-start-dir", 22, now)

	occ, ok, err := LastAssistantOccupancyIn(dir, "/repo/checkout", "sess-1")
	if err != nil || !ok {
		t.Fatalf("LastAssistantOccupancy() = (%d, %v, %v), want ok", occ, ok, err)
	}
	if occ != 22 {
		t.Errorf("occupancy = %d, want 22 (newest match)", occ)
	}
}

func TestReadClaudeResponseObservations(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"user","timestamp":"2026-12-01T23:58:00Z","message":{}}`,
		`{"type":"assistant","timestamp":"2026-12-01T23:59:00Z","requestId":"req_1","message":{"id":"msg_1","model":"claude-sonnet-4-5","usage":{"input_tokens":10,"cache_creation_input_tokens":70,"cache_read_input_tokens":20,"output_tokens":5,"cache_creation":{"ephemeral_5m_input_tokens":30,"ephemeral_1h_input_tokens":40}}}}`,
		`{"type":"assistant","timestamp":"2026-12-02T00:01:00Z","requestId":"req_1","message":{"id":"msg_1","model":"claude-sonnet-4-5","usage":{"input_tokens":10,"cache_creation_input_tokens":70,"cache_read_input_tokens":20,"output_tokens":9}}}`,
		`{"type":"assistant","timestamp":"2026-12-02T00:02:00Z","requestId":"req_2","message":{"id":"msg_1","model":"claude-sonnet-4-5","usage":{"input_tokens":1,"output_tokens":2}}}`,
		`{"type":"assistant","timestamp":"2026-12-02T00:03:00Z","message":{"id":"msg_3","model":"m","usage":{"input_tokens":3}}}`,
		`{"type":"assistant","timestamp":"2026-12-02T00:04:00Z","requestId":"req_4","message":{"model":"m","usage":{"output_tokens":4}}}`,
		`{"type":"assistant","timestamp":"2026-12-02T00:05:00Z","message":{"model":"m","usage":{"output_tokens":5}}}`,
		`{"type":"assistant","timestamp":"2026-12-02T00:06:00Z","requestId":"req_6","message":{"id":"msg_6","model":"m"}}`,
		`{"type":"assistant","timestamp":"2026-12-02T00:07:00Z","message":{"usage":{"input_tokens":`,
	)
	got, ok, err := ReadClaudeResponseObservations(path)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	at := func(s string) time.Time {
		ts, _ := time.Parse(time.RFC3339, s)
		return ts
	}
	want := []ClaudeResponseObservation{
		{"req_1", "msg_1", "", Usage{Model: "claude-sonnet-4-5", At: at("2026-12-01T23:59:00Z"), InputTokens: 10, OutputTokens: 5, CacheReadInputTokens: 20, CacheCreationInputTokens: 70, CacheCreation5mInputTokens: 30, CacheCreation1hInputTokens: 40}},
		{"req_1", "msg_1", "", Usage{Model: "claude-sonnet-4-5", At: at("2026-12-02T00:01:00Z"), InputTokens: 10, OutputTokens: 9, CacheReadInputTokens: 20, CacheCreationInputTokens: 70}},
		{"req_2", "msg_1", "", Usage{Model: "claude-sonnet-4-5", At: at("2026-12-02T00:02:00Z"), InputTokens: 1, OutputTokens: 2}},
		{"", "msg_3", "", Usage{Model: "m", At: at("2026-12-02T00:03:00Z"), InputTokens: 3}},
		{"req_4", "", "", Usage{Model: "m", At: at("2026-12-02T00:04:00Z"), OutputTokens: 4}},
		{"", "", "", Usage{Model: "m", At: at("2026-12-02T00:05:00Z"), OutputTokens: 5}},
	}
	if !slices.Equal(got, want) {
		t.Errorf("observations = %+v\nwant %+v", got, want)
	}
}

func TestReadClaudeResponseObservations_MissingFile_NotOKNoError(t *testing.T) {
	got, ok, err := ReadClaudeResponseObservations(filepath.Join(t.TempDir(), "nope.jsonl"))
	if len(got) != 0 || ok || err != nil {
		t.Errorf("got %v ok=%v err=%v", got, ok, err)
	}
}
