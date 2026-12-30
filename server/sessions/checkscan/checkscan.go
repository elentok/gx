// Package checkscan serves the start of a project's check scan chat. It sits
// above server/sessions: the root hands it a Host that creates the session.
package checkscan

import (
	"fmt"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/sessions/sessionroute"
	"github.com/elentok/gx/server/wire"
	scanwire "github.com/elentok/gx/server/wire/checkscan"
)

// skill is the manual skill the chat starts from.
const skill = "gx-project"

// Host is what the start needs from the rest of the server.
type Host interface {
	// ProjectDir is the project's ticket directory; an error means the project
	// is unknown.
	ProjectDir(project string) (string, error)
	// TrunkCheckout is the project's trunk checkout; empty when it has none.
	TrunkCheckout(project string) string
	LaunchHarness(project string) string
	CreateSession(req wire.CreateSessionRequest) (wire.SessionResult, error)
	ListSessions() ([]wire.SessionInfo, error)
}

// Start starts the project's scan chat, or returns the live one.
func Start(host Host, req scanwire.StartCheckScanRequest) (wire.SessionResult, error) {
	if _, err := host.ProjectDir(req.Project); err != nil {
		return refusal(wire.ReasonUnknownProject, fmt.Sprintf("no project %s", req.Project)), nil
	}
	checkout := host.TrunkCheckout(req.Project)
	if checkout == "" {
		return refusal(wire.ReasonSessionBadRequest, fmt.Sprintf("project %s has no trunk checkout", req.Project)), nil
	}
	return sessionroute.CreateOrOpenLive(host, wire.CreateSessionRequest{
		Project: req.Project,
		Dir:     checkout,
		Name:    scanwire.CheckScanSessionPrefix + req.Project,
		Prompt:  harness.SkillCommand(host.LaunchHarness(req.Project), skill, req.Project),
		Tier:    agent.TierWorker,
	})
}

func refusal(reason, msg string) wire.SessionResult {
	return wire.SessionResult{Refused: true, Reason: reason, Message: msg}
}

// Routes lists the endpoint, which only the web serves. host is called per
// request, so the routes can be listed before the server is built.
func Routes(host func() Host) []wire.Route {
	return []wire.Route{
		{Pattern: "POST /v1/sessions/start-check-scan", Web: wire.WebWrite,
			WebHandler: sessionroute.Decode(func(r scanwire.StartCheckScanRequest) (wire.SessionResult, error) { return Start(host(), r) })},
	}
}
