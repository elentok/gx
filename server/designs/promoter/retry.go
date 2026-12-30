package promoter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/promotecopy"
)

// RetryWrite serves the promote-retry route.
func (p *Promoter) RetryWrite(w http.ResponseWriter, r *http.Request) {
	var req ops.DesignRetryPromoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// The request's context is left unused, as in Write.
	wire.WriteJSON(w, p.retryPromote(req))
}

// retryPromote runs one attempt per address at a time: a press during a running
// one gets its answer.
func (p *Promoter) retryPromote(req ops.DesignRetryPromoteRequest) wire.SessionResult {
	project, epic, refused := SplitEpicAddr(req.Epic)
	if refused != nil {
		return *refused
	}
	return p.oneFinish(req.Epic, func() wire.SessionResult {
		loaded, _ := p.promotes.Load(req.Epic)
		if mark, _ := loaded.(promoteMark); mark.unfinished == nil {
			return sessions.Refusal(ops.ReasonPromoteNothingToRetry, fmt.Sprintf("%s has no unfinished promote", req.Epic))
		}
		dir, err := p.projects.Dir(project)
		if err != nil {
			return sessions.Refusal(wire.ReasonDesignUnknownEpic, err.Error())
		}
		end := p.beginPromote(req.Epic)
		o := p.finishPromote(dir, project, epic, p.host.StartSession)
		end(o)
		return o.res
	})
}

// oneFinish runs finish alone for addr: it joins a running one and holds the
// lock designs open takes.
func (p *Promoter) oneFinish(addr string, finish func() wire.SessionResult) wire.SessionResult {
	v, _, _ := p.promoteRetries.Do(addr, func() (any, error) {
		defer p.host.LockOpen(addr)()
		return finish(), nil
	})
	res, _ := v.(wire.SessionResult)
	return res
}

// FinishPromotes finishes every promote that a stop or crash of the server cut
// off, and starts no session.
func (p *Promoter) FinishPromotes() {
	dirs, err := tickets.ProjectDirs(p.ticketStore)
	if err != nil {
		p.log.Warn("list projects to finish promotes", "err", err)
		return
	}
	for _, dir := range dirs {
		names, err := promotecopy.List(dir)
		if err != nil {
			p.log.Warn("list unfinished promotes", "dir", dir, "err", err)
			continue
		}
		for _, name := range names {
			project := tickets.ProjectName(dir)
			p.oneFinish(project+":"+name, func() wire.SessionResult {
				return p.finishAtStart(dir, project, name)
			})
		}
	}
}

func (p *Promoter) finishAtStart(projectDir, project, name string) wire.SessionResult {
	addr := project + ":" + name
	// The socket already serves: a mark or a gone copy means a request of this
	// run got here first.
	if _, ran := p.promotes.Load(addr); ran {
		return wire.SessionResult{}
	}
	// A copy that cannot be looked into goes on, to fail as an unfinished row.
	if exists, err := promotecopy.Exists(projectDir, name); err == nil && !exists {
		return wire.SessionResult{}
	}
	end := p.beginPromote(addr)
	var o outcome
	if err := p.stopBeforeFinish(projectDir, project, name); err != nil {
		o = unfinished(projectDir, addr, name, err)
	} else {
		o = p.finishPromote(projectDir, project, name, nil)
	}
	end(o)
	return o.res
}

// stopBeforeFinish stops the sessions of a promote cut before it stopped them.
// A charted map keeps them. It runs outside the design-stats lock: a session
// exit stamps the stats.
func (p *Promoter) stopBeforeFinish(projectDir, project, name string) error {
	if !tickets.IsInitiativeEpic(filepath.Join(projectDir, name)) {
		charted, err := chartedLeftover(projectDir, project, name)
		if err != nil || charted {
			return err
		}
	}
	res, err := p.host.StopSessions(project + ":" + name)
	if err == nil && res.Refused {
		err = errors.New(res.Message)
	}
	return err
}

// finishPromote ends a promote that left its copy, with its Design removed,
// wholly or in part, or not yet. A nil start starts no session. A map that was
// charted since is kept whole, and only the copy goes: a promote never discards
// decisions. A failure to remove what is left of the Design leaves the promote
// unfinished, as a failed create does.
func (p *Promoter) finishPromote(projectDir, project, name string, start func(project, slug string) wire.SessionResult) outcome {
	addr := project + ":" + name
	mapDir := filepath.Join(projectDir, name)
	// The name is held while the copy exists, so an Initiative there came from
	// this copy. Tested first: it also reads as a charted map.
	if tickets.IsInitiativeEpic(mapDir) {
		return p.finishCreated(projectDir, addr, name)
	}
	unlock := sync.OnceFunc(p.host.LockStats(addr))
	defer unlock()
	fail := func(cause error) outcome {
		unlock()
		p.refresh(addr)
		return unfinished(projectDir, addr, name, cause)
	}
	charted, err := chartedLeftover(projectDir, project, name)
	if err != nil {
		return fail(err)
	}
	if charted {
		if err := promotecopy.Remove(projectDir, name); err != nil {
			return fail(err)
		}
		unlock()
		p.refresh(addr)
		return kept(mapDir, chartedRefusal(addr), nil)
	}
	// Before the removal, as in replaceDesign.
	c, err := promotecopy.Read(projectDir, name)
	if err != nil {
		return fail(err)
	}
	if err := p.removeDesign(projectDir, project, name); err != nil {
		return fail(err)
	}
	return p.createFromCopy(projectDir, project, c, unlock, start)
}

// finishCreated removes the copy of an Initiative that was already created,
// after writing the images and files the cut left out.
func (p *Promoter) finishCreated(projectDir, addr, name string) outcome {
	if err := p.restoreInputs(projectDir, name, filepath.Join(projectDir, name)); err != nil {
		return unfinished(projectDir, addr, name, err)
	}
	p.removeCopy(projectDir, name)
	return created(wire.SessionResult{EpicCreated: true})
}

// restoreInputs writes the images and files of the copy name that the epic at
// epicDir lacks.
func (p *Promoter) restoreInputs(projectDir, name, epicDir string) error {
	c, err := promotecopy.Read(projectDir, name)
	if err != nil {
		return err
	}
	images := filepath.Join(epicDir, "images")
	missingImages, err := lacking(c.Images, func(image string) string {
		return filepath.Join(images, filepath.Base(image))
	})
	if err != nil {
		return err
	}
	if err := fsutil.CopyFiles(missingImages, images); err != nil {
		return err
	}
	missingFiles, err := lacking(c.Files, func(f epicwrite.AttachedFile) string {
		return epicwrite.AttachedPath(epicDir, f)
	})
	if err != nil {
		return err
	}
	return p.copyFiles(missingFiles, epicDir)
}

// lacking returns the items whose destination does not exist.
func lacking[T any](items []T, dest func(T) string) ([]T, error) {
	var missing []T
	for _, item := range items {
		_, err := os.Stat(dest(item))
		if errors.Is(err, fs.ErrNotExist) {
			missing = append(missing, item)
		} else if err != nil {
			return nil, err
		}
	}
	return missing, nil
}

// chartedLeftover reports whether a map file is still there and was given a
// Destination or tickets.
func chartedLeftover(projectDir, project, epic string) (bool, error) {
	if !mapFileExists(filepath.Join(projectDir, epic)) {
		return false, nil
	}
	e, found, err := loadEpic(projectDir, project, epic)
	if err != nil {
		return false, err
	}
	return !found || !UnchartedMap(e), nil
}
