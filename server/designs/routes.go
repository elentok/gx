package designs

import (
	"net/http"

	"github.com/elentok/gx/server/wire"
)

// Routes lists the designs open, delete and worktree writes. Open and delete
// are also web writes; open's web variant needs the state token. The getter is
// called per request, so a route can be listed before its Designs is built.
func Routes(get func() *Designs) []wire.Route {
	return []wire.Route{
		{
			Pattern:    "POST /v1/designs/open",
			Web:        wire.WebWrite,
			Handler:    func(w http.ResponseWriter, r *http.Request) { get().openHandler(false)(w, r) },
			WebHandler: func(w http.ResponseWriter, r *http.Request) { get().openHandler(true)(w, r) },
		},
		{
			Pattern: "POST /v1/designs/delete",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().deleteWrite(w, r) },
		},
		{
			Pattern: "POST /v1/designs/promote",
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Promoter.Write(w, r) },
		},
		{
			Pattern: "POST /v1/designs/promote-retry",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Promoter.RetryWrite(w, r) },
		},
		{
			Pattern: "GET /v1/designs/drafts",
			Web:     wire.WebRead,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftList(w, r) },
		},
		{
			Pattern: "GET /v1/designs/drafts/read",
			Web:     wire.WebRead,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftRead(w, r) },
		},
		{
			Pattern: "GET /v1/designs/drafts/slug-taken",
			Web:     wire.WebRead,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftSlugTaken(w, r) },
		},
		{
			Pattern: "POST /v1/designs/drafts/save",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftSave(w, r) },
		},
		{
			Pattern: "POST /v1/designs/drafts/create",
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftCreate(w, r) },
		},
		{
			Pattern:    "POST /v1/designs/drafts/pick-history",
			Web:        wire.WebWrite,
			WebHandler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftPickHistory(w, r) },
		},
		{
			Pattern: "POST /v1/designs/drafts/target",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftTarget(w, r) },
		},
		{
			Pattern: "POST /v1/designs/drafts/delete",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftDelete(w, r) },
		},
		{
			Pattern: "POST /v1/designs/drafts/remove-if-empty",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftRemoveIfEmpty(w, r) },
		},
		{
			Pattern: "POST /v1/designs/drafts/lease",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftLease(w, r) },
		},
		{
			Pattern: "POST /v1/designs/drafts/images",
			Web:     wire.WebWrite,
			RawBody: true,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftImageUpload(w, r) },
		},
		{
			Pattern: "GET /v1/designs/drafts/images",
			Web:     wire.WebRead,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftImageServe(w, r) },
		},
		{
			Pattern: "GET /v1/designs/images",
			Web:     wire.WebRead,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().mapImages(w, r, false) },
		},
		{
			Pattern: "GET /v1/designs/images/read",
			Web:     wire.WebRead,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().mapImages(w, r, true) },
		},
		{
			Pattern: "POST /v1/designs/drafts/images/delete",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.draftImageRemove(w, r) },
		},
		{
			Pattern: "GET /v1/designs/drafts/last-project",
			Web:     wire.WebRead,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.lastProjectRead(w, r) },
		},
		{
			Pattern: "POST /v1/designs/drafts/last-project",
			Web:     wire.WebWrite,
			Handler: func(w http.ResponseWriter, r *http.Request) { get().Drafts.lastProjectSet(w, r) },
		},
		{
			Pattern: "POST /v1/designs/worktree",
			Handler: func(w http.ResponseWriter, r *http.Request) { get().worktreeWrite(w, r) },
		},
	}
}
