package brief

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReadIndexSince(t *testing.T) {
	t.Parallel()
	now := time.Now()
	line := func(tool string, at time.Time, pad int) string {
		return `{"time":"` + at.Format(time.RFC3339) + `","tool":"` + tool + `","signature":"` + strings.Repeat("x", pad) + `"}` + "\n"
	}
	expired := line("expired", now.Add(-2*Retention), 0)
	// Longer than the first tail read, so the lookup has to widen it.
	long := 3 * indexTailBytes
	for _, tc := range []struct {
		name          string
		before, added string
		swept         bool // old lines are dropped after the mark is taken
		want          []string
	}{
		{name: "only appended lines", before: line("old", now, 0), added: line("new", now, 0), want: []string{"new"}},
		{name: "nothing appended", before: line("old", now, 0)},
		{name: "no index before", added: line("new", now, 0), want: []string{"new"}},
		{name: "huge lines", before: line("old", now, long), added: line("new", now, long), want: []string{"new"}},
		{name: "swept meanwhile", before: expired + line("old", now, 0), added: line("new", now, 0), swept: true, want: []string{"new"}},
		{name: "marked line swept", before: expired, added: line("new", now, 0), swept: true, want: []string{"new"}},
		{name: "unfinished line", before: line("old", now, 0) + `{"tool":`, added: `"new"}` + "\n", want: []string{"new"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			data := t.TempDir()
			dir := filepath.Join(data, "brief")
			path := filepath.Join(dir, indexName)
			if err := os.MkdirAll(dir, 0o755); err != nil {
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
			if tc.swept {
				sweepIndex(dir, now.Add(-Retention))
			}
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
