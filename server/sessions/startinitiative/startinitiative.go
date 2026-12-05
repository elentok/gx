// Package startinitiative starts the `/gx-initiative` session of an Initiative.
// It sits above server/sessions: the root hands it a Host that creates the
// session.
package startinitiative

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sync"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	wireinitiative "github.com/elentok/gx/server/wire/initiative"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/initiative"
)

// Skill is the skill the session starts from.
const Skill = "gx-initiative"

// Host is what the starter needs from the rest of the server.
type Host interface {
	// Epics is the project's epics as of now, not as of the last scan; an error
	// means the project is unknown.
	Epics(project string) ([]tickets.Epic, error)
	SessionMetas() ([]sessions.Meta, error)
	LaunchHarness(project string) string
	// TrunkCheckout is the project's trunk checkout; empty when it has none.
	TrunkCheckout(project string) string
	// CreateSession creates a session that records initiative in its meta.
	CreateSession(req wire.CreateSessionRequest, initiative string) (wire.SessionResult, error)
	// Workspace and SetMember are the workspace store's.
	Workspace(key string) string
	SetMember(key, workspace string) error
	// Changed tells open pages that the Initiative at address changed.
	Changed(address string)
}

// Starter starts the sessions.
type Starter struct {
	host Host

	// startMu makes the running-session lookup and the create one step.
	startMu sync.Mutex
	errMu   sync.Mutex
	errs    map[string]string
}

// New builds a Starter over host.
func New(host Host) *Starter { return &Starter{host: host, errs: map[string]string{}} }

// Prompt is the session's first prompt.
func Prompt(harnessName, project, slug string) string {
	return harness.SkillCommand(harnessName, Skill, project+":"+slug)
}

func refusal(msg string) wire.SessionResult {
	return wire.SessionResult{Refused: true, Reason: wire.ReasonSessionBadRequest, Message: msg}
}

// Running is the session started for the Initiative that has not exited, or nil.
func (s *Starter) Running(project, slug string) (*wire.SessionInfo, error) {
	metas, err := s.host.SessionMetas()
	if err != nil {
		return nil, err
	}
	address := project + ":" + slug
	i := slices.IndexFunc(metas, func(m sessions.Meta) bool {
		return m.Initiative == address && m.Status.State != wire.SessionExited
	})
	if i < 0 {
		return nil, nil
	}
	info := metas[i].Info()
	return &info, nil
}

// StartError is the message of the Initiative's last failed start, empty after a
// successful one. It lives only as long as the server.
func (s *Starter) StartError(project, slug string) string {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return s.errs[project+":"+slug]
}

// Start answers with the Initiative's running session, else starts one in the
// project's trunk checkout. Every failure is a refused result, so a caller has
// one message to show; it is also kept for StartError.
func (s *Starter) Start(project, slug string) wire.SessionResult {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	res := s.start(project, slug)
	msg := ""
	if res.Refused {
		msg = res.Message
	}
	address := project + ":" + slug
	if s.keepError(address, msg) {
		// A failed start creates no session, so nothing else tells the page.
		s.host.Changed(address)
	}
	return res
}

// keepError stores the start error, empty for none, and reports a change.
func (s *Starter) keepError(address, msg string) bool {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	if s.errs[address] == msg {
		return false
	}
	if msg == "" {
		delete(s.errs, address)
	} else {
		s.errs[address] = msg
	}
	return true
}

func (s *Starter) start(project, slug string) wire.SessionResult {
	running, err := s.Running(project, slug)
	if err != nil {
		return refusal(err.Error())
	}
	if running != nil {
		return wire.SessionResult{Session: running}
	}
	checkout := s.host.TrunkCheckout(project)
	if checkout == "" {
		return refusal(fmt.Sprintf("project %s has no trunk checkout", project))
	}
	address := project + ":" + slug
	// No Harness: the create takes the launch harness and refuses it itself.
	res, err := s.host.CreateSession(wire.CreateSessionRequest{
		Project: project,
		Dir:     checkout,
		Prompt:  Prompt(s.host.LaunchHarness(project), project, slug),
		Tier:    agent.TierStrongest,
	}, address)
	if err != nil {
		return refusal(err.Error())
	}
	if res.Session != nil {
		if err := s.host.SetMember(res.Session.ID, s.host.Workspace(address)); err != nil {
			slog.Warn("place initiative session in its workspace", "session", res.Session.ID, "err", err)
		}
	}
	return res
}

// StartSession is the Start session write: Start, for an unshaped Initiative
// only. Its refusals are not start errors.
func (s *Starter) StartSession(address string) wire.SessionResult {
	root, err := queue.ParseRootRef(address)
	if err != nil {
		return refusal(err.Error())
	}
	epics, err := s.host.Epics(root.Project)
	if err != nil {
		return refusal(err.Error())
	}
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == root.Epic && e.IsInitiative })
	if i < 0 {
		return refusal("no initiative " + address)
	}
	if !initiative.Read(epics[i], epics, nil).Unshaped() {
		return refusal(address + " already has a Design")
	}
	return s.Start(root.Project, root.Epic)
}

// Routes lists the endpoints. starter is called per request, so the routes can
// be listed before the Starter is built.
func Routes(starter func() *Starter) []wire.Route {
	return []wire.Route{
		{Pattern: "POST /v1/initiatives/start-session", Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) {
			var req wireinitiative.StartSessionRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			wire.WriteJSON(w, starter().StartSession(req.Address))
		}},
	}
}
