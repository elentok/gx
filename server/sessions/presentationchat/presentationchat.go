// Package presentationchat records which presentations a plain chat changed,
// and finds the chat that changed one last.
package presentationchat

import (
	"time"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/sessionroute"
)

// Latest is the id of the plain chat that changed the presentation at address
// last, or "" when none did. A chat promoted since then no longer counts.
func Latest(mg *sessions.Manager, address string) (string, error) {
	metas, err := mg.ListSessionMetas()
	if err != nil {
		return "", err
	}
	var id string
	var newest time.Time
	for _, m := range metas {
		if at := m.Presentations[address]; m.IsPlainChat() && at.After(newest) {
			id, newest = m.ID, at
		}
	}
	return id, nil
}

// Record notes on the chat id that it changed the presentation at address. An
// id that names no plain chat is ignored: the write it reports already happened.
func Record(mg *sessions.Manager, address, id string) error {
	if _, refused := sessionroute.RefuseQueue(id); refused || address == "" {
		return nil
	}
	dir, _, res, err := mg.SessionDir(id)
	if res.Refused || err != nil {
		return err
	}
	return mg.UpdateSessionMeta(dir, id, func(m *sessions.Meta) bool {
		return m.RecordPresentation(address, time.Now())
	})
}
