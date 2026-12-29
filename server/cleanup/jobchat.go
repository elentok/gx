package cleanup

import (
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
)

// cleanChatPart checks a chat or Design session again and removes it, which
// stops an Idle one first. The folder it worked in is not touched. One already
// gone counts as removed. It takes no worktree lock, as it removes no worktree
// or branch itself.
func (c *Cleanup) cleanChatPart(project string, part ops.CleanupCleanPart) (string, error) {
	sessions, err := c.sessions()
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(sessions, func(s wire.SessionInfo) bool { return s.ID == part.Name })
	if i < 0 {
		return "", nil
	}
	s := sessions[i]
	if s.Queue || s.FixOf != "" || s.Flow == string(tickets.FlowTriage) {
		return stayNotYet, nil
	}
	root, err := c.repoRoot(project)
	if err != nil {
		return "", err
	}
	var res cleanupscan.Result
	if root != "" {
		if res, err = c.d.Scan(root); err != nil {
			return "", err
		}
	}
	now := time.Now()
	since, verdict, reason := judgeChat(rowFacts{sessions: sessions, starred: c.d.IsStarred, now: now, scans: res.Worktrees}, s)
	hand := strings.HasPrefix(part.Token, handToken)
	switch {
	// judgeChat calls a starred chat "your call" even while it works.
	case verdict == "" || (s.Status.State != wire.SessionExited && s.Status.State != wire.SessionIdle && s.Status.State != wire.SessionBlocked):
		return stayWorking, nil
	case now.Sub(since) < quietAfter:
		return usedRecently, nil
	case !hand && verdict != ops.CleanupVerdictSafe:
		return reason, nil
	}
	if s.Design && !hand {
		// A Design session of an epic row goes only with a Safe row. The row
		// need not be listed: a live session hides it.
		_, rows, err := c.epicOwners(project, res, now)
		if err != nil {
			return "", err
		}
		if i := slices.IndexFunc(rows, func(r *epicRow) bool {
			return r.Verdict != ops.CleanupVerdictSafe && slices.Contains(r.addresses, oneoff.EpicAddress(s.Ticket))
		}); i >= 0 {
			return rows[i].refusal(), nil
		}
	}
	removed, err := c.d.RemoveSession(s.ID, s.Status.State != wire.SessionExited)
	if err != nil {
		return "", err
	}
	if removed.Refused {
		return removed.Message, nil
	}
	return "", nil
}
