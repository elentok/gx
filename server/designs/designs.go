package designs

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/server/wire/prompttext"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/promotecopy"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketgit"
)

// loadDesignEpic loads the Design's epic, with Name set so Branch falls back
// to the folder name when branch_name is empty.
func loadDesignEpic(projectDir, epic string) tickets.Epic {
	e := tickets.LoadEpicTicketMD(filepath.Join(projectDir, epic))
	e.Name = epic
	return e
}

// designClash is the refusal message when the project has an epic named like
// the Design's branch, or "".
func designClash(projectDir, project, epic string) string {
	branch := tickets.DesignBranch(loadDesignEpic(projectDir, epic))
	if _, err := os.Stat(filepath.Join(projectDir, branch)); err != nil {
		return ""
	}
	return fmt.Sprintf("%s has an epic %s, which would share the branch of the %s Design", project, branch, epic)
}

// designCtx is what every design git helper needs about one map: its project
// dir, repo, and the Design's branch and worktree path.
type designCtx struct {
	projectDir string
	repo       *git.Repo
	epic       string
	branch     string
	implBranch string
	path       string
}

func (s *Designs) designCtxOf(project, epic string) (designCtx, error) {
	return Worktrees{s.projects}.ctxOf(project, epic)
}

// Worktrees knows where each map's Design worktree lives. It needs only the
// projects, so a reader of the path does not need a Designs.
type Worktrees struct{ Projects *projects.Registry }

// Path is where the map's Design worktree lives, whether or not it exists.
func (w Worktrees) Path(project, epic string) (string, error) {
	c, err := w.ctxOf(project, epic)
	return c.path, err
}

func (w Worktrees) ctxOf(project, epic string) (designCtx, error) {
	projectDir, repoDir, err := w.Projects.Of(project)
	if err != nil {
		return designCtx{}, err
	}
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		return designCtx{}, err
	}
	e := loadDesignEpic(projectDir, epic)
	branch := tickets.DesignBranch(e)
	return designCtx{projectDir, repo, epic, branch, tickets.ImplBranch(e), filepath.Join(repo.LinkedWorktreeDir(), branch)}, nil
}

// pastBranchStep reports whether design_step is branch or done.
func pastBranchStep(step tickets.DesignStep) bool {
	return step == tickets.StepBranch || step == tickets.StepDone
}

// afterBranch reports whether the map's Design is past the Branch step: its
// design_step is branch or done, or the <map>-impl branch exists. The impl epic
// alone does not count, as step 7 makes it before step 8 needs the worktree.
// A deleted impl branch with design_step branch still counts.
func (c designCtx) afterBranch() bool {
	step := tickets.DesignStep(tickets.LoadEpicTicketMD(filepath.Join(c.projectDir, c.epic)).DesignStep)
	return pastBranchStep(step) || ticketgit.BranchExists(c.repo.Root, c.implBranch)
}

// designDir is where a map's Design session runs: the trunk checkout once past
// Branch (Past), else the design worktree with Note saying why its rebase was
// skipped. Clash is the refusal message when an epic shares the branch name.
type designDir struct {
	Path  string
	Note  string
	Past  bool
	Clash string
}

// resolveDesignDir checks the branch clash, then after Branch cleans up the
// design worktree and returns the trunk checkout; before it ensures the
// worktree and rebases it. excludeID is a session that does not count as
// another live one in the rebase.
func (s *Designs) resolveDesignDir(project, epic, excludeID string) (designDir, error) {
	c, err := s.designCtxOf(project, epic)
	if err != nil {
		return designDir{}, err
	}
	if msg := designClash(c.projectDir, project, epic); msg != "" {
		return designDir{Clash: msg}, nil
	}
	if c.afterBranch() {
		s.CleanupDesign(project, epic)
		path := ticketgit.TrunkCheckout(s.ticketStore, project)
		if path == "" {
			return designDir{}, fmt.Errorf("no trunk checkout for project %s", project)
		}
		return designDir{Path: path, Past: true}, nil
	}
	path, err := s.ensureDesignWorktree(c)
	if err != nil {
		return designDir{}, err
	}
	return designDir{Path: path, Note: s.RebaseDesign(project, epic, path, excludeID)}, nil
}

// CleanupDesign removes the map's design worktree and branch once the Design is
// past Branch, no design session of the map is live, the worktree has no
// uncommitted edits and every design patch is in <map>-impl. Anything else
// keeps both and logs a warning; the next trigger checks again.
func (s *Designs) CleanupDesign(project, epic string) {
	defer s.designCleanups.lock(project + ":" + epic)()
	if err := s.tryCleanupDesign(project, epic); err != nil {
		s.log.Warn("design cleanup kept the worktree and branch", "map", project+":"+epic, "err", err)
		return
	}
	s.log.Info("design cleanup checked", "map", project+":"+epic)
}

// keyLocks holds one mutex per key.
type keyLocks struct{ mutexes sync.Map }

// lock takes key's mutex and returns the unlock.
func (l *keyLocks) lock(key string) (unlock func()) {
	mu, _ := l.mutexes.LoadOrStore(key, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	return mu.(*sync.Mutex).Unlock
}

func (s *Designs) tryCleanupDesign(project, epic string) error {
	c, err := s.designCtxOf(project, epic)
	if err != nil || !c.afterBranch() {
		return err
	}
	live, err := s.liveDesignSession(project + ":" + epic)
	if err != nil || live != nil {
		return err
	}
	_, statErr := os.Stat(c.path)
	if statErr != nil && !ticketgit.BranchExists(c.repo.Root, c.branch) {
		return nil
	}
	if statErr == nil {
		changes, err := git.UncommittedChanges(c.path)
		if err != nil {
			return err
		}
		if len(changes) > 0 {
			return fmt.Errorf("the worktree has uncommitted edits")
		}
	}
	missing, err := history.UnappliedPatches(c.repo.Root, c.implBranch, c.branch)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return fmt.Errorf("%d design commit(s) are not in %s", len(missing), c.implBranch)
	}
	return c.removeWorktreeAndBranch(false)
}

// removeWorktreeAndBranch drops the Design's worktree and branch, each only if
// it exists. force removes the worktree whatever it holds.
func (c designCtx) removeWorktreeAndBranch(force bool) error {
	if _, err := os.Stat(c.path); err == nil {
		if err := git.RemoveWorktree(*c.repo, c.path, force); err != nil {
			return err
		}
	}
	if !ticketgit.BranchExists(c.repo.Root, c.branch) {
		return nil
	}
	return git.DeleteLocalBranch(*c.repo, c.branch, true)
}

// ScanCleanups runs the design cleanup for every map whose design_step
// moved to Branch or Done since the last rescan. A plain Claude session at step
// 8 reports no exit, and `gx tickets set --design-step` writes the file without
// telling the server, so the rescan is what notices. Only the transition
// triggers the check, so an idle server does no git work for old maps; session
// exit and design open cover a map that keeps its worktree.
func (s *Designs) ScanCleanups() {
	dirs, err := tickets.ProjectDirs(s.ticketStore)
	if err != nil {
		return
	}
	readyOK := s.readySeeded()
	for _, dir := range dirs {
		epics, _ := s.idx.EpicsOf(dir)
		counts := ticketCounts(epics)
		for _, e := range epics {
			if !e.IsMap {
				continue
			}
			step := tickets.DesignStep(tickets.LoadEpicTicketMD(e.Path).DesignStep)
			project, epic := tickets.ProjectName(dir), filepath.Base(e.Path)
			prev, loaded := s.designSteps.Swap(project+":"+epic, step)
			s.stats.sawStep(project, epic, prev, step)
			// A map first seen by this run (loaded false) never triggers: a Design
			// already at Branch when the server starts gets no countdown, and the
			// person queues it by hand.
			if loaded && prev != step && step == tickets.StepBranch && s.onBranch != nil {
				s.onBranch(project, epic)
			}
			if prev != step && step == tickets.StepBranch && readyOK {
				s.sendReady(project, epic, counts)
			}
			if prev == step || !pastBranchStep(step) {
				continue
			}
			s.log.Info("design step moved past branch", "map", project+":"+epic, "step", step)
			s.guards.GoSettle(func() {
				if step == tickets.StepDone {
					s.stopFinishedDesign(project, epic)
				}
				s.CleanupDesign(project, epic)
			})
		}
	}
}

// stopFinishedDesign ends the map's live design session once its design_step is
// done: the agent has nothing left to do and would otherwise stay in the list.
// Branch is not enough, as the agent still runs the last step then.
func (s *Designs) stopFinishedDesign(project, epic string) {
	live, err := s.liveDesignSession(project + ":" + epic)
	if err != nil || live == nil {
		return
	}
	if res, err := s.sessions.Stopper.StopSession(wire.SessionRequest{ID: live.ID}); err != nil || res.Refused {
		s.log.Warn("could not stop the finished design session", "map", project+":"+epic, "session", live.ID, "err", err, "refused", res.Message)
		return
	}
	s.log.Info("stopped the finished design session", "map", project+":"+epic, "session", live.ID)
}

// ensureDesignWorktree makes sure the map's design worktree exists and returns
// its path: on a new branch from trunk, or re-added on the existing branch.
func (s *Designs) ensureDesignWorktree(c designCtx) (string, error) {
	if _, err := os.Stat(c.path); err == nil {
		return c.path, nil
	}
	if ticketgit.BranchExists(c.repo.Root, c.branch) {
		return c.path, git.AddWorktreeOnBranch(*c.repo, c.branch, c.path)
	}
	trunk, err := ticketgit.Trunk(c.projectDir, c.repo.Root)
	if err != nil {
		return "", err
	}
	return c.path, git.AddWorktree(*c.repo, c.branch, c.path, trunk)
}

// RebaseDesign rebases the design worktree's branch onto trunk, so the agent
// reads current code and docs. A problem never blocks the open: it skips the
// rebase, leaves the branch at its old tip and returns a note saying why.
// excludeID is a session that does not count as another live one.
func (s *Designs) RebaseDesign(project, epic, worktree, excludeID string) string {
	if err := s.tryRebase(project, epic, worktree, excludeID); err != nil {
		return "the design branch was not rebased onto trunk: " + err.Error()
	}
	return ""
}

func (s *Designs) tryRebase(project, epic, worktree, excludeID string) error {
	live, err := s.liveDesignSessionExcept(project+":"+epic, excludeID)
	if err != nil {
		return err
	}
	if live != nil {
		return errors.New("another design session of this map is live")
	}
	changes, err := git.UncommittedChanges(worktree)
	if err != nil {
		return err
	}
	if len(changes) > 0 {
		return errors.New("the worktree has uncommitted edits")
	}
	c, err := s.designCtxOf(project, epic)
	if err != nil {
		return err
	}
	trunk, err := ticketgit.Trunk(c.projectDir, c.repo.Root)
	if err != nil {
		return err
	}
	out, err := git.Rebase(worktree, trunk)
	if err == nil {
		return nil
	}
	if inProgress, _ := history.RebaseInProgress(worktree); inProgress {
		if abortErr := history.AbortRebase(worktree); abortErr != nil {
			return fmt.Errorf("the rebase conflicted and could not be aborted: %w", abortErr)
		}
		return errors.New("the rebase conflicted and was aborted")
	}
	return errors.New(strings.TrimSpace(out + " " + err.Error()))
}

var (
	designTicketRe = regexp.MustCompile(`^\d+[[:alpha:]]?\d*$`)
	designSlugRe   = drafts.SlugRe
)

// openHandler serves designs open. web is the web mux's variant: New needs the
// state token.
func (s *Designs) openHandler(web bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req wire.DesignOpenRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := s.openDesign(req, web)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}
}

// openDesign returns the Design's newest live session, or creates one. Calls
// for one epic run one at a time, so a double click starts one session.
func (s *Designs) openDesign(req wire.DesignOpenRequest, web bool) (wire.SessionResult, error) {
	if len(req.ImagePaths) > 0 {
		switch {
		case web:
			return sessions.Refusal(wire.ReasonSessionBadRequest, "image paths are not accepted from the web"), nil
		case !req.NewDesign:
			return sessions.Refusal(wire.ReasonSessionBadRequest, "image paths need a New Design"), nil
		}
	}
	if req.NewDesign {
		return s.openNewDesign(req)
	}
	res, _, err := s.openEpicDesign(req, web, designLaunchCtx(req))
	return res, err
}

// openEpicDesign is openDesign for an existing map, creating the session with
// sc. existing reports that the result is a session that was already live.
func (s *Designs) openEpicDesign(req wire.DesignOpenRequest, web bool, sc sessions.SessionCtx) (res wire.SessionResult, existing bool, err error) {
	epicAddr, ticket, _ := strings.Cut(req.Epic, "/")
	project, epic, ok := strings.Cut(epicAddr, ":")
	if !ok || project == "" || epic == "" || (strings.Contains(req.Epic, "/") && !designTicketRe.MatchString(ticket)) {
		return sessions.Refusal(wire.ReasonSessionBadRequest, fmt.Sprintf("%q is not an epic address (want project:epic or project:epic/NN)", req.Epic)), false, nil
	}
	dir, reason, msg := s.mapEpicDir(project, epic)
	if reason != "" {
		return sessions.Refusal(reason, msg), false, nil
	}

	mu, _ := s.designOpens.LoadOrStore(epicAddr, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	live, err := s.liveDesignSession(epicAddr)
	if err != nil {
		return wire.SessionResult{}, false, err
	}
	if live != nil && !req.New {
		return wire.SessionResult{Session: live}, true, nil
	}
	// Before the live session is stopped or a worktree made.
	if res, refused := s.sessions.ClaudeStartRefusal(s.projects.LaunchHarness(project)); refused {
		return res, false, nil
	}
	if live != nil {
		if msg := designClash(dir, project, epic); msg != "" {
			return sessions.Refusal(wire.ReasonDesignBranchClash, msg), false, nil
		}
		if web && req.State != sessions.SessionStateToken(*live) {
			return sessions.Refusal(wire.ReasonStale, "the session changed; review its current state"), false, nil
		}
		if res := s.sessions.Launcher.DesignLaunchRefusal(project, epicAddr, req.Model); res.Refused {
			return res, false, nil
		}
		if res, err := s.sessions.Stopper.StopSession(wire.SessionRequest{ID: live.ID}); err != nil || (res.Refused && res.Reason != wire.ReasonSessionNotLive) {
			return res, false, err
		}
	}

	d, err := s.resolveDesignDir(project, epic, "")
	if err != nil {
		return wire.SessionResult{}, false, err
	}
	if d.Clash != "" {
		return sessions.Refusal(wire.ReasonDesignBranchClash, d.Clash), false, nil
	}
	target := epicAddr
	if ticket != "" {
		target += "/" + ticket
	}
	prompt := harness.SkillCommand(s.projects.LaunchHarness(project), "gx-design", target)
	res, err = s.sessions.CreateSession(wire.CreateSessionRequest{
		Project:      project,
		Dir:          d.Path,
		MadeWorktree: !d.Past,
		Name:         epic,
		Ticket:       epicAddr,
		Prompt:       prompt,
		RebaseNote:   d.Note,
	}, sc)
	return res, false, err
}

// designLaunchCtx is the context of the design launch req asks for.
func designLaunchCtx(req wire.DesignOpenRequest) sessions.SessionCtx {
	return sessions.SessionCtx{LaunchDesign: true, Model: req.Model, Effort: req.Effort}
}

// mapEpicDir returns the project dir of a map epic, or the refusal reason and
// message when the project or epic is unknown or the epic is not a map.
func (s *Designs) mapEpicDir(project, epic string) (dir, reason, msg string) {
	dir, err := s.projects.Dir(project)
	if err != nil {
		return "", wire.ReasonDesignUnknownEpic, err.Error()
	}
	epicDir := filepath.Join(dir, epic)
	if fi, err := os.Stat(epicDir); err != nil || !fi.IsDir() {
		return "", wire.ReasonDesignUnknownEpic, fmt.Sprintf("no epic %s:%s", project, epic)
	}
	if !tickets.IsMapEpic(epicDir) {
		return "", wire.ReasonDesignNotMapEpic, fmt.Sprintf("%s:%s is not a map epic", project, epic)
	}
	return dir, "", ""
}

func designWorktreeRefusal(reason, msg string) wire.DesignWorktreeResult {
	return wire.DesignWorktreeResult{Refused: true, Reason: reason, Message: msg}
}

func (s *Designs) worktreeWrite(w http.ResponseWriter, r *http.Request) {
	var req wire.DesignWorktreeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := s.designWorktree(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}

// designWorktree is designs open without the session: it ensures and rebases
// the map's design worktree under the same rules, or after Branch returns the
// trunk checkout and makes nothing.
func (s *Designs) designWorktree(req wire.DesignWorktreeRequest) (wire.DesignWorktreeResult, error) {
	project, epic, ok := strings.Cut(req.Epic, ":")
	if !ok || project == "" || epic == "" || strings.Contains(epic, "/") {
		return designWorktreeRefusal(wire.ReasonSessionBadRequest, fmt.Sprintf("%q is not an epic address (want project:epic)", req.Epic)), nil
	}
	_, reason, msg := s.mapEpicDir(project, epic)
	if reason != "" {
		return designWorktreeRefusal(reason, msg), nil
	}

	mu, _ := s.designOpens.LoadOrStore(req.Epic, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	d, err := s.resolveDesignDir(project, epic, req.ExcludeSession)
	if err != nil {
		return wire.DesignWorktreeResult{}, err
	}
	if d.Clash != "" {
		return designWorktreeRefusal(wire.ReasonDesignBranchClash, d.Clash), nil
	}
	return wire.DesignWorktreeResult{Path: d.Path, Note: d.Note, AfterBranch: d.Past, Harness: s.projects.LaunchHarness(project)}, nil
}

// validateDraftTarget checks a new Design's slug and idea for both the Start
// path and the drafts-create route. It returns the trimmed, normalized idea,
// or a wire reason and a message naming the detail.
func validateDraftTarget(slug, rawIdea string) (idea, reason, msg string) {
	if !designSlugRe.MatchString(slug) {
		return "", wire.ReasonSessionBadRequest, fmt.Sprintf("%q is not a slug (want lowercase words joined by -)", slug)
	}
	idea = strings.TrimSpace(prompttext.NormalizeAnswer(rawIdea))
	switch {
	case idea == "":
		return "", wire.ReasonEmptyPrompt, "an idea is required"
	case len(idea) > prompttext.MaxSessionPromptBytes:
		return "", wire.ReasonPromptTextTooLong, fmt.Sprintf("idea is over %d bytes", prompttext.MaxSessionPromptBytes)
	}
	return idea, "", ""
}

// openNewDesign starts a design session for an idea with no map yet: Epic is
// the slug the map will take in Project. It creates no epic; Chart writes it.
func (s *Designs) openNewDesign(req wire.DesignOpenRequest) (wire.SessionResult, error) {
	slug := req.Epic
	idea, reason, msg := validateDraftTarget(slug, req.Idea)
	if reason != "" {
		return sessions.Refusal(reason, msg), nil
	}
	dir, err := s.projects.Dir(req.Project)
	if err != nil {
		return sessions.Refusal(wire.ReasonSessionBadRequest, err.Error()), nil
	}
	// A refusal, not a StartError: no map is made and the draft stays.
	if res, refused := s.sessions.ClaudeStartRefusal(s.projects.LaunchHarness(req.Project)); refused {
		return res, nil
	}
	addr := req.Project + ":" + slug

	mu, _ := s.designOpens.LoadOrStore(addr, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	if _, err := os.Stat(filepath.Join(dir, slug)); err == nil {
		return sessions.Refusal(wire.ReasonDesignEpicExists, fmt.Sprintf("%s already has an epic %s", req.Project, slug)), nil
	}
	if why, err := promotecopy.Held(dir, slug, ""); err != nil {
		return wire.SessionResult{}, err
	} else if why != "" {
		return sessions.Refusal(wire.ReasonDesignEpicExists, why), nil
	}
	if msg := designClash(dir, req.Project, slug); msg != "" {
		return sessions.Refusal(wire.ReasonDesignBranchClash, msg), nil
	}
	if msg := checkImagePaths(req.ImagePaths); msg != "" {
		return sessions.Refusal(wire.ReasonSessionBadRequest, msg), nil
	}

	// A draft that is gone must not block Start: it just brings no images.
	var images []string
	var draftExisted bool
	draftWorkspace := ""
	if req.DraftID != "" && s.workspaces != nil {
		draftWorkspace = s.workspaces.Workspace(drafts.MemberKey(req.DraftID))
	}
	if req.DraftID != "" {
		if d, err := s.Drafts.drafts.Get(req.DraftID); err == nil {
			draftExisted = true
			for _, id := range d.Images {
				if p, ok := imagestore.Find(s.Drafts.drafts.ImagesDir(req.DraftID), id); ok {
					images = append(images, p)
				}
			}
		}
	}
	// Saved before createMap: a Start that fails there keeps the draft and its
	// entry, and the retry is a repeat the history skips. A failed save is
	// logged and Start goes on.
	if draftExisted {
		if err := s.Drafts.drafts.SaveToHistoryAs(req.DraftID, slug, idea); err != nil {
			s.log.Warn("save started draft to history", "draft", req.DraftID, "err", err)
		}
	}
	images = append(images, req.ImagePaths...)
	if err := createMap(s.conversationsDir, dir, slug, idea, images); err != nil {
		return wire.SessionResult{}, err
	}
	// The map exists: the draft's images are copied into it, so the draft goes.
	if req.DraftID != "" {
		if err := s.Drafts.drafts.Delete(req.DraftID); err != nil {
			s.log.Warn("delete started draft", "draft", req.DraftID, "err", err)
		}
		s.Drafts.dropDrafts(req.DraftID)
		if draftExisted {
			if err := s.Drafts.drafts.RecordStart(req.DraftID, addr); err != nil {
				s.log.Warn("record draft start", "draft", req.DraftID, "err", err)
			}
		}
	}
	if err := s.Drafts.drafts.SetLastProject(req.Project); err != nil {
		s.log.Warn("set last-used project", "project", req.Project, "err", err)
	}
	// The index must list the new epic before it gets a workspace member: a
	// rescan's prune drops members of epics the index does not know, and one
	// that scanned before createMap would drop this one.
	if err := s.idx.Refresh(); err != nil {
		s.log.Warn("refresh index before placing new design", "design", addr, "err", err)
	}
	if s.workspaces != nil {
		// A draft's own workspace decides. Otherwise FromSession wins over the
		// requested name; an unknown name is refused by SetMember and the Design
		// stays in Default.
		name := req.Workspace
		switch {
		case req.DraftID != "":
			name = draftWorkspace
		case req.FromSession != "":
			name = s.workspaces.WorkspaceOfSession(req.FromSession)
		}
		if name != "" {
			if err := s.workspaces.SetMember(addr, name); err != nil {
				s.log.Warn("place new design in its workspace", "design", addr, "err", err)
			}
		}
	}
	d, err := s.resolveDesignDir(req.Project, slug, "")
	if err != nil {
		return wire.SessionResult{EpicCreated: true, StartError: err.Error()}, nil
	}
	return s.startSession(req.Project, slug, d.Path, d.Note, designLaunchCtx(req)), nil
}

// checkImagePaths says why paths cannot be copied into a new map, naming the
// path, or returns "". Names are compared ignoring case, as a case-insensitive
// filesystem would overwrite one copy with the other.
func checkImagePaths(paths []string) string {
	seen := map[string]bool{}
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			return fmt.Sprintf("image %s is not an absolute path", p)
		}
		// Stat first: opening a named pipe would block.
		fi, err := os.Stat(p)
		if err != nil {
			return fmt.Sprintf("image %s: %v", p, err)
		}
		if !fi.Mode().IsRegular() {
			return fmt.Sprintf("image %s is not a regular file", p)
		}
		f, err := os.Open(p)
		if err != nil {
			return fmt.Sprintf("image %s: %v", p, err)
		}
		_ = f.Close()
		name := strings.ToLower(filepath.Base(p))
		if seen[name] {
			return fmt.Sprintf("image %s has the same file name as another image", p)
		}
		seen[name] = true
	}
	return ""
}

// createMap writes the uncharted map epic for a New Design, at the Chart step.
// images are files copied into the epic's images/ folder under their own names
// and listed after the idea; a copy that fails removes the epic again, so the
// caller's source files are still the only copy.
func createMap(conversationsDir, dir, slug, idea string, images []string) error {
	imagesDir := filepath.Join(dir, slug, "images")
	body := fmt.Sprintf("## Initial prompt\n\n%s\n", idea)
	if len(images) > 0 {
		body += "\n" + epicwrite.ImagesList(images, imagesDir) + "\n"
	}
	epicPath, err := epicwrite.CreateEpic(conversationsDir, dir, slug, epicwrite.EpicFields{Kind: tickets.KindMap, Status: string(schema.StatusOpen)}, body)
	if err != nil {
		return err
	}
	if err := fsutil.CopyFiles(images, imagesDir); err != nil {
		_ = os.RemoveAll(epicPath)
		return err
	}
	step := string(tickets.StepChart)
	return epicwrite.UpdateEpicFields(filepath.Join(epicPath, "ticket.md"), epicwrite.EpicUpdate{DesignStep: &step})
}

// startSession starts the design session for a map that now exists. A failure
// is a result, not a refusal: the map is there, so the caller reports it as
// created with the reason in StartError.
func (s *Designs) startSession(project, slug, worktree, rebaseNote string, sc sessions.SessionCtx) wire.SessionResult {
	addr := project + ":" + slug
	res, err := s.sessions.CreateSession(wire.CreateSessionRequest{
		Project:      project,
		Dir:          worktree,
		MadeWorktree: true,
		Name:         slug,
		Ticket:       addr,
		Prompt:       harness.SkillCommand(s.projects.LaunchHarness(project), "gx-design", addr),
		RebaseNote:   rebaseNote,
	}, sc)
	switch {
	case err != nil:
		return wire.SessionResult{EpicCreated: true, StartError: err.Error()}
	case res.Refused:
		return wire.SessionResult{EpicCreated: true, StartError: res.Message, Reason: res.Reason, Role: res.Role, Model: res.Model}
	}
	return res
}

// Uncharted is the one rule behind EpicDetail.Deletable and the delete
// route: a map with no Destination, no tickets of any status, no saved promote
// copy and no live design session.
func (s *Designs) Uncharted(epicAddr string, e tickets.Epic) (bool, error) {
	if !unchartedMap(e) {
		return false, nil
	}
	if saved, err := promotecopy.Exists(filepath.Dir(e.Path), e.Name); err != nil || saved {
		return false, err
	}
	live, err := s.liveDesignSession(epicAddr)
	return live == nil, err
}

// unchartedMap is Uncharted without the live session check, which a promote
// does not make: it stops the session itself.
func unchartedMap(e tickets.Epic) bool {
	return e.IsMap && schema.Section(e.Body, "Destination") == "" && len(e.Tickets) == 0
}

// splitEpicAddr parses "project:epic", refusing anything else.
func splitEpicAddr(addr string) (project, epic string, refused *wire.SessionResult) {
	project, epic, ok := strings.Cut(addr, ":")
	if !ok || project == "" || epic == "" || strings.Contains(epic, "/") {
		res := sessions.Refusal(wire.ReasonSessionBadRequest, fmt.Sprintf("%q is not an epic address (want project:epic)", addr))
		return "", "", &res
	}
	return project, epic, nil
}

func (s *Designs) deleteWrite(w http.ResponseWriter, r *http.Request) {
	var req wire.DesignDeleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := s.deleteDesign(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}

// deleteDesign removes an uncharted design's epic directory. It re-checks the
// rule from disk under the lock designs open takes, so a session or a chart
// that lands first wins. Exited session records stay.
func (s *Designs) deleteDesign(req wire.DesignDeleteRequest) (wire.SessionResult, error) {
	project, epic, refused := splitEpicAddr(req.Epic)
	if refused != nil {
		return *refused, nil
	}
	dir, err := s.projects.Dir(project)
	if err != nil {
		return sessions.Refusal(wire.ReasonDesignUnknownEpic, err.Error()), nil
	}

	mu, _ := s.designOpens.LoadOrStore(req.Epic, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	epics, err := tickets.LoadResolved(project, dir)
	if err != nil {
		return wire.SessionResult{}, err
	}
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == epic })
	if i < 0 {
		return sessions.Refusal(wire.ReasonDesignUnknownEpic, fmt.Sprintf("no epic %s", req.Epic)), nil
	}
	if !epics[i].IsMap {
		return sessions.Refusal(wire.ReasonDesignNotMapEpic, fmt.Sprintf("%s is not a map epic", req.Epic)), nil
	}
	// Deleting would drop the unfinished row but keep the copy, which the next
	// start still turns into an Initiative.
	saved, err := promotecopy.Exists(dir, epic)
	if err != nil {
		return wire.SessionResult{}, err
	}
	if saved {
		return sessions.Refusal(ops.ReasonPromoteUnfinished, fmt.Sprintf("a promote of %s is unfinished, and its saved copy is at %s",
			req.Epic, promotecopy.Dir(dir, epic))), nil
	}
	uncharted, err := s.Uncharted(req.Epic, epics[i])
	if err != nil {
		return wire.SessionResult{}, err
	}
	if !uncharted {
		return sessions.Refusal(wire.ReasonDesignNotUncharted, fmt.Sprintf("%s is charted or has a live session", req.Epic)), nil
	}
	if err := s.forceRemoveDesign(project, epic); err != nil {
		return wire.SessionResult{}, err
	}
	if err := os.RemoveAll(epics[i].Path); err != nil {
		return wire.SessionResult{}, err
	}
	// Forgets a failed promote of this Design and publishes the delete.
	recordPromoteEnd(s, req.Epic, promoteMark{})
	return wire.SessionResult{}, nil
}

// forceRemoveDesign drops the map's design worktree and branch whatever they
// hold: deleting the Design discards its edits and commits. A map that never
// had either is a no-op.
func (s *Designs) forceRemoveDesign(project, epic string) error {
	defer s.designCleanups.lock(project + ":" + epic)()
	c, err := s.designCtxOf(project, epic)
	if err != nil {
		return err
	}
	return c.removeWorktreeAndBranch(true)
}

// LiveDesignSessionID is the ID of epicAddr's newest live design session
// leaving out excludeID, or "". For tests.
func (s *Designs) LiveDesignSessionID(epicAddr, excludeID string) string {
	live, err := s.liveDesignSessionExcept(epicAddr, excludeID)
	if err != nil || live == nil {
		return ""
	}
	return live.ID
}

// liveDesignSession is the session of the Design at epicAddr that has not
// exited and has the latest RunStartedAt, or nil. The Design page picks by the
// same key (webui/src/design/view.ts).
func (s *Designs) liveDesignSession(epicAddr string) (*wire.SessionInfo, error) {
	return s.liveDesignSessionExcept(epicAddr, "")
}

// liveDesignSessionExcept is liveDesignSession leaving out the session
// excludeID, so a caller never counts itself. Empty excludes none.
func (s *Designs) liveDesignSessionExcept(epicAddr, excludeID string) (*wire.SessionInfo, error) {
	list, err := s.sessions.ListSessions()
	if err != nil {
		return nil, err
	}
	var live *wire.SessionInfo
	for i := range list {
		in := &list[i]
		if in.ID != excludeID && isLiveDesignSession(*in, epicAddr) &&
			(live == nil || !in.RunStartedAt.Before(live.RunStartedAt)) {
			live = in
		}
	}
	return live, nil
}

// isLiveDesignSession reports whether in is a design session of the Design at
// epicAddr that has not exited.
func isLiveDesignSession(in wire.SessionInfo, epicAddr string) bool {
	return in.Design && in.Status.State != wire.SessionExited && oneoff.EpicAddress(in.Ticket) == epicAddr
}
