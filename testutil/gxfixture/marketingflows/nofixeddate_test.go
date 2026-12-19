package marketingflows

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var fixedDatePattern = regexp.MustCompile(`\btime\.Date\(|\btime\.Unix\(\s*(?:[+-]\s*)?\d|\d{4}-\d{2}-\d{2}`)

func TestNoFixedDate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   []string
	}{
		{"date call", "package sample\nvar stamp = time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)", []string{"sample.go:2: fixed date (time.Date)"}},
		{"relative offset", "now.Add(-2*time.Hour)", nil},
		{"date literal", `"2025-01-02"`, []string{"sample.go:1: fixed date (2025-01-02)"}},
		{"date layout", `"2006-01-02"`, nil},
		{"Unix literal", "time.Unix(1700000000, 0)", []string{"sample.go:1: fixed date (time.Unix)"}},
		{"Unix variable", "time.Unix(n, 0)", nil},
		{"multiline Unix literal", "package sample\nvar stamp = time.Unix(\n\t-1700000000, 0)", []string{"sample.go:2: fixed date (time.Unix)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := fixedDateViolations("sample.go", tc.source); !slices.Equal(got, tc.want) {
				t.Errorf("fixed date violations = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("marketing sources", func(t *testing.T) {
		dir := filepath.Join("..", "spec", "marketing")
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		scanned := 0
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			scanned++
			for _, violation := range fixedDateViolations(path, string(source)) {
				t.Error(violation)
			}
		}
		if scanned == 0 {
			t.Fatalf("no non-test Go files found in %s", dir)
		}
	})
}

func fixedDateViolations(name, source string) []string {
	var violations []string
	for _, match := range fixedDatePattern.FindAllStringIndex(source, -1) {
		text, _, _ := strings.Cut(source[match[0]:match[1]], "(")
		if text == "2006-01-02" {
			continue
		}
		line := 1 + strings.Count(source[:match[0]], "\n")
		violations = append(violations, fmt.Sprintf("%s:%d: fixed date (%s)", name, line, text))
	}
	return violations
}
