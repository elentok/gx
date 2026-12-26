package designs

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/epicname"
)

// slugTaken: epicname.Taken refuses the name, or a Design branch would clash
// with it (the checks openNewDesign makes). An unknown project takes nothing.
func (s *Drafts) slugTaken(project, slug string) bool {
	dir, err := s.projects.Dir(project)
	if err != nil {
		return false
	}
	// A failed check counts as taken: Start would fail on it too.
	if why, err := epicname.Taken(dir, project, slug); err != nil || why != "" {
		return true
	}
	return designClash(dir, project, slug) != ""
}

// draftSlugTaken serves GET /v1/designs/drafts/slug-taken?project=&slug=: the
// form's warning, by the rule Start uses. A blank or invalid slug is not taken.
func (s *Drafts) draftSlugTaken(w http.ResponseWriter, r *http.Request) {
	project, slug := r.URL.Query().Get("project"), r.URL.Query().Get("slug")
	// SlugRe first: the slug goes into file and branch names.
	taken := drafts.SlugRe.MatchString(slug) && s.slugTaken(project, slug)
	wire.WriteJSON(w, ops.DesignDraftSlugTaken{Taken: taken})
}

// draftPickHistory serves POST /v1/designs/drafts/pick-history: it restores a
// Design drafts entry's text, images and slug onto the page. The page's project
// stays, and a slug taken in it is cleared with a notice.
func (s *Drafts) draftPickHistory(w http.ResponseWriter, r *http.Request) {
	var req ops.DraftHistoryPickRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	out, err := drafthistory.PickDraft(s.history, drafthistory.DraftPick[ops.DesignDraft]{
		List:    drafthistory.DesignDrafts,
		Pick:    s.drafts.Pick,
		Restore: s.drafts.RestoreHistory,
		Apply: func(d *ops.DesignDraft, e drafthistory.Entry, images []string) []string {
			d.Idea, d.Images, d.Slug = e.Text, images, e.Slug
			if d.Slug == "" || !s.slugTaken(d.Project, d.Slug) {
				return nil
			}
			notice := fmt.Sprintf("slug %q is already taken in %s, so it was cleared", d.Slug, d.Project)
			d.Slug = ""
			return []string{notice}
		},
	}, req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if out.Reason != "" {
		wire.WriteJSON(w, ops.DesignDraftPickResult{Refused: true, Reason: out.Reason, Notices: []string{}})
		return
	}
	if out.Changed {
		publishDrafts(s.events)
	}
	wire.WriteJSON(w, ops.DesignDraftPickResult{Draft: out.Draft, Notices: out.Notices})
}
