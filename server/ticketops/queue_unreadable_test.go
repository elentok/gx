package ticketops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets"
)

// A Queue agent is no sessions-dir session, so its block reaches the report
// through its run's watch.
// Large: a queue agent is no sessions-dir session, so only a live run shows its unreadable dialog reaching the follow-up report.
func TestUnreadableBlock_QueueAgentPromptWithNoCardIsFiled(t *testing.T) {
	t.Parallel()
	gate, release := servertest.GateDwell()
	defer release()
	a := startAskedQueueAgent(t, true, gate, func(c *server.Config) {
		c.Settings.RecoverySettings.FollowUps = "proj:stuck"
		c.BlockReportDelay = 300 * time.Millisecond
	})
	a.permissionCard(t)
	// The same agent moves on to a dialog gx reads no card from.
	home := a.h.Env("HOME")
	conv := a.conversation(t)
	for _, c := range []agentfake.Control{
		{Action: agentfake.ActionFinish},
		{Action: agentfake.ActionBlock, Dialog: []string{strings.Repeat("─", 70), " Pick a model"}},
	} {
		if err := agentfake.SendTUIControl(home, conv, c); err != nil {
			t.Fatal(err)
		}
	}
	epic := filepath.Join(a.h.TicketStore, "proj", "stuck")
	var body string
	servertest.WaitFor(t, 30*time.Second, "the follow-up", func() bool {
		for _, tk := range tickets.LoadEpicAt(epic).Tickets {
			raw, _ := os.ReadFile(tk.Path)
			body = string(raw)
		}
		return strings.Contains(body, "- session: "+a.session+"\n")
	})
	if !strings.Contains(body, "- dialog title line: Pick a model\n") {
		t.Errorf("follow-up = %s", body)
	}
}
