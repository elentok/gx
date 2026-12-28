package sessions

import (
	"net/http"
	"path/filepath"

	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/closedchats"
	"github.com/elentok/gx/server/wire"
)

// ClosedTranscriptRead serves the whole transcript of one closed chat.
func (mg *Manager) ClosedTranscriptRead(w http.ResponseWriter, r *http.Request) {
	metas, err := mg.ListSessionMetas()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	held, session, ok := closedchats.Find(metas, mg.Conv, r.URL.Query().Get("chat"), mg.log)
	if !ok {
		http.Error(w, "no such closed chat", http.StatusNotFound)
		return
	}
	var images string
	if session != "" {
		images = filepath.Join(mg.cfg.SessionsDir, session, chat.ImagesDir)
	}
	res, found, err := mg.chat.ClosedTranscript(held, images)
	if err != nil {
		http.Error(w, "cannot read the transcript: "+err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if !found {
		http.Error(w, "the chat's conversation files are gone", http.StatusNotFound)
		return
	}
	wire.WriteJSON(w, res)
}

// ClosedChatsRead serves the stopped and removed plain chats, those matching the
// q search when there is one.
func (mg *Manager) ClosedChatsRead(w http.ResponseWriter, r *http.Request) {
	metas, err := mg.ListSessionMetas()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	folders, err := mg.projects.Folders()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	list, err := closedchats.List(metas, mg.Conv, folders, r.URL.Query().Get("q"), mg.cfg.Env, mg.log)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	for i := range list {
		// The same lookup a Restore refuses by.
		_, err := mg.projects.Dir(list[i].Project)
		list[i].ProjectGone = err != nil
	}
	wire.WriteJSON(w, list)
}
