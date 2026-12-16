package skilltext

import "testing"

// shellOutputLimit is the cap on what an agent's shell call returns. A doc
// above it reaches a subagent that prints it as a short preview.
const shellOutputLimit = 30000

func TestAgentDocsFitShellOutput(t *testing.T) {
	for _, rel := range []string{
		"../.ai/index.md",
		"../.ai/packages.md",
		"../.ai/packages-server.md",
		"gx-local-tracker.md",
		"gx-tracker-epics.md",
		"gx-tracker-follow-ups.md",
		"gx-tracker-forking.md",
		"gx-tracker-frontmatter.md",
		"gx-tracker-maps.md",
		"gx-tracker-questions.md",
		"gx-tracker-repair.md",
	} {
		if n := len(readFile(t, rel)); n >= shellOutputLimit {
			t.Errorf("%s is %d bytes, want under %d", rel, n, shellOutputLimit)
		}
	}
}
