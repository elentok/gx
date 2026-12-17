package diff_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/diffwire"
)

func (r *commentRig) listAll(t *testing.T, target string) diffwire.DiffComments {
	t.Helper()
	q := url.Values{"project": {project}, "target": {target}}
	code, body := servertest.WebDoCookie(t, http.MethodGet, r.base+"/v1/diff/comments?"+q.Encode(), r.cookie)
	var out diffwire.DiffComments
	if err := json.Unmarshal([]byte(body), &out); code != http.StatusOK || err != nil {
		t.Fatalf("list %q = %d %q (%v)", target, code, body, err)
	}
	return out
}

func texts(c diffwire.DiffComments) map[string]string {
	m := map[string]string{}
	for _, tg := range c.Targets {
		for _, cm := range tg.Comments {
			m[cm.Text] = tg.Label
		}
	}
	return m
}

func TestComments_EpicListMergesTicketCommentsByStatus(t *testing.T) {
	t.Parallel()
	statuses := map[string]string{
		"02": "done", "03": "open", "04": "cancelled", "05": "claimed", "06": "paused", "07": "draft",
	}
	r := startCommentsWith(t, func(store string) {
		for id, st := range statuses {
			servertest.WriteTicketWith(t, store, project, "epic", id, "t", servertest.TicketOpts{Status: st})
		}
	})
	post := func(target, text string) {
		t.Helper()
		if code, out := r.add(t, commentBody(t, map[string]any{"target": target, "text": text})); code != http.StatusOK {
			t.Fatalf("add %s = %d %q", target, code, out)
		}
	}
	post("epic:epic", "own")
	for id, st := range statuses {
		post("ticket:proj:epic/"+id, "from-"+st)
	}
	got := r.listAll(t, "epic:epic")
	m := texts(got)
	for _, st := range []string{"done", "open", "cancelled"} {
		if label := m["from-"+st]; label == "" {
			t.Errorf("epic list lacks the %s ticket's Comment: %v", st, m)
		}
	}
	if m["own"] != "epic" {
		t.Errorf("own Comment label = %q, want epic", m["own"])
	}
	if m["from-done"] != "proj:epic/02" {
		t.Errorf("ticket label = %q, want the ticket address", m["from-done"])
	}
	// The Diff page asks with the project-qualified epic address.
	if q := texts(r.listAll(t, "epic:proj:epic")); q["from-done"] != "proj:epic/02" {
		t.Errorf("qualified epic list lacks the done ticket's Comment: %v", q)
	}
	for _, st := range []string{"claimed", "paused", "draft"} {
		if _, ok := m["from-"+st]; ok {
			t.Errorf("epic list holds the %s ticket's Comment: %v", st, m)
		}
	}

	// Seam 2: other targets return only their own key.
	for _, target := range []string{"ticket:proj:epic/02", "design:epic"} {
		if own := r.listAll(t, target); len(own.Targets) != 1 {
			t.Errorf("%s lists %d targets, want its own key only", target, len(own.Targets))
		}
	}
	if own := r.listAll(t, "ticket:proj:epic/05"); len(own.Targets[0].Comments) != 1 {
		t.Errorf("the claimed ticket's own page lists %+v, want its Comment", own.Targets[0].Comments)
	}

	// Seam 4: the client the CLI verb calls gets the same merged list.
	viaClient, err := r.h.Client.Reads.DiffComments(context.Background(), project, "epic:epic")
	if err != nil {
		t.Fatal(err)
	}
	if len(texts(viaClient)) != len(m) {
		t.Errorf("client list = %v, route list = %v", texts(viaClient), m)
	}
}
