package skilltext

import (
	"strings"
	"testing"
)

// The main session and a writer each read only their own files, so each stays
// small.
func TestToTicketsFileSizes(t *testing.T) {
	for name, maxBytes := range map[string]int{"SKILL.md": 17000, "publishing.md": 12000, "writer.md": 14000} {
		if got := len(readFile(t, "gx-to-tickets/"+name)); got > maxBytes {
			t.Errorf("gx-to-tickets/%s has %d bytes, want at most %d", name, got, maxBytes)
		}
	}
}

// A ticket writer reads writer.md alone, so it is self-contained.
func TestToTicketsWriterFile(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/writer.md",
		"<ticket-template>", "</ticket-template>", "`pnpm exec <bin>`", "`rg <pattern>", "`fd <name>`", "`proc-cap`")
	if !strings.Contains(readFile(t, "gx-to-tickets/SKILL.md"), "](writer.md)") {
		t.Error("gx-to-tickets/SKILL.md does not link writer.md")
	}
}
