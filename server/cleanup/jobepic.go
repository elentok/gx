package cleanup

import (
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
)

// cleanEpicPart checks a finished epic's row again and archives the epic. One
// already archived counts as removed. It takes no worktree lock: Archive takes
// its own lock, which comes before the worktree lock.
func (c *Cleanup) cleanEpicPart(row ops.CleanupCleanRow, part ops.CleanupCleanPart) (string, error) {
	dir, err := tickets.ProjectDirByName(c.d.TicketStore, row.Project)
	if err != nil {
		return "", err
	}
	epics, err := tickets.Load(dir)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(epics, func(e tickets.Epic) bool { return e.Name == part.Name }) {
		return "", nil
	}
	check, err := c.d.ArchiveDryRun(row.Project, part.Name, nil)
	if err != nil {
		return "", err
	}
	dry := check.Result
	if dry.Status != wire.TargetFits {
		return archiveRefusal(dry.Reason, dry.Message), nil
	}
	// Archiving stops the epic's Sessions, so only those the person ticked may
	// be live.
	for _, id := range dry.Sessions {
		if !slices.ContainsFunc(row.Parts, func(p ops.CleanupCleanPart) bool { return p.Kind == ops.CleanupKindChat && p.Name == id }) {
			return stayEpicChat, nil
		}
	}
	root, err := c.repoRoot(row.Project)
	if err != nil {
		return "", err
	}
	var res cleanupscan.Result
	if root != "" {
		if res, err = c.d.Scan(root); err != nil {
			return "", err
		}
	}
	_, rows, err := c.epicOwners(row.Project, res, time.Now())
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(rows, func(r *epicRow) bool { return r.Name == part.Name })
	if i < 0 {
		return stayChanged, nil
	}
	hand := strings.HasPrefix(part.Token, handToken)
	if rows[i].Untickable || (!hand && rows[i].Verdict != ops.CleanupVerdictSafe) {
		return rows[i].refusal(), nil
	}
	// Without yes, a Session that starts after the dry run makes Archive refuse
	// instead of stopping it.
	done, err := c.d.ArchiveEpic(row.Project, part.Name, len(dry.Sessions) > 0)
	if err != nil {
		return "", err
	}
	if done.Refused {
		return archiveRefusal(done.Reason, done.Message), nil
	}
	c.Invalidate()
	c.drop(row.Project)
	return "", nil
}

// archiveRefusal is why a row stayed that Archive refused.
func archiveRefusal(reason, message string) string {
	if reason == ops.ReasonCleanupQueued {
		return stayEpicActive
	}
	return message
}
