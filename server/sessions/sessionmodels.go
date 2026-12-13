package sessions

import (
	"net/http"
	"os"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/modelrows"
	"github.com/elentok/gx/server/wire"
)

// SessionModelsRead serves the model rows of the session's own harness. It asks
// the cache for a background refresh and answers from the list it holds, so it
// never waits for a probe. A Queue agent id is an unknown session here, like in
// the write routes.
func (mg *Manager) SessionModelsRead(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	harnessName, shown, effort, project := q.Get("harness"), "", "", ""
	// The settings page has no session: "harness" alone reads that harness's
	// list with no current model.
	if q.Get("session") != "" || !hasModelList(harnessName) {
		_, meta, res, err := mg.SessionDir(q.Get("session"))
		if res.Refused || err != nil {
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			chat.WriteRefusal(w, res)
			return
		}
		if !hasModelList(meta.Harness) {
			chat.WriteRefusal(w, Refusal(wire.ReasonPromptHarnessNotSupported, "this harness has no model list"))
			return
		}
		info := mg.SessionInfo(meta)
		harnessName, shown, effort, project = meta.Harness, info.Model, info.Effort, meta.Project
	}
	mg.Models.Refresh(harnessName)
	res := modelrows.Response(mg.Models, harnessName, shown, effort)
	// The probe reports no Claude effort default: the config's effortLevel is what a bare launch uses.
	if harnessName == string(harness.Claude) && res.DefaultEffort == "" {
		res.DefaultEffort = harness.ClaudeEffortLevel(harness.LaunchEnv(os.Environ(), mg.projects.LaunchEnv(project)))
	}
	wire.WriteJSON(w, res)
}

// hasModelList says whether sessions of harnessName can pick a model: Claude and
// Codex (and test fakes that say so), whatever the chat harness is. The picker
// and the switch share it.
func hasModelList(harnessName string) bool { return harness.SwitchesModels(harnessName) }
