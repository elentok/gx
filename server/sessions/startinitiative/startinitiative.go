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
	ArchivedEpics(project string) ([]tickets.Epic, error)
	SessionMetas() ([]sessions.Meta, error)
	LaunchHarness(project string) string
	// TrunkCheckout is the project's trunk checkout; empty when it has none.
	TrunkCheckout(project string) string
	// CreateSession creates a session that records initiative in its meta.
	CreateSession(req wire.CreateSessionRequest, initiative, step string, milestone int) (wire.SessionResult, error)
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
func (s *Starter) Running(project, slug, step string) (*wire.SessionInfo, error) {
	metas, err := s.host.SessionMetas()
	if err != nil {
		return nil, err
	}
	address := project + ":" + slug
	i := slices.IndexFunc(metas, func(m sessions.Meta) bool {
		return m.Initiative == address && m.InitiativeStep == step && m.Status.State != wire.SessionExited
	})
	if i < 0 {
		return nil, nil
	}
	info := metas[i].Info()
	return &info, nil
}

// StartError is the message of the Initiative's last failed start, empty after a
// successful one. It lives only as long as the server.
func (s *Starter) StartError(project, slug, step string) string {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return s.errs[errorKey(project+":"+slug, step)]
}

// Start opens or starts the initial shaping session for a newly created Initiative.
func (s *Starter) Start(project, slug string) wire.SessionResult {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	return s.startAndRecord(project, slug, "", 0)
}

func errorKey(address, step string) string { return address + "/" + step }

// startAndRecord runs under startMu so duplicate requests share one session.
func (s *Starter) startAndRecord(project, slug, step string, milestone int) wire.SessionResult {
	res := s.start(project, slug, step, milestone)
	msg := ""
	if res.Refused {
		msg = res.Message
	}
	address := project + ":" + slug
	if s.keepError(errorKey(address, step), msg) {
		// A failed start creates no session, so nothing else tells the page.
		s.host.Changed(address)
	}
	return res
}

// keepError stores the start error, empty for none, and reports a change.
func (s *Starter) keepError(key, msg string) bool {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	if s.errs[key] == msg {
		return false
	}
	if msg == "" {
		delete(s.errs, key)
	} else {
		s.errs[key] = msg
	}
	return true
}

func (s *Starter) start(project, slug, step string, milestone int) wire.SessionResult {
	running, err := s.Running(project, slug, step)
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
	}, address, step, milestone)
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

// StartSession validates the selected action against the current Initiative.
func (s *Starter) StartSession(req wireinitiative.StartSessionRequest) wire.SessionResult {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	address := req.Address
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
	number := 0 // Initial shaping has no Milestone.
	if req.MilestoneAction == nil {
		if !initiative.Read(epics[i], epics, nil).Unshaped() {
			return refusal(address + " already has a Design")
		}
	} else {
		archived, err := s.host.ArchivedEpics(root.Project)
		if err != nil {
			return refusal(err.Error())
		}
		view := initiative.Read(epics[i], epics, archived)
		kind, milestone := view.MilestoneAction()
		if kind == "" || *req.MilestoneAction != (wireinitiative.MilestoneAction{Kind: kind, Milestone: milestone}) {
			return refusal("This Milestone action is no longer available.")
		}
		number = view.Milestones[slices.IndexFunc(view.Milestones, func(m initiative.MilestoneView) bool { return m.Slug == milestone })].Number
	}
	return s.startAndRecord(root.Project, root.Epic, req.MilestoneAction.Key(), number)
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
			wire.WriteJSON(w, starter().StartSession(req))
		}},
	}
}
