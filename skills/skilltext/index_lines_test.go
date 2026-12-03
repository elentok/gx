package skilltext

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// maxAgentDocLineRunes keeps one search hit in an agent doc short, and its
// lines easy to edit.
const maxAgentDocLineRunes = 120

func TestAgentDocLineLength(t *testing.T) {
	docs, err := filepath.Glob("../.ai/*.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) == 0 {
		t.Fatal("no agent docs match ../.ai/*.md")
	}
	for _, rel := range docs {
		for i, line := range strings.Split(readFile(t, rel), "\n") {
			if n := utf8.RuneCountInString(line); n > maxAgentDocLineRunes {
				t.Errorf("%s:%d is %d runes, want at most %d", rel, i+1, n, maxAgentDocLineRunes)
			}
		}
	}
}
