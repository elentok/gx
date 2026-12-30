package sessions

import (
	"github.com/elentok/gx/tickets"

	"github.com/elentok/gx/server/sessions/sessmeta"
)

// SessionCtx carries server-only options beside a CreateSessionRequest.
type SessionCtx struct {
	// design marks the session Design although Ticket has no map epic yet.
	design bool
	// RemoteControl is the --remote-control name, saved in the meta so resumes
	// keep it whatever the setting says by then.
	RemoteControl string
	// LaunchDesign marks a launch by a design path (Start design, New Design):
	// the tier follows the map's step, and the meta saves LaunchDesign.
	LaunchDesign bool
	// Flow and FlowKey make the session a stepped session of another flow
	// (a Triage: flow triage, key the project name).
	Flow    tickets.Flow
	FlowKey string
	// Model and Effort start the session on a model the person chose, over the
	// tier's; Effort needs a Model.
	Model, Effort string
	// ImagePaths are image files copied into the new session's image folder and
	// pasted before its first prompt.
	ImagePaths []string
	// FilePaths are files copied into the new session's files folder under
	// their own names. They are not images, so they are never pasted.
	FilePaths []string
	// AutoSends carries the count of the session this one replaces.
	AutoSends int
	// PickDesignTicket makes a Design launch claim the next map ticket and
	// start its first run on that ticket's address, as a Continue does. With
	// no ticket ready, the first prompt stays as asked.
	PickDesignTicket bool
	// PrevDesignTicket is the map ticket the session this one replaces
	// claimed last; while it is still claimed, the pick hands it over again.
	PrevDesignTicket string
	// Initiative identifies the `project:slug` of this plain chat.
	Initiative          string
	InitiativeStep      string // Empty for initial shaping.
	InitiativeMilestone int    // The step's Milestone number; 0 for initial shaping.
	// Presentation is the address a plain chat records from its start.
	Presentation string
	// webChat marks the web's new plain chat path.
	webChat bool
}

// Meta and SwitchTarget live in sessmeta.
type (
	Meta         = sessmeta.Meta
	SwitchTarget = sessmeta.SwitchTarget
)
