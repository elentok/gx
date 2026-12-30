package prompt

import (
	"log/slog"

	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/prompt/promptimages"
)

// saveSent saves a web send to the Sent messages list. A failed save is logged
// and the send goes on: history never blocks a send.
func saveSent(h *drafthistory.Store, log *slog.Logger, meta sessions.Meta, text string, attachmentPaths []string) {
	e, ok := promptimages.SentEntry(meta, text)
	if !ok {
		return
	}
	if _, err := h.Save(drafthistory.Sent, e, attachmentPaths); err != nil {
		log.Warn("saving sent message", "session", meta.ID, "err", err)
	}
}
