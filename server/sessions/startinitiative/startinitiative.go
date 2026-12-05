// Package startinitiative starts the `/gx-initiative` session of an Initiative.
// It sits above server/sessions: the root hands it a Host that creates the
// session.
package startinitiative

import (
	"fmt"
	"log/slog"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/wire"
)

// Skill is the skill the session starts from.
const Skill = "gx-initiative"

// Host is what the starter needs from the rest of the server.
type Host interface {
	LaunchHarness(project string) string
	// TrunkCheckout is the project's trunk checkout; empty when it has none.
	TrunkCheckout(project string) string
	// CreateSession creates a session that records initiative in its meta.
	CreateSession(req wire.CreateSessionRequest, initiative string) (wire.SessionResult, error)
	// Workspace and SetMember are the workspace store's.
	Workspace(key string) string
	SetMember(key, workspace string) error
}

// Starter starts the sessions.
type Starter struct{ host Host }

// New builds a Starter over host.
func New(host Host) *Starter { return &Starter{host: host} }

// Prompt is the session's first prompt.
func Prompt(harnessName, project, slug string) string {
	return harness.SkillCommand(harnessName, Skill, project+":"+slug)
}

func refusal(msg string) wire.SessionResult {
	return wire.SessionResult{Refused: true, Reason: wire.ReasonSessionBadRequest, Message: msg}
}

// Start starts the Initiative's session in the project's trunk checkout. Every
// failure is a refused result, so a caller has one message to show.
func (s *Starter) Start(project, slug string) wire.SessionResult {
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
