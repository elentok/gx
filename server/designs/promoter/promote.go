package promoter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicname"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/initiative"
	"github.com/elentok/gx/tickets/promotecopy"
)

// Write serves the promote route.
func (p *Promoter) Write(w http.ResponseWriter, r *http.Request) {
	var req ops.DesignPromoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// The request's context is left unused: stopping the calling session can
	// kill the caller, and the promote has to finish.
	res, err := p.promoteDesign(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}

// promoteDesign makes every check before anything is stopped, saved or
// deleted, and holds the lock designs open takes until the Initiative exists.
func (p *Promoter) promoteDesign(req ops.DesignPromoteRequest) (wire.SessionResult, error) {
	project, epic, refused := SplitEpicAddr(req.Epic)
	if refused != nil {
		return *refused, nil
	}

	defer p.host.LockOpen(req.Epic)()

	dir, reason, msg := MapEpicDir(p.projects, project, epic)
	if reason != "" {
		return sessions.Refusal(reason, msg), nil
	}
	e, found, err := loadEpic(dir, project, epic)
	if err != nil {
		return wire.SessionResult{}, err
	}
	if !found {
		return sessions.Refusal(wire.ReasonDesignUnknownEpic, fmt.Sprintf("no epic %s", req.Epic)), nil
	}
	if e.Initiative != "" {
		return sessions.Refusal(ops.ReasonPromoteMilestone, fmt.Sprintf("%s belongs to the Milestone of %s", req.Epic, e.Initiative)), nil
	}
	if !UnchartedMap(e) {
		return chartedRefusal(req.Epic), nil
	}
	// The Initiative takes the Design's name, so what the Design itself holds
	// does not count.
	own := epicname.Except{Copy: epic, Folder: epic, Branch: tickets.DesignBranch(e)}
	for _, name := range []string{epic, epic + "-design"} {
		why, err := epicname.TakenExcept(dir, project, name, own)
		if err != nil {
			return wire.SessionResult{}, err
		}
		if why != "" {
			return sessions.Refusal(ops.ReasonPromoteNameTaken, why), nil
		}
	}
	if strings.TrimSpace(req.Findings) == "" {
		return sessions.Refusal(wire.ReasonEmptyPrompt, "findings are required"), nil
	}
	if err := promotecopy.Writable(dir); err != nil {
		return copyUnwritableRefusal(err), nil
	}

	images, err := epicImages(e.Path)
	if err != nil {
		return wire.SessionResult{}, err
	}
	saved := promotecopy.Copy{Name: epic, Body: e.Body, Findings: req.Findings, Unfinished: true}
	if p.workspaces != nil {
		saved.Workspace = p.workspaces.Workspace(req.Epic)
	}
	saved.Files, err = epicwrite.ListAttachedFiles(e.Path)
	if err != nil {
		return wire.SessionResult{}, err
	}
	if err := p.ignoreFiles(saved.Files); err != nil {
		return copyUnwritableRefusal(err), nil
	}
	if err := promotecopy.Save(dir, saved, images); err != nil {
		return copyUnwritableRefusal(err), nil
	}

	res, err := p.host.StopSessions(req.Epic)
	end := p.beginPromote(req.Epic)
	var o outcome
	if err != nil || res.Refused {
		o = kept(e.Path, res, err)
	} else {
		o = p.replaceDesign(dir, project, epic)
	}
	end(o)
	switch o.kind {
	case outcomeHalted:
		// As after a crash: the copy stays.
		return wire.SessionResult{}, nil
	case outcomeKept:
		// The Design is still there and holds the inputs itself.
		return o.res, errors.Join(o.err, promotecopy.Remove(dir, epic))
	}
	return o.res, nil
}

// replaceDesign removes the uncharted Design and creates the Initiative from the
// saved copy.
func (p *Promoter) replaceDesign(projectDir, project, epic string) outcome {
	addr := project + ":" + epic
	mapDir := filepath.Join(projectDir, epic)
	// Before the removal: after it the copy is the only holder of the inputs.
	c, err := promotecopy.Read(projectDir, epic)
	if err != nil {
		return unfinished(projectDir, addr, epic, err)
	}
	unlock := sync.OnceFunc(p.host.LockStats(addr))
	defer unlock()
	e, found, err := loadEpic(projectDir, project, epic)
	if err != nil {
		return kept(mapDir, wire.SessionResult{}, err)
	}
	if !found || !UnchartedMap(e) {
		unlock()
		p.refresh(addr)
		return kept(mapDir, chartedRefusal(addr), nil)
	}
	if err := p.removeDesign(projectDir, project, epic); err != nil {
		if mapFileExists(mapDir) {
			return kept(mapDir, wire.SessionResult{}, err)
		}
		// The map file is gone, so there is no Design to go back to.
		p.log.Warn("remove promoted design", "design", addr, "err", err)
	}
	if chatdrafts.HookArmed(p.hookDir, chatdrafts.HookPromoteHalt) {
		return outcome{kind: outcomeHalted}
	}
	return p.createFromCopy(projectDir, project, c, unlock, p.host.StartSession)
}

// removeDesign removes the map's worktree, branch and folder.
func (p *Promoter) removeDesign(projectDir, project, epic string) error {
	if err := p.host.RemoveDesign(project, epic); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(projectDir, epic))
}

// createFromCopy creates the Initiative from the copy c of a removed Design,
// places it in the copy's workspace, removes the copy and starts the
// Initiative's session with start, when not nil. A failed create leaves the copy
// and no part of the Initiative. A failed start leaves the Initiative, and the
// answer carries the start error.
//
// The caller holds the map's design-stats lock, taken before the removal, so a
// late stats write finds the Design or an epic that is no map. createFromCopy
// calls unlock once the create is over.
func (p *Promoter) createFromCopy(projectDir, project string, c promotecopy.Copy, unlock func(), start func(project, slug string) wire.SessionResult) outcome {
	addr := project + ":" + c.Name
	chatdrafts.HookHold(p.hookDir, chatdrafts.HookPromoteHoldRemoved)
	err := p.createInitiative(projectDir, c)
	unlock()
	// Before the placement, as openNewDesign explains.
	p.refresh(addr)
	if err != nil {
		return unfinished(projectDir, addr, c.Name, err)
	}
	if p.workspaces != nil {
		if err := p.workspaces.SetMember(addr, c.Workspace); err != nil {
			p.log.Warn("place the Initiative in its workspace", "epic", addr, "err", err)
		}
	}
	p.removeCopy(projectDir, c.Name)
	chatdrafts.HookHold(p.hookDir, chatdrafts.HookPromoteHoldStart)
	res := wire.SessionResult{EpicCreated: true}
	// After the placement: the session joins the Initiative's workspace.
	if start != nil {
		started := start(project, c.Name)
		res.Session = started.Session
		if started.Refused {
			res.StartError = started.Message
		}
	}
	return created(res)
}

func (p *Promoter) refresh(addr string) {
	if err := p.idx.Refresh(); err != nil {
		p.log.Warn("refresh index after promote", "design", addr, "err", err)
	}
}

// removeCopy removes the copy of a created Initiative. A failure is only logged:
// the next server start tries again.
func (p *Promoter) removeCopy(projectDir, name string) {
	if err := promotecopy.Remove(projectDir, name); err != nil {
		p.log.Warn("remove the copy of a finished promote", "copy", promotecopy.Dir(projectDir, name), "err", err)
	}
}

func (p *Promoter) createInitiative(projectDir string, c promotecopy.Copy) error {
	epicPath := filepath.Join(projectDir, c.Name)
	if _, err := os.Stat(epicPath); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cannot create the Initiative over %s (stat: %v)", epicPath, err)
	}
	_, err := epicwrite.CreateInitiative(p.conversationsDir, projectDir, c.Name, designPrompt(c.Body), c.Findings)
	if err == nil {
		err = fsutil.CopyFiles(c.Images, filepath.Join(epicPath, "images"))
	}
	if err == nil {
		err = p.copyFiles(c.Files, epicPath)
	}
	// After the writes, so the hook also covers the removal of a half-made folder.
	if err == nil && chatdrafts.HookArmed(p.hookDir, chatdrafts.HookPromoteCreateFail) {
		err = errors.New("test hook: create forced to fail")
	}
	if err != nil {
		return errors.Join(err, os.RemoveAll(epicPath))
	}
	return nil
}

// ignoreFiles keeps files out of the store's git, before any copy of them.
func (p *Promoter) ignoreFiles(files []epicwrite.AttachedFile) error {
	if len(files) == 0 {
		return nil
	}
	return epicwrite.IgnoreAttachedFiles(p.ticketStore)
}

func (p *Promoter) copyFiles(files []epicwrite.AttachedFile, epicDir string) error {
	if err := p.ignoreFiles(files); err != nil {
		return err
	}
	return epicwrite.CopyAttachedFiles(files, epicDir)
}

// designPrompt is a Design body without the heading that opens it: the new
// Initiative writes its own. Only the first line is looked at, so the same
// heading later in the person's text stays.
func designPrompt(body string) string {
	first, rest, _ := strings.Cut(strings.TrimLeft(body, "\r\n"), "\n")
	if strings.TrimSpace(first) != "## "+initiative.InitialPrompt {
		return body
	}
	return strings.TrimLeft(rest, "\r\n")
}

// epicImages lists every file of the epic's images/ folder. The map's Images:
// list is not read: a prompt with its own headings can move it anywhere.
func epicImages(epicPath string) ([]string, error) {
	dir := filepath.Join(epicPath, "images")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}
	return files, nil
}

func loadEpic(projectDir, project, epic string) (tickets.Epic, bool, error) {
	epics, err := tickets.LoadResolved(project, projectDir)
	if err != nil {
		return tickets.Epic{}, false, err
	}
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == epic })
	if i < 0 {
		return tickets.Epic{}, false, nil
	}
	return epics[i], true, nil
}

func chartedRefusal(addr string) wire.SessionResult {
	return sessions.Refusal(wire.ReasonDesignNotUncharted, fmt.Sprintf("%s is charted", addr))
}

func copyUnwritableRefusal(err error) wire.SessionResult {
	return sessions.Refusal(ops.ReasonPromoteCopyUnwritable, fmt.Sprintf("cannot save a copy of the inputs: %v", err))
}
