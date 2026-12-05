package designs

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
	"github.com/elentok/gx/server/wire/initiative"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/promotecopy"
)

func retryPromoteWrite(s *Designs, w http.ResponseWriter, r *http.Request) {
	var req ops.DesignRetryPromoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// The request's context is left unused, as in promoteWrite.
	res, err := retryPromote(s, req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}

// retryPromote runs one attempt per address at a time: a press during a running
// one gets its answer.
func retryPromote(s *Designs, req ops.DesignRetryPromoteRequest) (wire.SessionResult, error) {
	project, epic, refused := splitEpicAddr(req.Epic)
	if refused != nil {
		return *refused, nil
	}
	return oneFinish(s, req.Epic, func() (wire.SessionResult, error) {
		loaded, _ := s.promotes.Load(req.Epic)
		if mark, _ := loaded.(promoteMark); mark.unfinished == (initiative.UnfinishedPromote{}) {
			return sessions.Refusal(ops.ReasonPromoteNothingToRetry, fmt.Sprintf("%s has no unfinished promote", req.Epic)), nil
		}
		dir, err := s.projects.Dir(project)
		if err != nil {
			return sessions.Refusal(wire.ReasonDesignUnknownEpic, err.Error()), nil
		}
		return finishPromote(s, dir, project, epic, s.startInitiative)
	})
}

// oneFinish runs finish alone for addr: it joins a running one and holds the
// lock designs open takes.
func oneFinish(s *Designs, addr string, finish func() (wire.SessionResult, error)) (wire.SessionResult, error) {
	v, err, _ := s.promoteRetries.Do(addr, func() (any, error) {
		mu, _ := s.designOpens.LoadOrStore(addr, &sync.Mutex{})
		mu.(*sync.Mutex).Lock()
		defer mu.(*sync.Mutex).Unlock()
		return finish()
	})
	res, _ := v.(wire.SessionResult)
	return res, err
}

// FinishPromotes finishes every promote that a stop or crash of the server cut
// off, and starts no session. Not a method: Designs is at its method limit.
func FinishPromotes(s *Designs) {
	dirs, err := tickets.ProjectDirs(s.ticketStore)
	if err != nil {
		s.log.Warn("list projects to finish promotes", "err", err)
		return
	}
	for _, dir := range dirs {
		copies, err := promotecopy.List(dir)
		if err != nil {
			s.log.Warn("list unfinished promotes", "dir", dir, "err", err)
			continue
		}
		for _, c := range copies {
			project := tickets.ProjectName(dir)
			addr := project + ":" + c.Name
			_, err := oneFinish(s, addr, func() (wire.SessionResult, error) {
				return finishAtStart(s, dir, project, c.Name)
			})
			if err != nil {
				s.log.Warn("finish promote at start", "design", addr, "err", err)
			}
		}
	}
}

func finishAtStart(s *Designs, projectDir, project, name string) (wire.SessionResult, error) {
	addr := project + ":" + name
	// The socket already serves: a mark or a gone copy means a request of this
	// run got here first.
	if _, ran := s.promotes.Load(addr); ran {
		return wire.SessionResult{}, nil
	}
	if exists, err := promotecopy.Exists(projectDir, name); err != nil || !exists {
		return wire.SessionResult{}, err
	}
	mapDir := filepath.Join(projectDir, name)
	end := s.beginPromote(addr, mapDir)
	if err := stopBeforeFinish(s, projectDir, project, name); err != nil {
		res, unfinished := unfinishedAnswer(projectDir, addr, name, err)
		end(res, nil, unfinished)
		return res, nil
	}
	return finishPromote(s, projectDir, project, name, nil)
}

// stopBeforeFinish stops the sessions of a promote cut before it stopped them.
// A charted map keeps them. It runs outside the design-stats lock: a session
// exit stamps the stats.
func stopBeforeFinish(s *Designs, projectDir, project, name string) error {
	if !tickets.IsInitiativeEpic(filepath.Join(projectDir, name)) {
		charted, err := chartedLeftover(projectDir, project, name)
		if err != nil || charted {
			return err
		}
	}
	res, err := stopDesignSessions(s, project+":"+name)
	if err == nil && res.Refused {
		err = errors.New(res.Message)
	}
	return err
}

// finishPromote ends a promote that removed its Design, wholly or in part, and
// left its copy. A nil start starts no session.
func finishPromote(s *Designs, projectDir, project, name string, start func(project, slug string) wire.SessionResult) (wire.SessionResult, error) {
	// The name is held while the copy exists, so an Initiative there came from
	// this copy. Tested first: it also reads as a charted map.
	if tickets.IsInitiativeEpic(filepath.Join(projectDir, name)) {
		return finishCreated(s, projectDir, project+":"+name, name)
	}
	return createFromCopy(s, projectDir, project, name, start, func() (wire.SessionResult, error) {
		return removeLeftovers(s, projectDir, project, name)
	})
}

// finishCreated removes the copy of an Initiative that was already created,
// after writing the images the cut left out.
func finishCreated(s *Designs, projectDir, addr, name string) (wire.SessionResult, error) {
	mapDir := filepath.Join(projectDir, name)
	end := s.beginPromote(addr, mapDir)
	res := wire.SessionResult{EpicCreated: true}
	var unfinished initiative.UnfinishedPromote
	if err := restoreImages(projectDir, name, filepath.Join(mapDir, "images")); err != nil {
		res, unfinished = unfinishedAnswer(projectDir, addr, name, err)
	} else if err := promotecopy.Remove(projectDir, name); err != nil {
		s.log.Warn("remove the copy of a finished promote", "copy", promotecopy.Dir(projectDir, name), "err", err)
	}
	end(res, nil, unfinished)
	return res, nil
}

// restoreImages writes the images of the copy name that dest lacks.
func restoreImages(projectDir, name, dest string) error {
	c, err := promotecopy.Read(projectDir, name)
	if err != nil {
		return err
	}
	var missing []string
	for _, image := range c.Images {
		_, err := os.Stat(filepath.Join(dest, filepath.Base(image)))
		if errors.Is(err, fs.ErrNotExist) {
			missing = append(missing, image)
		} else if err != nil {
			return err
		}
	}
	return fsutil.CopyFiles(missing, dest)
}

// leftoverError is a failed removal of what an unfinished promote left. The
// Design is already gone, so it answers as a failed create does.
type leftoverError struct{ error }

// removeLeftovers removes what is left of the Design. A map that was charted
// since is kept whole, and only the copy goes: a promote never discards
// decisions.
func removeLeftovers(s *Designs, projectDir, project, epic string) (wire.SessionResult, error) {
	charted, err := chartedLeftover(projectDir, project, epic)
	if err != nil {
		return wire.SessionResult{}, leftoverError{err}
	}
	if charted {
		if err := promotecopy.Remove(projectDir, epic); err != nil {
			return wire.SessionResult{}, leftoverError{err}
		}
		return chartedRefusal(project + ":" + epic), nil
	}
	err = s.forceRemoveDesign(project, epic)
	if err == nil {
		err = os.RemoveAll(filepath.Join(projectDir, epic))
	}
	if err != nil {
		return wire.SessionResult{}, leftoverError{err}
	}
	return wire.SessionResult{}, nil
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
	return !found || !unchartedMap(e), nil
}
