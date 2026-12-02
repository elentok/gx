package skilltext

import (
	"strings"
	"testing"
)

// A ticket writer reads writer.md alone, so it stays small and self-contained.
func TestToTicketsWriterFile(t *testing.T) {
	const maxBytes = 14000
	if got := len(readFile(t, "gx-to-tickets/writer.md")); got > maxBytes {
		t.Errorf("gx-to-tickets/writer.md has %d bytes, want at most %d", got, maxBytes)
	}
	checkAnchors(t, "gx-to-tickets/writer.md",
		"<ticket-template>", "</ticket-template>", "`pnpm exec <bin>`", "`rg <pattern>", "`fd <name>`", "`proc-cap`")
	if !strings.Contains(readFile(t, "gx-to-tickets/SKILL.md"), "](writer.md)") {
		t.Error("gx-to-tickets/SKILL.md does not link writer.md")
	}
}
