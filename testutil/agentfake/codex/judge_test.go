package codex

import (
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/testutil/agentfake"
)

// The server would take a Judge's rate_limits as a newer sample than a seeded one.
func TestCodex_AJudgeTurnLeavesNoUsageSample(t *testing.T) {
	home := t.TempDir()
	server := `mcp_servers.gx_judge={command="/bin/gx",args=["judge-mcp"],required=true,env={}}`
	p := startCodex(t, home, "judge-usage-1", append(slices.Clone(judgeLaunchArgs), "-c", server, argPrompt)...)
	p.waitOut("state=idle")
	p.send(agentfake.Control{Action: agentfake.ActionFinish})
	p.send(agentfake.Control{Action: agentfake.ActionExit})
	if err := <-p.done; err != nil {
		t.Fatalf("fakecodex: %v\n%s", err, p.out.String())
	}

	sample, ok, err := codexsession.LatestUsageIn(home, p.cwd, "judge-usage-1")
	if err != nil || ok {
		t.Errorf("usage sample = %+v, ok = %v, err = %v, want none", sample, ok, err)
	}
	if raw := string(mustRead(t, rolloutFiles(t, home)[0])); !strings.Contains(raw, `"total_token_usage"`) {
		t.Errorf("no token counts: %s", raw)
	}
}
