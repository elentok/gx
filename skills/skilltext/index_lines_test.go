package skilltext

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// maxIndexLineRunes keeps one search hit in the agent index short, and its
// lines easy to edit.
const maxIndexLineRunes = 120

func TestAgentIndexLineLength(t *testing.T) {
	for _, rel := range []string{"../.ai/index.md", "../.ai/packages.md"} {
		for i, line := range strings.Split(readFile(t, rel), "\n") {
			if n := utf8.RuneCountInString(line); n > maxIndexLineRunes {
				t.Errorf("%s:%d is %d runes, want at most %d", rel, i+1, n, maxIndexLineRunes)
			}
		}
	}
}
