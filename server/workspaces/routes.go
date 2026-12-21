package workspaces

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/elentok/gx/server/wire"
)

var refusals = map[Reason]string{
	ReasonBlankName:    wire.ReasonWorkspaceBlankName,
	ReasonNameTaken:    wire.ReasonWorkspaceNameTaken,
	ReasonUnknown:      wire.ReasonWorkspaceUnknown,
	ReasonDefaultFixed: wire.ReasonWorkspaceDefaultFixed,
	ReasonBadOrder:     wire.ReasonWorkspaceBadOrder,
	ReasonBlankKey:     wire.ReasonWorkspaceBlankKey,
	ReasonUnknownKey:   wire.ReasonWorkspaceUnknownKey,
	ReasonFollowsEpic:  wire.ReasonWorkspaceFollowsEpic,
	ReasonNotJoinable:  wire.ReasonWorkspaceNotJoinable,
	ReasonBadView:      wire.ReasonWorkspaceBadView,
	ReasonNotStarrable: wire.ReasonWorkspaceNotStarrable,
}

// targetsRoute decodes a Req, runs do on the Store and writes the TargetsResult.
// webOnly sets no socket handler, so the route has no CLI verb.
func targetsRoute[Req any](get func() *Store, pattern string, webOnly bool, do func(*Store, Req) (wire.TargetsResult, error)) wire.Route {
	h := func(w http.ResponseWriter, r *http.Request) {
		var req Req
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := do(get(), req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}
	if webOnly {
		return wire.Route{Pattern: pattern, Web: wire.WebWrite, WebHandler: h}
	}
	return wire.Route{Pattern: pattern, Web: wire.WebWrite, Handler: h}
}

// Routes lists the workspace endpoints. The getter is called per request, so a
// route can be listed before its Store is built. Listed returns the workspaces
// with their Needs-you counts filled in.
func Routes(get func() *Store, listed func() []wire.Workspace) []wire.Route {
	write := func(pattern string, do func(*Store, wire.WorkspaceRequest) error) wire.Route {
		return wire.Route{Pattern: pattern, Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) {
			var req wire.WorkspaceRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			s := get()
			err := do(s, req)
			var reason Reason
			switch {
			case err == nil:
				wire.WriteJSON(w, wire.WorkspaceResult{Workspaces: listed()})
			case errors.As(err, &reason):
				wire.WriteJSON(w, wire.WorkspaceResult{Refused: true, Reason: refusals[reason], Message: reason.Error()})
			default:
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
		}}
	}
	hold := func(pattern string, do func(*Store, wire.HoldRequest) (wire.TargetsResult, error)) wire.Route {
		return targetsRoute(get, pattern, false, do)
	}
	star := func(pattern string, do func(*Store, []string) (wire.TargetsResult, error)) wire.Route {
		return targetsRoute(get, pattern, true, func(s *Store, r wire.WorkspaceRequest) (wire.TargetsResult, error) {
			return do(s, r.Targets)
		})
	}
	return []wire.Route{
		star("POST /v1/workspaces/star", (*Store).StarTargets),
		star("POST /v1/workspaces/unstar", (*Store).UnstarTargets),
		hold("POST /v1/workspaces/hold", func(s *Store, r wire.HoldRequest) (wire.TargetsResult, error) {
			return s.HoldEpics(r.Targets, r.Yes, r.DryRun)
		}),
		hold("POST /v1/workspaces/unhold", func(s *Store, r wire.HoldRequest) (wire.TargetsResult, error) { return s.UnholdEpics(r.Targets) }),
		targetsRoute(get, "POST /v1/workspaces/move", false, func(s *Store, r wire.WorkspaceRequest) (wire.TargetsResult, error) {
			return s.MoveTargets(r.Targets, r.Name)
		}),
		{Pattern: "GET /v1/workspaces", Web: wire.WebRead, Handler: func(w http.ResponseWriter, _ *http.Request) {
			wire.WriteJSON(w, wire.WorkspaceList{Workspaces: listed()})
		}},
		write("POST /v1/workspaces/create", func(s *Store, r wire.WorkspaceRequest) error { return s.Create(r.Name) }),
		write("POST /v1/workspaces/rename", func(s *Store, r wire.WorkspaceRequest) error { return s.Rename(r.Name, r.To) }),
		write("POST /v1/workspaces/delete", func(s *Store, r wire.WorkspaceRequest) error { return s.Delete(r.Name) }),
		write("POST /v1/workspaces/reorder", func(s *Store, r wire.WorkspaceRequest) error { return s.Reorder(r.Order) }),
		write("POST /v1/workspaces/view", func(s *Store, r wire.WorkspaceRequest) error { return s.SetView(r.Name, r.View) }),
		write("POST /v1/workspaces/remove", func(s *Store, r wire.WorkspaceRequest) error { return s.Remove(r.Key) }),
	}
}
