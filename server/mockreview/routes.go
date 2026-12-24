package mockreview

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/server/wire"
	wirereview "github.com/elentok/gx/server/wire/mockreview"
	"github.com/elentok/gx/tickets"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
)

const (
	reviewPath = "/v1/mock-review"
	answerPath = "/v1/mock-review/answer"
	markPath   = "/v1/mock-review/mark"
	finishPath = "/v1/mock-review/finish"
)

// Routes are the mock review reads and saves. store is the ticket store directory,
// and publish sends a server event.
func Routes(store func() string, publish func(event, address string)) []wire.Route {
	return []wire.Route{
		{Pattern: "GET " + reviewPath, Web: wire.WebRead, Handler: func(w http.ResponseWriter, r *http.Request) {
			e, ok := loadEpic(w, r.URL.Query().Get("address"), store())
			if !ok {
				return
			}
			review, err := readReview(e, r.URL.Query().Get("address"))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			wire.WriteJSON(w, review)
		}},
		{Pattern: "GET " + wirereview.PicturePath, Web: wire.WebRead, Handler: func(w http.ResponseWriter, r *http.Request) {
			e, ok := loadEpic(w, r.URL.Query().Get("address"), store())
			if !ok {
				return
			}
			servePicture(w, r, e)
		}},
		{Pattern: "POST " + answerPath, Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) {
			saveAnswer(store(), publish)(w, r)
		}},
		{Pattern: "POST " + markPath, Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) {
			saveMark(store(), publish)(w, r)
		}},
		{Pattern: "POST " + finishPath, Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) {
			finishReview(store())(w, r)
		}},
	}
}

// loadEpic loads the epic at address, or answers the refusal.
func loadEpic(w http.ResponseWriter, address, store string) (tickets.Epic, bool) {
	project, epic, ok := tickets.ParseEpicAddress(address)
	if !ok || strings.HasPrefix(project, ".") || strings.HasPrefix(epic, ".") {
		http.Error(w, "address must be project:epic", http.StatusBadRequest)
		return tickets.Epic{}, false
	}
	dir := filepath.Join(store, project, epic)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		http.Error(w, "no epic "+address, http.StatusNotFound)
		return tickets.Epic{}, false
	}
	return tickets.LoadEpicAt(dir), true
}

// askPicture is name if it is a ticket question's picture copy, "" otherwise. No
// review record names these, so the name itself must keep it in the folder.
func askPicture(name string) string {
	if !strings.HasPrefix(name, "ask-") || filepath.Base(name) != name {
		return ""
	}
	return name
}

func servePicture(w http.ResponseWriter, r *http.Request, e tickets.Epic) {
	var name string
	if question := r.URL.Query().Get("question"); question != "" {
		name = askPicture(question)
	} else {
		data, err := reviewdata.Load(e.Path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		name = pictureFile(e, data, r.URL.Query())
	}
	if name == "" {
		http.NotFound(w, r)
		return
	}
	raw, err := os.ReadFile(filepath.Join(reviewdata.PicturesDir(e.Path), name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(raw)
}
