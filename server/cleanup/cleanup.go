// Package cleanup serves the cleanup scan of a project with each worktree's
// disk size. Scans are kept in memory. Sizes are read in the background and
// cached; a report answers with the ones that are ready.
package cleanup

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/archive"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

const duTimeout = 10 * time.Minute

// Deps is what Cleanup reads from the Server.
type Deps struct {
	TicketStore string
	// StateDir holds the recorded advice.
	StateDir string
	Env      []string
	Events   *broker.Broker
	// Size reads the bytes under path. Nil runs du.
	Size func(ctx context.Context, path string) (uint64, error)
	// Scan reads the git state of the repo at path. Nil runs cleanupscan.
	Scan func(path string) (cleanupscan.Result, error)
	// Now is the clock that ages a stored scan. Nil is time.Now.
	Now func() time.Time
	// Sessions lists every session, for refusing a worktree one still works in
	// and for the Chat rows.
	Sessions func() ([]wire.SessionInfo, error)
	// IsStarred reports the star on a chat or Design.
	IsStarred func(key string) bool
	// RemoveSession removes a chat or Design session; with yes it stops a live
	// one first.
	RemoveSession func(id string, yes bool) (wire.SessionResult, error)
	// ArchiveEpic is the one-epic archive alias; server/archive owns the code.
	ArchiveEpic func(project, epic string, yes bool) (ops.CleanupWriteResult, error)
	// RetroBlock names the Retro that would make that archive refuse the epic.
	RetroBlock func(project, epic string) (address, message string, err error)
	// ArchiveDryRun is Archive's own check of one epic, which writes nothing and
	// takes no lock. row is ArchiveRow's answer, or nil.
	ArchiveDryRun func(project, epic string, row []string) (archive.EpicCheck, error)
	// ArchiveRow is the epics Archive moves together with one.
	ArchiveRow func(project, epic string) (epics []string, err error)
	// SubmitOneOff starts a one-off agent ticket.
	SubmitOneOff func(wire.OneOffRequest) (wire.OneOffResult, error)
	// DuplicateOneOffRefusal checks for a live ticket with the given dedupe key.
	DuplicateOneOffRefusal func(projectDir, key string) (wire.OneOffResult, error)
	// LiveOneOff is the address of the live ticket with the given dedupe key.
	LiveOneOff func(projectDir, key string) (string, error)
	// StartRefusal is the refusal of a new interactive session in project.
	// SubmitOneOff queues work the Claude login does not refuse, but the
	// cleanup agent is a person's press that expects an agent now.
	StartRefusal func(project string) (wire.SessionResult, bool)
}

// Cleanup is the cleanup routes' state: the stored scans and the size cache.
type Cleanup struct {
	d Deps

	agentStarts sync.Map // registered project -> *sync.Mutex, held from duplicate check through submit

	advice adviceStore

	mu       sync.Mutex
	sizes    map[string]uint64
	inflight map[string]bool
	gen      int // bumped by Invalidate
	scans    map[string]*scanState
	job      *cleanJob
}

// New builds Cleanup.
func New(d Deps) *Cleanup {
	c := &Cleanup{d: d, sizes: map[string]uint64{}, inflight: map[string]bool{}, scans: map[string]*scanState{}}
	if c.d.Size == nil {
		c.d.Size = func(ctx context.Context, path string) (uint64, error) { return du(ctx, d.Env, path) }
	}
	if c.d.IsStarred == nil {
		c.d.IsStarred = func(string) bool { return false }
	}
	if c.d.Scan == nil {
		c.d.Scan = c.gitScan
	}
	if c.d.DuplicateOneOffRefusal == nil {
		c.d.DuplicateOneOffRefusal = func(string, string) (wire.OneOffResult, error) { return wire.OneOffResult{}, nil }
	}
	if c.d.LiveOneOff == nil {
		c.d.LiveOneOff = func(string, string) (string, error) { return "", nil }
	}
	if c.d.Now == nil {
		c.d.Now = time.Now
	}
	return c
}

// Routes lists the cleanup read endpoint. The getter is called per request, so
// a route can be listed before its Cleanup is built.
func Routes(c func() *Cleanup) []wire.Route {
	return []wire.Route{
		{Pattern: "GET /v1/cleanup", Web: wire.WebRead, Handler: func(w http.ResponseWriter, r *http.Request) { c().read(w, r) }},
		{Pattern: "POST /v1/cleanup/scan", Web: wire.WebWrite, WebHandler: func(w http.ResponseWriter, r *http.Request) { c().scanWrite(w, r) }},
		{Pattern: "POST /v1/cleanup/clean", Web: wire.WebWrite, WebHandler: func(w http.ResponseWriter, r *http.Request) { c().cleanWrite(w, r) }},
		{Pattern: "POST /v1/cleanup/remove-worktree", Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) { c().removeWrite(w, r) }},
		{Pattern: "POST /v1/cleanup/remove-unmerged-worktree", Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) { c().removeUnmergedWrite(w, r) }},
		{Pattern: "POST /v1/cleanup/archive-epic", Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) { c().archiveWrite(w, r) }},
		{Pattern: "POST /v1/cleanup/add-code-review", Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) {
			decodeAndRun(w, r, func(req ops.CleanupWriteRequest) (ops.CleanupWriteResult, error) {
				return addCodeReview(c(), req.Project, req.Epic)
			})
		}},
		{Pattern: "POST /v1/cleanup/agent", Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) { c().agentWrite(w, r) }},
		{Pattern: "POST /v1/cleanup/advise", Handler: func(w http.ResponseWriter, r *http.Request) {
			decodeAndRun(w, r, func(req ops.CleanupAdviseRequest) (ops.CleanupWriteResult, error) { return advise(c(), req) })
		}},
		{Pattern: "POST /v1/cleanup/delete-branch", Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) { c().deleteWrite(w, r) }},
	}
}

func (c *Cleanup) read(w http.ResponseWriter, r *http.Request) {
	project := r.URL.Query().Get("project")
	var rep any
	var err error
	if project == "" {
		list, listErr := c.list()
		// Opt-in: the plain list is also read where no size is shown.
		if listErr == nil && r.URL.Query().Get("sizes") == "1" {
			addSizes(c, list.Rows)
		}
		rep, err = list, listErr
	} else {
		rep, err = c.Report(project)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	wire.WriteJSON(w, rep)
}

// writeErr answers err: an unknown project or address is a 404, the rest a 500.
func writeErr(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	if _, ok := errors.AsType[*tickets.AddressError](err); ok {
		code = http.StatusNotFound
	}
	http.Error(w, err.Error(), code)
}

// repoRoot returns project's repo root, or "" when it has no repo.
func (c *Cleanup) repoRoot(project string) (string, error) {
	dir, err := tickets.ProjectDirByName(c.d.TicketStore, project)
	if err != nil {
		return "", err
	}
	return ticketgit.ProjectRepoRoot(c.d.TicketStore, tickets.ProjectName(dir)), nil
}

// Report answers project's scan, waiting for one when none is fresh, and starts
// a background size read for every worktree whose size is not cached yet. A
// project with no repo has an empty report.
func (c *Cleanup) Report(project string) (ops.CleanupReport, error) {
	dir, err := tickets.ProjectDirByName(c.d.TicketStore, project)
	if err != nil {
		return ops.CleanupReport{}, err
	}
	repo, err := repoPath(dir)
	if err != nil {
		return ops.CleanupReport{}, err
	}
	rep := ops.CleanupReport{Project: project, Epics: []ops.CleanupEpic{}, Worktrees: []ops.CleanupWorktree{}, AtticRefs: []string{}, Rows: []ops.CleanupRow{}}
	sessions, err := c.sessions()
	if err != nil {
		return ops.CleanupReport{}, err
	}
	rep.AgentTicket, err = c.d.LiveOneOff(dir, agentKey(project))
	if err != nil {
		return ops.CleanupReport{}, err
	}
	if repo == "" {
		rep.Rows, err = c.rows(project, cleanupscan.Result{}, sessions)
		return rep, err
	}
	res, err := c.await(tickets.ProjectName(dir), repo)
	if err != nil {
		return ops.CleanupReport{}, err
	}
	rep.AtticRefs = res.AtticRefs
	if rep.Rows, err = c.rows(project, res, sessions); err != nil {
		return ops.CleanupReport{}, err
	}
	for _, e := range res.Epics {
		row := ops.CleanupEpic{
			Name: e.Name, AllDone: e.AllDone, MergedToTrunk: e.MergedToTrunk,
			HasCodeReviewTicket: e.HasCodeReviewTicket, CodeReviewDone: e.CodeReviewDone,
			Action: epicAction(e),
		}
		// A row with no action cannot archive anyway, so its Retro is not read.
		if row.Action != "" {
			retro, why, err := c.d.RetroBlock(project, e.Name)
			if err != nil {
				return ops.CleanupReport{}, err
			}
			if retro != "" {
				row.ArchiveRefusal, row.RetroAddress = why, retro
				if row.Action == ops.CleanupActionArchive {
					row.Action = ops.CleanupActionRetroBlocked
				}
			}
		}
		rep.Epics = append(rep.Epics, row)
	}
	var missing []string
	for _, wt := range res.Worktrees {
		live := ""
		if wt.Path != "" {
			if live, err = c.liveSessionIn(wt.Path); err != nil {
				return ops.CleanupReport{}, err
			}
		}
		out := ops.CleanupWorktree{
			Branch: wt.Branch, Path: wt.Path, Kind: wt.Kind, Active: wt.Active, Dirty: wt.Dirty, Head: wt.Head,
			Epic: wt.Epic, TicketID: wt.TicketID, TicketDone: wt.TicketDone, Merged: wt.Merged,
			MergedToTrunk: wt.MergedToTrunk, DeleteMode: wt.DeleteMode, Recommendation: wt.Recommendation,
			Problem: wt.Problem, Action: worktreeAction(wt, live != ""),
		}
		out.SizeBytes, missing = c.sizeOf(wt.Path, missing)
		rep.Worktrees = append(rep.Worktrees, out)
	}
	for _, p := range missing {
		go c.measure(project, p)
	}
	return rep, nil
}

// epicAction: a done epic archives once landed on trunk, else the agent decides it.
// The person merges a pull request on GitHub, so nothing here offers that merge.
func epicAction(e cleanupscan.EpicScan) string {
	switch {
	case !e.AllDone:
		return ""
	case e.MergedToTrunk:
		return ops.CleanupActionArchive
	case e.PRNumber != 0:
		return ""
	}
	return ops.CleanupActionAgent
}

// worktreeAction decides the row's one button, once, for the page and the agent
// prompt. A proven merge ignores Active and TicketDone, as the write routes do.
// Detached rows get none: the write routes find rows by branch.
func worktreeAction(wt cleanupscan.WorktreeScan, live bool) string {
	switch {
	case wt.Branch == "" || wt.Problem != "":
		return ""
	case wt.Path != "" && live:
		return ""
	case wt.DeleteMode != cleanupscan.DeleteNone && wt.Path == "":
		return ops.CleanupActionMergedDelete
	case wt.DeleteMode != cleanupscan.DeleteNone:
		return ops.CleanupActionMergedRemove
	case wt.Path != "" && !wt.Dirty && !live:
		return ops.CleanupActionUnmergedRemove
	case wt.Path != "" || wt.Active || wt.PRNumber != 0:
		return ""
	}
	return ops.CleanupActionAgent
}

// sizeOf returns path's cached size, or queues path to be measured.
func (c *Cleanup) sizeOf(path string, missing []string) (*uint64, []string) {
	if path == "" {
		return nil, missing
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if n, ok := c.sizes[path]; ok {
		return &n, missing
	}
	if !c.inflight[path] {
		c.inflight[path] = true
		missing = append(missing, path)
	}
	return nil, missing
}

// Invalidate drops the cached sizes, so the next read measures again. A removal
// calls it.
func (c *Cleanup) Invalidate() {
	c.mu.Lock()
	c.sizes = map[string]uint64{}
	c.gen++
	c.mu.Unlock()
}

func (c *Cleanup) measure(project, path string) {
	ctx, cancel := context.WithTimeout(context.Background(), duTimeout)
	defer cancel()
	c.mu.Lock()
	gen := c.gen
	c.mu.Unlock()
	n, err := c.d.Size(ctx, path)
	c.mu.Lock()
	delete(c.inflight, path)
	// A size measured before an Invalidate may predate the removal.
	if err == nil && gen == c.gen {
		c.sizes[path] = n
	}
	c.mu.Unlock()
	if err == nil && c.d.Events != nil {
		c.d.Events.Publish(ops.EventCleanupSizeChanged, project)
	}
}

func du(ctx context.Context, env []string, path string) (uint64, error) {
	cmd := exec.CommandContext(ctx, "du", "-sk", path)
	cmd.Env = env
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	out, err := cmd.Output()
	// du exits non-zero on an unreadable file but still prints the total.
	f := strings.Fields(string(out))
	if len(f) == 0 {
		if err == nil {
			err = errors.New("du printed nothing")
		}
		return 0, err
	}
	kb, perr := strconv.ParseUint(f[0], 10, 64)
	if perr != nil {
		return 0, perr
	}
	return kb * 1024, nil
}
