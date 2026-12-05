package designs

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicname"
	"github.com/elentok/gx/tickets/promotecopy"
)

// errPromoteNotBuilt answers a promote that passed every check, so that no
// caller reads it as a success.
var errPromoteNotBuilt = errors.New("designs promote is not built yet: every check passed and nothing changed")

func promoteWrite(s *Designs, w http.ResponseWriter, r *http.Request) {
	var req ops.DesignPromoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := promoteDesign(s, req)
	switch {
	case errors.Is(err, errPromoteNotBuilt):
		http.Error(w, err.Error(), http.StatusNotImplemented)
	case err != nil:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	default:
		wire.WriteJSON(w, res)
	}
}

// promoteDesign makes every check before anything is stopped, saved or
// deleted, under the lock designs open takes.
func promoteDesign(s *Designs, req ops.DesignPromoteRequest) (wire.SessionResult, error) {
	project, epic, refused := splitEpicAddr(req.Epic)
	if refused != nil {
		return *refused, nil
	}

	mu, _ := s.designOpens.LoadOrStore(req.Epic, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	dir, reason, msg := s.mapEpicDir(project, epic)
	if reason != "" {
		return sessions.Refusal(reason, msg), nil
	}
	epics, err := tickets.LoadResolved(project, dir)
	if err != nil {
		return wire.SessionResult{}, err
	}
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == epic })
	if i < 0 {
		return sessions.Refusal(wire.ReasonDesignUnknownEpic, fmt.Sprintf("no epic %s", req.Epic)), nil
	}
	e := epics[i]
	if e.Initiative != "" {
		return sessions.Refusal(ops.ReasonPromoteMilestone, fmt.Sprintf("%s belongs to the Milestone of %s", req.Epic, e.Initiative)), nil
	}
	if !unchartedMap(e) {
		return sessions.Refusal(wire.ReasonDesignNotUncharted, fmt.Sprintf("%s is charted", req.Epic)), nil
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
		return sessions.Refusal(ops.ReasonPromoteCopyUnwritable, fmt.Sprintf("cannot save a copy of the inputs: %v", err)), nil
	}
	return wire.SessionResult{}, errPromoteNotBuilt
}
