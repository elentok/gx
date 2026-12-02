package typedprompt_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/nativerunner/typedprompt"
)

// box is a screen whose input box holds rows.
func box(rows ...string) []string {
	rule := strings.Repeat("─", 20)
	out := []string{rule, "❯ " + rows[0]}
	return append(append(out, rows[1:]...), rule)
}

func TestUnsent(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		saved string
		rows  []string
		count int
		want  bool
	}{
		"the box holds the text":    {"fix the bug", box("fix the bug", ""), 2, true},
		"the box holds its start":   {"fix the bug in the parser, then test it", box("fix the bug in the parser,"), 2, true},
		"the box holds a paste":     {"one\ntwo\nthree", box("[Pasted text #1 +2 lines]"), 2, true},
		"the person typed since":    {"fix the bug", box("fix the bug"), 3, false},
		"the box holds other text":  {"fix the bug", box("my own draft"), 2, false},
		"no input box on screen":    {"fix the bug", []string{"fix the bug"}, 2, false},
		"nothing was ever recorded": {"", box("fix the bug"), 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if tc.saved != "" {
				if err := typedprompt.Save(dir, tc.saved, 2); err != nil {
					t.Fatal(err)
				}
			}
			if got := typedprompt.Unsent(dir, tc.rows, tc.count); got != tc.want {
				t.Errorf("Unsent = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestUnsent_TornRecordIsNo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, typedprompt.File), []byte(`{"text":"fix`), 0o600); err != nil {
		t.Fatal(err)
	}
	if typedprompt.Unsent(dir, box("fix"), 0) {
		t.Error("Unsent = true for a torn record")
	}
}
