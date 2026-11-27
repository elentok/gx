package prompt

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
)

// RaiseNotice puts a non-blocking terminal issue on the session's wire data.
// It stays until the next prompt that works without it, or the person's dismiss.
func (p *Prompt) RaiseNotice(dir, kind string) {
	p.sessions.UpdateSessionMetaOrWarn(dir, filepath.Base(dir), func(m *sessions.Meta) bool {
		if slices.Contains(m.Notices, kind) {
			return false
		}
		m.Notices = append(m.Notices, kind)
		return true
	})
}

// dismissNotice takes one notice kind off the session, so it stays gone for
// every viewer until it is raised again. A kind the session no longer holds
// succeeds and changes nothing.
func dismissNotice(p *Prompt, req wire.SessionNoticeRequest) (wire.SessionResult, error) {
	dir, _, res, err := p.sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	if strings.TrimSpace(req.Kind) == "" {
		return sessions.Refusal(wire.ReasonSessionBadRequest, "a notice kind is required"), nil
	}
	var info wire.SessionInfo
	if err := p.sessions.UpdateSessionMeta(dir, req.ID, func(m *sessions.Meta) bool {
		held := len(m.Notices)
		m.Notices = slices.DeleteFunc(m.Notices, func(k string) bool { return k == req.Kind })
		info = m.Info()
		return len(m.Notices) != held
	}); err != nil {
		return wire.SessionResult{}, err
	}
	return wire.SessionResult{Session: &info}, nil
}

func dismissNoticeHandler(p *Prompt) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req wire.SessionNoticeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := dismissNotice(p, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}
}

// ClearNotices drops every notice: the prompt that calls it worked without the
// issues. Notices this prompt raises come after it.
func (p *Prompt) ClearNotices(dir string) {
	p.sessions.UpdateSessionMetaOrWarn(dir, filepath.Base(dir), func(m *sessions.Meta) bool {
		if len(m.Notices) == 0 {
			return false
		}
		m.Notices = nil
		return true
	})
}
