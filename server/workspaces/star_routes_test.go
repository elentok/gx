package workspaces_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/workspaces"
)

func TestStar_RefusesQueueAgentAndOneOffTicketKey(t *testing.T) {
	s, err := workspaces.Open(t.TempDir(), broker.New(0), func() workspaces.Directory {
		return fakeDir{designs: map[string]bool{"proj:map": true}, sessions: []wire.SessionInfo{
			{ID: "agent", Queue: true, Ticket: "proj:map-impl/02"},
			{ID: "one-off", Queue: true, Ticket: "proj:one-offs/03"},
		}}
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"agent", "one-off"} {
		if err := s.Star(key); !errors.Is(err, workspaces.ReasonNotStarrable) {
			t.Errorf("Star(%q) = %v, want ReasonNotStarrable", key, err)
		}
	}
	if err := s.Star("proj:map"); err != nil {
		t.Errorf("Star(Design) = %v, want nil", err)
	}
}

func TestWorkspacesRoutes_StarAndUnstar(t *testing.T) {
	f, ctx := startMembership(t)
	base, cookie := servertest.WebBase(f.Base), f.Ck
	post := func(route string, targets ...string) wire.TargetsResult {
		t.Helper()
		body, _ := json.Marshal(wire.WorkspaceRequest{Targets: targets})
		code, out := servertest.WebPostJSON(t, base+"/v1/workspaces/"+route, string(body), cookie, "", servertest.JSONPost(servertest.WebBase(base)))
		if code != http.StatusOK {
			t.Fatalf("POST %s = %d %s", route, code, out)
		}
		var res wire.TargetsResult
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	starred := func() []string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(f.H.StateDir, "workspaces.json"))
		if err != nil {
			t.Fatal(err)
		}
		var st struct {
			Starred []string `json:"starred"`
		}
		if err := json.Unmarshal(data, &st); err != nil {
			t.Fatal(err)
		}
		return st.Starred
	}

	// A Slice epic address stars its Design; a refused target in the middle stops nobody.
	res := post("star", "proj:map-impl", "proj:nope", "proj:one-offs", "proj:plain")
	want := []wire.TargetResult{
		{Target: "proj:map-impl", Status: wire.TargetDone},
		{Target: "proj:nope", Status: wire.TargetRefused, Reason: wire.ReasonWorkspaceUnknownKey},
		{Target: "proj:one-offs", Status: wire.TargetRefused, Reason: wire.ReasonWorkspaceNotStarrable},
		{Target: "proj:plain", Status: wire.TargetDone},
	}
	if len(res.Results) != len(want) {
		t.Fatalf("results = %+v", res.Results)
	}
	for i, r := range res.Results {
		if r.Target != want[i].Target || r.Status != want[i].Status || r.Reason != want[i].Reason || (r.Refused() && r.Message == "") {
			t.Errorf("result %d = %+v, want %+v", i, r, want[i])
		}
	}
	if got := starred(); !slices.Equal(got, []string{"proj:map", "proj:plain"}) {
		t.Fatalf("starred = %v, want the Design and the epic", got)
	}

	f.H.Restart(t)
	hs, err := f.H.Client.Handshake(ctx)
	if err != nil {
		t.Fatal(err)
	}
	base = servertest.WebBase(hs.WebURL)
	// The cookie name carries the listener's port.
	name := cookie.Name[:strings.LastIndex(cookie.Name, "_")+1]
	cookie = &http.Cookie{Name: name + base[strings.LastIndex(base, ":")+1:], Value: cookie.Value}
	if got := starred(); !slices.Equal(got, []string{"proj:map", "proj:plain"}) {
		t.Fatalf("starred after restart = %v", got)
	}

	// Unstar is idempotent and answers per target.
	res = post("unstar", "proj:map-impl", "proj:map", "proj:plain")
	for i, r := range res.Results {
		if r.Status != wire.TargetDone {
			t.Errorf("unstar result %d = %+v", i, r)
		}
	}
	if got := starred(); len(got) != 0 {
		t.Fatalf("starred after unstar = %v", got)
	}
}

func TestWorkspacesRoutes_SnapshotStarredFlagOnChatPlacementsOnly(t *testing.T) {
	f, ctx := startMembership(t)
	create := func(req wire.CreateSessionRequest) string {
		req.Project, req.Dir = "proj", t.TempDir()
		res, err := f.H.Client.Sessions.Create(ctx, req)
		if err != nil || res.Session == nil {
			t.Fatalf("create %+v = %+v, %v", req, res, err)
		}
		return res.Session.ID
	}
	starredChat, plainChat := create(wire.CreateSessionRequest{}), create(wire.CreateSessionRequest{})
	fix := create(wire.CreateSessionRequest{Ticket: "proj:map-impl/01", FixOf: "proj:map-impl/01"})
	design := f.Open(t, "proj:map", false).Session.ID
	body, _ := json.Marshal(wire.WorkspaceRequest{Targets: []string{starredChat}})
	base := servertest.WebBase(f.Base)
	code, out := servertest.WebPostJSON(t, base+"/v1/workspaces/star", string(body), f.Ck, "", servertest.JSONPost(servertest.WebBase(base)))
	if code != http.StatusOK {
		t.Fatalf("star = %d %s", code, out)
	}
	snap, err := f.H.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, p := range snap.Placements {
		got[p.Session] = p.Starred
	}
	if !got[starredChat] || got[plainChat] || got[fix] || got[design] {
		t.Fatalf("starred flags = %v", got)
	}
}

func TestWorkspacesRoutes_EpicCardsCarryTheStarredFlag(t *testing.T) {
	f, _ := startMembership(t)
	base := servertest.WebBase(f.Base)
	body, _ := json.Marshal(wire.WorkspaceRequest{Targets: []string{"proj:map-impl"}})
	if code, out := servertest.WebPostJSON(t, base+"/v1/workspaces/star", string(body), f.Ck, "", servertest.JSONPost(servertest.WebBase(base))); code != http.StatusOK {
		t.Fatalf("star = %d %s", code, out)
	}
	code, out := servertest.WebDo(t, f.H, http.MethodGet, base+"/v1/epics")
	var starred, total int
	for _, r := range rigs.GetEpicList(t, code, out).Epics {
		total++
		if r.Starred {
			starred++
			if r.CardKind != wire.CardKindDesign && r.CardKind != wire.CardKindImplementation {
				t.Errorf("%s card %s is Starred", r.Address, r.CardKind)
			}
		}
	}
	if starred != 2 || total <= starred {
		t.Fatalf("starred cards = %d of %d, want the Design's card and its Slice's only", starred, total)
	}
}
