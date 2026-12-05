package designs

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/initiative"
	"github.com/elentok/gx/server/wire/ops"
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
	v, err, _ := s.promoteRetries.Do(req.Epic, func() (any, error) {
		mu, _ := s.designOpens.LoadOrStore(req.Epic, &sync.Mutex{})
		mu.(*sync.Mutex).Lock()
		defer mu.(*sync.Mutex).Unlock()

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
	res, _ := v.(wire.SessionResult)
	return res, err
}

// finishPromote ends a promote that removed its Design, wholly or in part, and
// created no Initiative. A nil start starts no session.
func finishPromote(s *Designs, projectDir, project, name string, start func(project, slug string) wire.SessionResult) (wire.SessionResult, error) {
	return createFromCopy(s, projectDir, project, name, start, func() (wire.SessionResult, error) {
		return removeLeftovers(s, projectDir, project, name)
	})
}

// leftoverError is a failed removal of what an unfinished promote left. The
// Design is already gone, so it answers as a failed create does.
type leftoverError struct{ error }

// removeLeftovers removes what is left of the Design. A map that was charted
// since is kept whole, and only the copy goes: a promote never discards
// decisions.
func removeLeftovers(s *Designs, projectDir, project, epic string) (wire.SessionResult, error) {
	addr := project + ":" + epic
	path := filepath.Join(projectDir, epic)
	if mapFileExists(path) {
		e, found, err := loadEpic(projectDir, project, epic)
		if err != nil {
			return wire.SessionResult{}, leftoverError{err}
		}
		if !found || !unchartedMap(e) {
			if err := promotecopy.Remove(projectDir, epic); err != nil {
				return wire.SessionResult{}, leftoverError{err}
			}
			return chartedRefusal(addr), nil
		}
	}
	err := s.forceRemoveDesign(project, epic)
	if err == nil {
		err = os.RemoveAll(path)
	}
	if err != nil {
		return wire.SessionResult{}, leftoverError{err}
	}
	return wire.SessionResult{}, nil
}
