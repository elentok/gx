package apiclient

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/diffwire"
	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/server/wire/initiative"
	"github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/server/wire/statsspend"
)

// Reads is the sub-client for project, budget, history, epic and stats reads
// (and the project writes). It shares Client's transport.
type Reads struct {
	t *transport
}

// Projects returns every project in the server's ticket store with its state.
func (r *Reads) Projects(ctx context.Context) ([]wire.ProjectInfo, error) {
	var p []wire.ProjectInfo
	err := r.t.get(ctx, "/v1/projects", &p)
	return p, err
}

// ProjectWorktrees returns each project's repo root and other worktree dirs.
func (r *Reads) ProjectWorktrees(ctx context.Context) ([]wire.ProjectWorktrees, error) {
	var p []wire.ProjectWorktrees
	err := r.t.get(ctx, "/v1/projects/worktrees", &p)
	return p, err
}

// ProjectFolders lists the folders under a typed path, for folder completion.
func (r *Reads) ProjectFolders(ctx context.Context, path string) (ops.FolderCompletion, error) {
	var res ops.FolderCompletion
	err := r.t.get(ctx, "/v1/projects/folders?"+url.Values{"path": {path}}.Encode(), &res)
	return res, err
}

// Cleanup is project's cleanup scan with the worktree sizes that are ready.
func (r *Reads) Cleanup(ctx context.Context, project string) (ops.CleanupReport, error) {
	var rep ops.CleanupReport
	err := r.t.get(ctx, "/v1/cleanup?"+url.Values{"project": {project}}.Encode(), &rep)
	return rep, err
}

// CleanupAll is the cleanup rows of every project.
func (r *Reads) CleanupAll(ctx context.Context) (ops.CleanupList, error) {
	var list ops.CleanupList
	err := r.t.get(ctx, "/v1/cleanup", &list)
	return list, err
}

// RemoveCleanupWorktree removes a merged branch's worktree, then the branch. A
// refusal is a result (Refused set), not an error.
func (r *Reads) RemoveCleanupWorktree(ctx context.Context, req ops.CleanupWriteRequest) (ops.CleanupWriteResult, error) {
	var res ops.CleanupWriteResult
	err := r.t.post(ctx, "/v1/cleanup/remove-worktree", req, &res)
	return res, err
}

// RemoveUnmergedCleanupWorktree removes an unmerged branch's worktree when it
// is clean and idle, and keeps the branch. A refusal is a result (Refused set),
// not an error.
func (r *Reads) RemoveUnmergedCleanupWorktree(ctx context.Context, req ops.CleanupWriteRequest) (ops.CleanupWriteResult, error) {
	var res ops.CleanupWriteResult
	err := r.t.post(ctx, "/v1/cleanup/remove-unmerged-worktree", req, &res)
	return res, err
}

// ArchiveCleanupEpic archives a done epic that has landed on trunk. A refusal
// is a result (Refused set), not an error.
func (r *Reads) ArchiveCleanupEpic(ctx context.Context, req ops.CleanupWriteRequest) (ops.CleanupWriteResult, error) {
	var res ops.CleanupWriteResult
	err := r.t.post(ctx, "/v1/cleanup/archive-epic", req, &res)
	return res, err
}

// AddCleanupCodeReview adds the epic's code-review ticket, unless it has one. A
// refusal is a result (Refused set), not an error.
func (r *Reads) AddCleanupCodeReview(ctx context.Context, req ops.CleanupWriteRequest) (ops.CleanupWriteResult, error) {
	var res ops.CleanupWriteResult
	err := r.t.post(ctx, "/v1/cleanup/add-code-review", req, &res)
	return res, err
}

// StartCleanupAgent starts a one-off /gx-cleanup on the rows no button can
// decide. A refusal is a result (Refused set), not an error.
func (r *Reads) StartCleanupAgent(ctx context.Context, req ops.CleanupWriteRequest) (wire.OneOffResult, error) {
	var res wire.OneOffResult
	err := r.t.post(ctx, "/v1/cleanup/agent", req, &res)
	return res, err
}

// AdviseCleanup records advice on an Unclear row. A refusal is a result
// (Refused set), not an error.
func (r *Reads) AdviseCleanup(ctx context.Context, req ops.CleanupAdviseRequest) (ops.CleanupWriteResult, error) {
	var res ops.CleanupWriteResult
	err := r.t.post(ctx, "/v1/cleanup/advise", req, &res)
	return res, err
}

// DeleteCleanupBranch deletes a merged branch that has no worktree. A refusal
// is a result (Refused set), not an error.
func (r *Reads) DeleteCleanupBranch(ctx context.Context, req ops.CleanupWriteRequest) (ops.CleanupWriteResult, error) {
	var res ops.CleanupWriteResult
	err := r.t.post(ctx, "/v1/cleanup/delete-branch", req, &res)
	return res, err
}

// AddProject registers a project. A refusal is a result (Refused set), not an
// error.
func (r *Reads) AddProject(ctx context.Context, req ops.AddProjectRequest) (ops.AddProjectResult, error) {
	var res ops.AddProjectResult
	err := r.t.post(ctx, "/v1/projects/add", req, &res)
	return res, err
}

// RemoveProject unregisters a project, keeping its tickets. A refusal is a
// result (Refused set), not an error.
func (r *Reads) RemoveProject(ctx context.Context, req wire.ProjectRequest) (wire.ProjectResult, error) {
	var res wire.ProjectResult
	err := r.t.post(ctx, "/v1/projects/remove", req, &res)
	return res, err
}

// SetProjectPath points a project at another repo. A refusal is a result.
func (r *Reads) SetProjectPath(ctx context.Context, req wire.ProjectRequest) (wire.ProjectResult, error) {
	var res wire.ProjectResult
	err := r.t.post(ctx, "/v1/projects/set-path", req, &res)
	return res, err
}

// Locks returns every held lock with its owner.
func (r *Reads) Locks(ctx context.Context) ([]wire.LockInfo, error) {
	var l []wire.LockInfo
	err := r.t.get(ctx, "/v1/locks", &l)
	return l, err
}

// Budget returns today's spend and the configured limits.
func (r *Reads) Budget(ctx context.Context) (wire.BudgetStatus, error) {
	var b wire.BudgetStatus
	err := r.t.get(ctx, "/v1/budget", &b)
	return b, err
}

// UsageSummary returns the usage mode, the stored limit windows and the spend totals.
func (r *Reads) UsageSummary(ctx context.Context) (wire.UsageSummary, error) {
	var u wire.UsageSummary
	err := r.t.get(ctx, "/v1/usage/summary", &u)
	return u, err
}

// History returns the events logged for one ticket, by its full address.
func (r *Reads) History(ctx context.Context, address string) (wire.History, error) {
	var h wire.History
	err := r.t.get(ctx, "/v1/tickets/history?address="+url.QueryEscape(address), &h)
	return h, err
}

// Explain returns the scheduler's verdict on one ticket, by its full address.
func (r *Reads) Explain(ctx context.Context, address string) (wire.Explanation, error) {
	var e wire.Explanation
	err := r.t.get(ctx, "/v1/tickets/explain?address="+url.QueryEscape(address), &e)
	return e, err
}

// Detail returns one ticket's pause detail, by its full address.
func (r *Reads) Detail(ctx context.Context, address string) (wire.TicketDetail, error) {
	var d wire.TicketDetail
	err := r.t.get(ctx, "/v1/tickets/detail?address="+url.QueryEscape(address), &d)
	return d, err
}

// Epics returns every epic the Epics page lists.
func (r *Reads) Epics(ctx context.Context) (wire.EpicList, error) {
	var l wire.EpicList
	err := r.t.get(ctx, "/v1/epics", &l)
	return l, err
}

// EpicDetail returns an epic's state, progress and ticket rows.
func (r *Reads) EpicDetail(ctx context.Context, address string) (wire.EpicDetail, error) {
	var d wire.EpicDetail
	err := r.t.get(ctx, "/v1/epics/detail?address="+url.QueryEscape(address), &d)
	return d, err
}

// EpicCosts returns the measured costs of an epic and its related Slices.
func (r *Reads) EpicCosts(ctx context.Context, address string) (wire.EpicCosts, error) {
	var costs wire.EpicCosts
	err := r.t.get(ctx, "/v1/epics/costs?address="+url.QueryEscape(address), &costs)
	return costs, err
}

// Backlog returns each project's epics with their open counts.
func (r *Reads) Backlog(ctx context.Context) (wire.BacklogList, error) {
	var l wire.BacklogList
	err := r.t.get(ctx, "/v1/backlog", &l)
	return l, err
}

// Initiatives returns each project's Initiatives with state and counts.
func (r *Reads) Initiatives(ctx context.Context) (initiative.InitiativeList, error) {
	var l initiative.InitiativeList
	err := r.t.get(ctx, "/v1/initiatives", &l)
	return l, err
}

// InitiativeDetail returns one Initiative's page data.
func (r *Reads) InitiativeDetail(ctx context.Context, address string) (initiative.InitiativePage, error) {
	var p initiative.InitiativePage
	err := r.t.get(ctx, "/v1/initiatives/detail?address="+url.QueryEscape(address), &p)
	return p, err
}

// ArchivedEpics returns the archived epics and Designs, newest first.
func (r *Reads) ArchivedEpics(ctx context.Context) (wire.ArchivedEpicList, error) {
	var l wire.ArchivedEpicList
	err := r.t.get(ctx, "/v1/epics/archived", &l)
	return l, err
}

// OneOffs returns the page of every project's one-offs that q selects.
func (r *Reads) OneOffs(ctx context.Context, q oneofflist.Query) (oneofflist.OneOffList, error) {
	var l oneofflist.OneOffList
	err := r.t.get(ctx, "/v1/one-offs?"+q.Values().Encode(), &l)
	return l, err
}

// FollowUps returns the Follow-ups page of the projects q selects.
func (r *Reads) FollowUps(ctx context.Context, q followuplist.FollowUpQuery) (followuplist.FollowUpList, error) {
	var l followuplist.FollowUpList
	err := r.t.get(ctx, "/v1/follow-ups?"+q.Values().Encode(), &l)
	return l, err
}

// ArchivedEpicDetail returns an archived epic's detail by its archive address.
func (r *Reads) ArchivedEpicDetail(ctx context.Context, address string) (wire.EpicDetail, error) {
	var d wire.EpicDetail
	err := r.t.get(ctx, "/v1/epics/archived/detail?address="+url.QueryEscape(address), &d)
	return d, err
}

// Stats returns the per-day stats for one range in days (0 is the server's
// default) and one project (empty means all). includeDev also counts dev
// web performance samples.
func (r *Reads) Stats(ctx context.Context, days int, project string, includeDev bool) (statspage.Stats, error) {
	q := url.Values{}
	if days > 0 {
		q.Set("range", strconv.Itoa(days))
	}
	if includeDev {
		q.Set("include_dev", "true")
	}
	if project != "" {
		q.Set("project", project)
	}
	var s statspage.Stats
	err := r.t.get(ctx, "/v1/stats?"+q.Encode(), &s)
	return s, err
}

// StatsPins reads the pinned Stats chart ids.
func (r *Reads) StatsPins(ctx context.Context) (ops.StatsPins, error) {
	var p ops.StatsPins
	err := r.t.get(ctx, "/v1/stats/pins", &p)
	return p, err
}

// SessionsBar names the bar whose sessions a Spend read adds: the window's
// harness and limit id, and the bar start in unix seconds.
type SessionsBar struct{ Harness, Limit, At string }

// SpendQuery narrows a Spend read. The zero value reads everything.
type SpendQuery struct {
	// Group is one exact group name; empty means every group.
	Group string
	// Split is "group" or "step" ("" is group).
	Split string
	// StepKey filters by one step key.
	StepKey string
	// Steps are "<limit id>@<window start in unix seconds>" values: each shows
	// that past window instead of the limit's current one.
	Steps []string
	// From and To are the first and last day of a custom range.
	From, To string
	// Bar, when set, adds the sessions behind that bar to the read.
	Bar SessionsBar
}

// StatsSpend reads what the Spend page draws.
func (r *Reads) StatsSpend(ctx context.Context, sq SpendQuery) (statsspend.Spend, error) {
	q := url.Values{"step": sq.Steps}
	if sq.Bar != (SessionsBar{}) {
		q.Set("sessions_harness", sq.Bar.Harness)
		q.Set("sessions_limit", sq.Bar.Limit)
		q.Set("sessions_at", sq.Bar.At)
	}
	if sq.Split != "" {
		q.Set("split", sq.Split)
	}
	if sq.StepKey != "" {
		q.Set("step_key", sq.StepKey)
	}
	if sq.From != "" || sq.To != "" {
		q.Set("from", sq.From)
		q.Set("to", sq.To)
	}
	if sq.Group != "" {
		q.Set("group", sq.Group)
	}
	var s statsspend.Spend
	err := r.t.get(ctx, "/v1/stats/spend?"+q.Encode(), &s)
	return s, err
}

func diffQuery(project, first, second string, commits []string) url.Values {
	q := url.Values{"project": {project}, "first": {first}, "second": {second}}
	if len(commits) > 0 {
		q.Set("commits", strings.Join(commits, ","))
	}
	return q
}

// DiffFiles lists the files the second ref changed since its merge base with
// the first. commits, when set, narrows it to those commit SHAs.
func (r *Reads) DiffFiles(ctx context.Context, project, first, second string, commits []string) (diffwire.DiffFiles, error) {
	var d diffwire.DiffFiles
	err := r.t.get(ctx, "/v1/diff/files?"+diffQuery(project, first, second, commits).Encode(), &d)
	return d, err
}

// DiffPatch returns one file's patch of the range, or one patch per selected
// commit when commits is set.
func (r *Reads) DiffPatch(ctx context.Context, project, first, second, path string, commits []string) (diffwire.DiffPatch, error) {
	q := diffQuery(project, first, second, commits)
	q.Set("path", path)
	var d diffwire.DiffPatch
	err := r.t.get(ctx, "/v1/diff/patch?"+q.Encode(), &d)
	return d, err
}

// DiffCommits lists the range's commits with their canonical ticket addresses.
func (r *Reads) DiffCommits(ctx context.Context, project, first, second string) (diffwire.DiffCommits, error) {
	var d diffwire.DiffCommits
	err := r.t.get(ctx, "/v1/diff/commits?"+diffQuery(project, first, second, nil).Encode(), &d)
	return d, err
}

// DiffBlob reads the old and new content of one file by the SHAs the file list echoed.
func (r *Reads) DiffBlob(ctx context.Context, project, base, tip, path string) (diffwire.DiffBlobs, error) {
	q := url.Values{"project": {project}, "base": {base}, "tip": {tip}, "path": {path}}
	var d diffwire.DiffBlobs
	err := r.t.get(ctx, "/v1/diff/blob?"+q.Encode(), &d)
	return d, err
}

// DiffWorktree resolves a "<kind>:<id>" target to its Worktree diff snapshot.
func (r *Reads) DiffWorktree(ctx context.Context, project, target string) (diffwire.DiffWorktree, error) {
	q := url.Values{"project": {project}, "target": {target}}
	var d diffwire.DiffWorktree
	err := r.t.get(ctx, "/v1/diff/worktree?"+q.Encode(), &d)
	return d, err
}

// DiffComments lists the Comments saved on a "<kind>:<id>" target.
func (r *Reads) DiffComments(ctx context.Context, project, target string) (diffwire.DiffComments, error) {
	q := url.Values{"project": {project}, "target": {target}}
	var d diffwire.DiffComments
	err := r.t.get(ctx, "/v1/diff/comments?"+q.Encode(), &d)
	return d, err
}

// Tips returns the tips for the server machine's OS.
func (r *Reads) Tips(ctx context.Context) ([]wire.Tip, error) {
	var l []wire.Tip
	err := r.t.get(ctx, "/v1/tips", &l)
	return l, err
}

// Iterations returns the live iterations.
func (r *Reads) Iterations(ctx context.Context) ([]wire.IterationInfo, error) {
	var l []wire.IterationInfo
	err := r.t.get(ctx, "/v1/iterations", &l)
	return l, err
}
