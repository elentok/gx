package cleanup

import (
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
)

// list is the cleanup rows of every project, from the stored scans: it never
// waits for one. A project that fails carries its error, so it does not hide the
// others.
func (c *Cleanup) list() (ops.CleanupList, error) {
	dirs, err := tickets.ProjectDirs(c.d.TicketStore)
	if err != nil {
		return ops.CleanupList{}, err
	}
	sessions, err := c.sessions()
	if err != nil {
		return ops.CleanupList{}, err
	}
	list := ops.CleanupList{Projects: []ops.CleanupProject{}, Rows: []ops.CleanupRow{}}
	for _, dir := range dirs {
		project := ops.CleanupProject{Project: tickets.ProjectName(dir), State: ops.CleanupStateDone}
		rows, err := c.projectRows(&project, dir, sessions)
		if err != nil {
			project.State, project.Error = ops.CleanupStateFailed, err.Error()
		}
		list.Projects = append(list.Projects, project)
		list.Rows = append(list.Rows, rows...)
	}
	list.Job = c.jobSnapshot()
	return list, nil
}

// projectRows holds only Chat rows for a project with no repo. It does not ask
// ticketgit.ProjectRepoRoot, which calls a repo that fails to open "no repo".
// A project still waiting for its first scan has no rows.
func (c *Cleanup) projectRows(project *ops.CleanupProject, dir string, sessions []wire.SessionInfo) ([]ops.CleanupRow, error) {
	repo, err := repoPath(dir)
	if err != nil {
		return nil, err
	}
	var res cleanupscan.Result
	if repo != "" {
		s := c.peek(project.Project, repo)
		if !s.done {
			project.State = ops.CleanupStateScanning
			return nil, nil
		}
		if s.err != nil {
			return nil, s.err
		}
		res = s.res
	}
	return c.rows(project.Project, res, sessions)
}

func (c *Cleanup) rows(project string, res cleanupscan.Result, sessions []wire.SessionInfo) ([]ops.CleanupRow, error) {
	now := time.Now()
	owners, epicRows, err := c.epicOwners(project, res, now)
	if err != nil {
		return nil, err
	}
	rows := buildRows(rowFacts{project: project, trunk: res.Trunk, scans: res.Worktrees,
		sessions: sessions, starred: c.d.IsStarred, now: now, owners: owners, epicRows: epicRows})
	stampParts(rows, res.Worktrees)
	return rows, stampAdvice(c.d.StateDir, rows)
}

func (c *Cleanup) sessions() ([]wire.SessionInfo, error) {
	if c.d.Sessions == nil {
		return nil, nil
	}
	return c.d.Sessions()
}
