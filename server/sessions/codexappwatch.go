package sessions

import (
	"context"

	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/sessions/codexapp"
	"github.com/elentok/gx/server/wire"
)

func (mg *Manager) watchCodexApp(dir, id, threadID string, run int) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())
	mg.Watches.Start(func() {
		codexapp.Reconnect(ctx, holder.CodexAppSocket(dir), threadID, func(turnID string) {
			mg.UpdateSessionMetaOrWarn(dir, id, func(m *Meta) bool {
				if ctx.Err() != nil || m.Run != run || m.Status.State == wire.SessionExited || m.ConversationID != threadID || m.CodexTurnID == turnID {
					return false
				}
				m.CodexTurnID = turnID
				return true
			})
		}, func(err error) {
			mg.log.Debug("Codex App Server watch disconnected", "session", id, "err", err)
		})
	})
	return cancel
}
