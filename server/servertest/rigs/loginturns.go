package rigs

import (
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
)

// IsResolver reports whether p is a merge-conflict agent's turn.
func IsResolver(p *servertest.Turn) bool {
	return strings.Contains(p.Text, "gx-resolving-merge-conflicts")
}

// CommitAndClash is ticket 01's work, made to conflict on the feature branch.
func CommitAndClash(t *testing.T, f *servertest.SchedFixture, p *servertest.Turn) {
	servertest.CommitWork(t, p, "01")
	feature := f.FeatureWorktree(t)
	testutil.WriteFile(t, feature, "01.txt", "clash")
	testutil.CommitAll(t, feature, "clash")
}

// ResolveClash resolves the conflict CommitAndClash made.
func ResolveClash(t *testing.T, p *servertest.Turn) {
	testutil.WriteFile(t, p.Cwd, "01.txt", "01")
	testutil.MustGitExported(t, p.Cwd, "add", "01.txt")
	testutil.MustGitExported(t, p.Cwd, "-c", "core.editor=true", "cherry-pick", "--continue")
}

// BackgroundTaskLines are a transcript's background task launch, which holds a
// run open, and the lines that end it and the turn it wakes.
func BackgroundTaskLines() (launched, ended []string) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	notice := `{"type":"user","timestamp":"` + now + `","origin":{"kind":"task-notification"},"message":{"content":"<task-notification>\n<task-id>bg1</task-id>\n<tool-use-id>toolu_bg</tool-use-id>\n<status>completed</status>\n</task-notification>"}}`
	launched = []string{
		`{"type":"assistant","uuid":"b1","timestamp":"` + now + `","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_bg","name":"Bash","input":{"command":"sleep 60","run_in_background":true}}]}}`,
		`{"type":"user","timestamp":"` + now + `","toolUseResult":{"backgroundTaskId":"bg1"},"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_bg","content":"started"}]}}`,
	}
	ended = []string{
		strings.ReplaceAll(notice, "\n", `\n`),
		`{"type":"assistant","uuid":"a2","timestamp":"` + now + `","message":{"role":"assistant","stop_reason":"end_turn","content":[{"type":"text","text":"done"}]}}`,
	}
	return launched, ended
}
