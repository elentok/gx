package brief

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestReadIndexSince(t *testing.T) {
	t.Parallel()
	now := time.Now()
	line := func(tool string, at time.Time, pad int) string {
		return `{"time":"` + at.Format(time.RFC3339) + `","tool":"` + tool + `","signature":"` + strings.Repeat("x", pad) + `"}` + "\n"
	}
	long := 2 << 20 // longer than the read buffer
	for _, tc := range []struct {
		name          string
		before, added string
		want          []string
	}{
		{name: "only appended lines", before: line("old", now, 0), added: line("new", now, 0), want: []string{"new"}},
		{name: "nothing appended", before: line("old", now, 0)},
		{name: "no index before", added: line("new", now, 0), want: []string{"new"}},
		{name: "huge lines", before: line("old", now, long), added: line("new", now, long), want: []string{"new"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			data := t.TempDir()
			dir := filepath.Join(data, "brief")
			path := filepath.Join(dir, indexDirName, "2026-01-01.jsonl")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			write := func(s string) {
				f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if _, err := f.WriteString(s); err != nil {
					t.Fatal(err)
				}
			}
			if tc.before != "" {
				write(tc.before)
			}
			mark := MarkIndex(data)
			write(tc.added)
			entries, err := ReadIndexSince(data, mark)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, e := range entries {
				got = append(got, e.Tool)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("tools = %v, want %v", got, tc.want)
			}
		})
	}
}

// writeIndexFile writes one index file under data, with one line per tool.
func writeIndexFile(t *testing.T, data, name string, tools ...string) string {
	t.Helper()
	path := filepath.Join(data, "brief", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, tool := range tools {
		b.WriteString(`{"tool":"` + tool + `","exit":1}` + "\n")
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func toolsOf(t *testing.T, data string) []string {
	t.Helper()
	entries, err := ReadIndex(data)
	if err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, e := range entries {
		tools = append(tools, e.Tool)
	}
	return tools
}

func TestIndex_ReadsLegacyThenDaysOldestFirst(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	writeIndexFile(t, data, "index/2026-01-02.jsonl", "c")
	writeIndexFile(t, data, "index/2026-01-01.jsonl", "b")
	writeIndexFile(t, data, legacyIndexName, "a")

	if got, want := toolsOf(t, data), []string{"a", "b", "c"}; !slices.Equal(got, want) {
		t.Errorf("tools = %v, want %v", got, want)
	}
	last, found, err := LastIndexEntry(data, func(e IndexEntry) bool { return e.Tool != "c" })
	if err != nil || !found || last.Tool != "b" {
		t.Errorf("LastIndexEntry = %q, %v, %v, want b", last.Tool, found, err)
	}
}

func TestIndex_MarkSpansDays(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	writeIndexFile(t, data, "index/2026-01-01.jsonl", "old")
	mark := MarkIndex(data)
	writeIndexFile(t, data, "index/2026-01-02.jsonl", "new")

	entries, err := ReadIndexSince(data, mark)
	if err != nil || len(entries) != 1 || entries[0].Tool != "new" {
		t.Errorf("ReadIndexSince = %v, %v, want only new", entries, err)
	}
}

func TestSweepIndex_DeletesWholeOldDays(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	dir := filepath.Join(data, "brief")
	cutoff := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	writeIndexFile(t, data, "index/2026-01-09.jsonl", "gone")
	writeIndexFile(t, data, "index/2026-01-10.jsonl", "part-old")
	legacy := writeIndexFile(t, data, legacyIndexName, "legacy")
	if err := os.Chtimes(legacy, cutoff, cutoff); err != nil {
		t.Fatal(err)
	}

	sweepIndex(dir, cutoff)
	if got, want := toolsOf(t, data), []string{"legacy", "part-old"}; !slices.Equal(got, want) {
		t.Errorf("tools = %v, want %v", got, want)
	}

	sweepIndex(dir, cutoff.Add(time.Second))
	if got, want := toolsOf(t, data), []string{"part-old"}; !slices.Equal(got, want) {
		t.Errorf("after the legacy file aged out, tools = %v, want %v", got, want)
	}
}

func TestAppendIndex_KeepsConcurrentLinesWhole(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	dir := filepath.Join(data, "brief")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const appends = 20
	var wg sync.WaitGroup
	for range appends {
		wg.Go(func() {
			if err := appendIndex(dir, indexEntry{Tool: "go-test", Signature: strings.Repeat("x", 1<<16)}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := len(toolsOf(t, data)); got != appends {
		t.Errorf("%d lines, want %d", got, appends)
	}
}
