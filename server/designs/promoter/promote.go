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

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/initiative"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicname"
	"github.com/elentok/gx/tickets/epicwrite"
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
	if err := promotecopy.Save(dir, saved, images); err != nil {
		return copyUnwritableRefusal(err), nil
	}

	res, err := p.host.StopSessions(req.Epic)
	if err != nil || res.Refused {
		p.beginPromote(req.Epic, e.Path)(res, err, initiative.UnfinishedPromote{})
	} else {
		res, err = p.createFromCopy(dir, project, epic, p.host.StartSession, func() (wire.SessionResult, error) {
			res, err := p.removePromoted(dir, project, epic)
			if err == nil && !res.Refused && chatdrafts.HookArmed(p.hookDir, chatdrafts.HookPromoteHalt) {
				err = errPromoteHalted
			}
			return res, err
		})
	}
	// Before the removal of the copy below: a crash keeps it.
	if errors.Is(err, errPromoteHalted) {
		return wire.SessionResult{}, nil
	}
	if err != nil || res.Refused {
		// The Design is still there and holds the inputs itself.
		return res, errors.Join(err, promotecopy.Remove(dir, epic))
	}
	return res, nil
}

// errPromoteHalted is the promote-halt test hook acting as a crash.
var errPromoteHalted = errors.New("test hook: promote halted")

// removePromoted removes the map's worktree, branch and folder. A refusal or an
// error means the map file is still there.
func (p *Promoter) removePromoted(projectDir, project, epic string) (wire.SessionResult, error) {
	addr := project + ":" + epic
	e, found, err := loadEpic(projectDir, project, epic)
	if err != nil {
		return wire.SessionResult{}, err
	}
	if !found || !UnchartedMap(e) {
		return chartedRefusal(addr), nil
	}
	err = p.host.RemoveDesign(project, epic)
	if err == nil {
		err = os.RemoveAll(e.Path)
	}
	// A removal that failed after it took the map file leaves no Design, so the
	// promote goes on and the copy stays if it cannot finish.
	if err != nil {
		if mapFileExists(e.Path) {
			return wire.SessionResult{}, err
		}
		p.log.Warn("remove promoted design", "design", addr, "err", err)
	}
	return wire.SessionResult{}, nil
}

// createFromCopy creates the Initiative from the saved copy name, places it in
// the copy's workspace, removes the copy and starts the Initiative's session
// with start, when not nil. removeDesign, when not nil, runs first, and its
// refusal or error means the Design is still there, except a leftoverError. A
// failed create is no error: the answer says so, the copy stays and no part of
// the Initiative does. A failed start is none either: the Initiative stays and
// the answer carries the start error.
func (p *Promoter) createFromCopy(projectDir, project, name string, start func(project, slug string) wire.SessionResult, removeDesign func() (wire.SessionResult, error)) (res wire.SessionResult, err error) {
	addr := project + ":" + name
	end := p.beginPromote(addr, filepath.Join(projectDir, name))
	var unfinished initiative.UnfinishedPromote
	defer func() { end(res, err, unfinished) }()
	c, res, unfinished, err := p.replaceDesign(projectDir, addr, name, removeDesign)
	if err != nil {
		return res, err
	}
	// Before the placement, as openNewDesign explains. A refusal needs it too:
	// the page must know a map file written since the last rescan.
	if err := p.idx.Refresh(); err != nil {
		p.log.Warn("refresh index after promote", "design", addr, "err", err)
	}
	if res.Refused || !res.EpicCreated {
		return res, nil
	}
	if p.workspaces != nil {
		if err := p.workspaces.SetMember(addr, c.Workspace); err != nil {
			p.log.Warn("place the Initiative in its workspace", "epic", addr, "err", err)
		}
	}
	if err := promotecopy.Remove(projectDir, name); err != nil {
		p.log.Warn("remove the copy of a finished promote", "copy", promotecopy.Dir(projectDir, name), "err", err)
	}
	chatdrafts.HookHold(p.hookDir, chatdrafts.HookPromoteHoldStart)
	// After the placement: the session joins the Initiative's workspace.
	if start != nil {
		started := start(project, name)
		res.Session = started.Session
		if started.Refused {
			res.StartError = started.Message
		}
	}
	return res, nil
}

// replaceDesign holds the map's design-stats lock over the removal and the
// create, so a late stats write finds the Design or an epic that is no map. A
// failed create, or a leftoverError of removeDesign, returns no error but a
// filled UnfinishedPromote.
func (p *Promoter) replaceDesign(projectDir, addr, name string, removeDesign func() (wire.SessionResult, error)) (promotecopy.Copy, wire.SessionResult, initiative.UnfinishedPromote, error) {
	defer p.host.LockStats(addr)()
	var none initiative.UnfinishedPromote
	unfinished := func(cause error) (promotecopy.Copy, wire.SessionResult, initiative.UnfinishedPromote, error) {
		res, row := unfinishedAnswer(projectDir, addr, name, cause)
		return promotecopy.Copy{}, res, row, nil
	}
	if removeDesign != nil {
		res, err := removeDesign()
		if leftover, ok := errors.AsType[leftoverError](err); ok {
			return unfinished(leftover)
		}
		if err != nil || res.Refused {
			return promotecopy.Copy{}, res, none, err
		}
	}
	chatdrafts.HookHold(p.hookDir, chatdrafts.HookPromoteHoldRemoved)
	c, err := p.createInitiative(projectDir, name)
	if err != nil {
		return unfinished(err)
	}
	return c, wire.SessionResult{EpicCreated: true}, none, nil
}

// unfinishedAnswer is the answer and the row of a promote that left its copy.
func unfinishedAnswer(projectDir, addr, name string, cause error) (wire.SessionResult, initiative.UnfinishedPromote) {
	copyDir := promotecopy.Dir(projectDir, name)
	return wire.SessionResult{
		Reason:  ops.ReasonPromoteDesignDeleted,
		Message: fmt.Sprintf("the Design was deleted, but the Initiative was not created: %v. The saved copy of the inputs is at %s", cause, copyDir),
	}, initiative.UnfinishedPromote{Address: addr, Error: cause.Error(), CopyPath: copyDir}
}

func (p *Promoter) createInitiative(projectDir, name string) (promotecopy.Copy, error) {
	c, err := promotecopy.Read(projectDir, name)
	if err != nil {
		return c, err
	}
	epicPath := filepath.Join(projectDir, c.Name)
	if _, err := os.Stat(epicPath); !errors.Is(err, fs.ErrNotExist) {
		return c, fmt.Errorf("cannot create the Initiative over %s (stat: %v)", epicPath, err)
	}
	_, err = epicwrite.CreateInitiative(p.conversationsDir, projectDir, c.Name, c.Body, c.Findings)
	if err == nil {
		err = fsutil.CopyFiles(c.Images, filepath.Join(epicPath, "images"))
	}
	// After the writes, so the hook also covers the removal of a half-made folder.
	if err == nil && chatdrafts.HookArmed(p.hookDir, chatdrafts.HookPromoteCreateFail) {
		err = errors.New("test hook: create forced to fail")
	}
	if err != nil {
		return c, errors.Join(err, os.RemoveAll(epicPath))
	}
	return c, nil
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
