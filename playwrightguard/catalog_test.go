package playwrightguard

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// A long catalog line makes every search print a wall of text and makes
// parallel tickets conflict on whole entries.
const maxCatalogLine = 120

func longCatalogLines(text string) []string {
	var found []string
	for i, line := range strings.Split(text, "\n") {
		if n := utf8.RuneCountInString(line); n > maxCatalogLine {
			found = append(found, fmt.Sprintf("line %d is %d characters, over %d: wrap it into sub-bullets", i+1, n, maxCatalogLine))
		}
	}
	return found
}

func TestLongCatalogLinesCountsRunes(t *testing.T) {
	atLimit := strings.Repeat("é", maxCatalogLine)
	got := longCatalogLines(atLimit + "\n" + atLimit + "é\n")
	want := []string{"line 2 is 121 characters, over 120: wrap it into sub-bullets"}
	if !slices.Equal(got, want) {
		t.Errorf("longCatalogLines = %q, want %q", got, want)
	}
}

func TestCatalogLinesAreShort(t *testing.T) {
	data, err := os.ReadFile("../webui/e2e/CATALOG.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, msg := range longCatalogLines(string(data)) {
		t.Errorf("webui/e2e/CATALOG.md %s", msg)
	}
}
