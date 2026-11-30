package livereads

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
)

// Need is how far a live session must have stopped for input to reach it.
type Need int

const (
	NeedLive Need = iota
	NeedBlocked
	// NeedPermission is Blocked on a permission dialog.
	NeedPermission
)

// QueueAgentRefusal refuses a Queue agent's id; ok is false for any other id.
func QueueAgentRefusal(id string) (res wire.SessionResult, ok bool) {
	if !strings.HasPrefix(id, queue.AgentIDPrefix) {
		return wire.SessionResult{}, false
	}
	return refuse(wire.ReasonSessionReadOnly, fmt.Sprintf("%s is a Queue agent; its loop owns it", id)), true
}

// DialLive dials the holder of a session whose status meets need, or refuses.
func DialLive(id, dir string, st wire.SessionStatus, need Need) (*holder.HolderClient, wire.SessionResult) {
	switch {
	case !chat.AcceptsKeys(st.State):
		return nil, refuse(wire.ReasonSessionNotLive, fmt.Sprintf("session %s is %s", id, st.State))
	case need == NeedBlocked && st.State != wire.SessionBlocked:
		return nil, refuse(wire.ReasonNotBlocked, fmt.Sprintf("session %s is %s, not blocked", id, st.State))
	case need == NeedPermission && (st.State != wire.SessionBlocked || st.Kind != "permission"):
		return nil, refuse(wire.ReasonNotBlocked, fmt.Sprintf("session %s is not blocked on a permission", id))
	}
	c, err := holder.DialHolder(dir)
	if err != nil {
		return nil, refuse(wire.ReasonSessionNotLive, fmt.Sprintf("session %s has no live holder", id))
	}
	return c, wire.SessionResult{}
}
