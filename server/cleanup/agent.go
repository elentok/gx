package cleanup

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
)

func (c *Cleanup) agentWrite(w http.ResponseWriter, r *http.Request) {
	decodeAndRun(w, r, func(req ops.CleanupWriteRequest) (wire.OneOffResult, error) {
		return c.StartAgent(req.Project)
	})
}

// StartAgent starts a one-off /gx-cleanup that advises on the project's Unclear
// rows. A repeat press while one is live is refused by the one-off's Unique key.
func (c *Cleanup) StartAgent(project string) (wire.OneOffResult, error) {
	dir, err := tickets.ProjectDirByName(c.d.TicketStore, project)
	if err != nil {
		return wire.OneOffResult{}, err
	}
	lock, _ := c.agentStarts.LoadOrStore(project, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	// The first ticket can already be creating its worktree. Refuse a repeat
	// before scanning Git, which can see the worktree's incomplete metadata.
	key := agentKey(project)
	if res, err := c.d.DuplicateOneOffRefusal(dir, key); err != nil || res.Refused {
		return res, err
	}
	rep, err := c.Report(project)
	if err != nil {
		return wire.OneOffResult{}, err
	}
	var unclear []ops.CleanupRow
	for _, row := range rep.Rows {
		if row.Verdict == ops.CleanupVerdictUnclear {
			unclear = append(unclear, row)
		}
	}
	if len(unclear) == 0 {
		return wire.OneOffResult{Refused: true, Reason: ops.ReasonCleanupNothingForAgent, Message: "no row is Unclear"}, nil
	}
	if res, refused := c.d.StartRefusal(project); refused {
		return wire.OneOffResult{Refused: true, Reason: res.Reason, Message: res.Message}, nil
	}
	return c.d.SubmitOneOff(wire.OneOffRequest{
		Prompt:  agentPrompt(project, unclear),
		Project: project,
		Name:    oneoff.Slug("cleanup-agent"),
		Type:    "prompt",
		Unique:  key,
		Notify:  true,
	})
}

// agentKey is the Unique key that marks a project's cleanup one-off.
func agentKey(project string) string { return "cleanup-agent:" + project }

func agentPrompt(project string, unclear []ops.CleanupRow) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Run /gx-cleanup for project %s, and judge only the Unclear rows listed here.\n\n", project)
	for _, row := range unclear {
		fmt.Fprintf(&b, "- %s (state %s)\n", row.ID, row.Token)
	}
	return b.String()
}
