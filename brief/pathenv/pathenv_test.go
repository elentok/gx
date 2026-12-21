package pathenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLookPathIn(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	for _, dir := range []string{first, second} {
		if err := os.WriteFile(filepath.Join(dir, "tool"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fallback := func(string) (string, error) { return "from-fallback", nil }

	if got, _ := LookPathIn([]string{"HOME=/x"}, fallback)("tool"); got != "from-fallback" {
		t.Errorf("no PATH row: got %q, want the fallback result", got)
	}
	got, err := LookPathIn([]string{"PATH=" + first}, fallback)("tool")
	if err != nil || got != filepath.Join(first, "tool") {
		t.Errorf("PATH row: got %q, %v, want the tool under the row", got, err)
	}
	if _, err := LookPathIn([]string{"PATH=" + t.TempDir()}, fallback)("tool"); err == nil {
		t.Error("a PATH row without the tool fell through to the fallback")
	}
	got, _ = LookPathIn([]string{"PATH=" + first, "PATH=" + second}, fallback)("tool")
	if got != filepath.Join(second, "tool") {
		t.Errorf("two PATH rows: got %q, want the last row's tool", got)
	}
	if row, found := PathRow([]string{"PATH=a", "PATH=b"}); !found || row != "PATH=b" {
		t.Errorf("PathRow = %q, %v, want PATH=b", row, found)
	}
}
