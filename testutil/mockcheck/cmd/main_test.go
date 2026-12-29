package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunExitCodes(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		code     int
		lastLine string
	}{
		{"all fail", "a: fail gap\nb: fail colour\n", 1, "mockcheck: 0 pass, 2 fail, 0 unchecked"},
		{"unchecked only", "a: unchecked empty read\n", 0, "mockcheck: 0 pass, 0 fail, 1 unchecked"},
		{"empty file", "", 1, "mockcheck: 0 pass, 0 fail, 0 unchecked"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "results.txt")
			if err := os.WriteFile(path, []byte(tc.text), 0o644); err != nil {
				t.Fatal(err)
			}
			var stdout strings.Builder
			if code := run([]string{path}, &stdout, io.Discard); code != tc.code {
				t.Errorf("exit code = %d, want %d", code, tc.code)
			}
			lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
			if got := lines[len(lines)-1]; got != tc.lastLine {
				t.Errorf("last stdout line = %q, want %q", got, tc.lastLine)
			}
		})
	}
}
