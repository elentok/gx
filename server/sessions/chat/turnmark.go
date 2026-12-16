package chat

import (
	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/transcript"
)

// TurnMark is a session's transcript as it stood at an idle edge.
type TurnMark struct {
	Path string
	Size int64
	Kind agentrunner.Kind
}

// TurnEnded says whether the transcript at Path holds its turn's end line, by
// the format kind of the session.
func (m TurnMark) TurnEnded() (bool, error) {
	if m.Kind == harness.Codex {
		return codexsession.TurnEnded(m.Path)
	}
	return transcript.TurnEnded(m.Path)
}

// DesignRef names the conversation, ticket and flow of a stepped session that
// just went idle. Live marks a turn that ended while this server watched it,
// the only kind that auto-advances. Ticket is a Design's map address.
type DesignRef struct {
	Conversation, Ticket string
	Flow                 FlowRef
	Live                 bool
	// HoldAdvance is set when a Next prompt exists at the edge: no Auto-advance.
	HoldAdvance bool
}
