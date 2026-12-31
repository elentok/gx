package findtext_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/findtext"
	"github.com/elentok/gx/server/servertest"
	wirefind "github.com/elentok/gx/server/wire/findtext"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// epicFile writes an epic's ticket.md; kind "" is an ordinary epic.
func epicFile(t *testing.T, store, project, epic, kind, body string) {
	t.Helper()
	if err := servertest.WriteEpic(store, project, epic); err != nil {
		t.Fatal(err)
	}
	front := "---\nstatus: open\n"
	if kind != "" {
		front += "kind: " + kind + "\n"
	}
	writeFile(t, filepath.Join(store, project, epic, "ticket.md"), front+"---\n\n"+body+"\n")
}

func ticket(t *testing.T, store, project, epic, id string, opts servertest.TicketOpts) {
	t.Helper()
	servertest.WriteTicketWith(t, store, project, epic, id, "t"+id, opts)
}

// start serves store and returns a search over the web listener.
func start(t *testing.T, store string) func(query string) wirefind.Result {
	t.Helper()
	_, search := startWithState(t, store)
	return search
}

// startWithState also returns the server's state dir, where the drafts live.
func startWithState(t *testing.T, store string) (string, func(query string) wirefind.Result) {
	t.Helper()
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	hs, err := h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	base := servertest.WebBase(hs.WebURL)
	if code, _ := servertest.WebDoCookie(t, http.MethodGet, base+"/v1/find-text/?q=xx", nil); code == http.StatusOK {
		t.Errorf("search with no login = %d, want a refusal", code)
	}
	return h.StateDir, func(query string) wirefind.Result {
		t.Helper()
		code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/find-text/?q="+url.QueryEscape(query))
		if code != http.StatusOK {
			t.Fatalf("search %q = %d %s", query, code, body)
		}
		var res wirefind.Result
		if err := json.Unmarshal([]byte(body), &res); err != nil {
			t.Fatalf("search %q body %s: %v", query, body, err)
		}
		return res
	}
}

// rows renders each row as "kind address name|line".
func rows(res wirefind.Result) []string {
	out := []string{}
	for _, r := range res.Rows {
		out = append(out, fmt.Sprintf("%s %s %s|%s", r.Kind, r.Address, r.Name, r.Line))
	}
	return out
}

func addresses(res wirefind.Result) []string {
	out := []string{}
	for _, r := range res.Rows {
		out = append(out, r.Address)
	}
	return out
}

func TestFindText_FindsEachKindByNameAndBody(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	epicFile(t, store, "alpha", "kumquat-epic", "", "# Walrus heading\n\n  epic says mango  ")
	epicFile(t, store, "alpha", "papaya-backlog", "backlog", "backlog says guava")
	epicFile(t, store, "beta", "lychee-init", "initiative", "initiative says durian")
	epicFile(t, store, "beta", "quince-design", "map", "map says tamarind")
	ticket(t, store, "alpha", "kumquat-epic", "01", servertest.TicketOpts{Status: "done", Title: "Feijoa done", Sections: "done says jujube"})
	ticket(t, store, "alpha", "papaya-backlog", "01", servertest.TicketOpts{Status: "cancelled", Title: "Longan cancelled", Sections: "cancelled says sapote"})
	ticket(t, store, "beta", "lychee-init", "01", servertest.TicketOpts{Title: "Pomelo of initiative", Sections: "says rambutan"})
	ticket(t, store, "beta", "quince-design", "01", servertest.TicketOpts{Title: "Cherimoya of map", Sections: "says soursop"})
	ticket(t, store, "alpha", tickets.FollowUpsEpic, "01", servertest.TicketOpts{Title: "Medlar follow-up", Sections: "follow-up says loquat"})
	search := start(t, store)

	for query, want := range map[string]string{
		"kumquat-epic": "epic alpha:kumquat-epic kumquat-epic|",
		"walrus":       "epic alpha:kumquat-epic kumquat-epic|# Walrus heading",
		"mango":        "epic alpha:kumquat-epic kumquat-epic|epic says mango",
		"papaya":       "epic alpha:papaya-backlog papaya-backlog|",
		"guava":        "epic alpha:papaya-backlog papaya-backlog|backlog says guava",
		"lychee":       "initiative beta:lychee-init lychee-init|",
		"durian":       "initiative beta:lychee-init lychee-init|initiative says durian",
		"quince":       "design beta:quince-design quince-design|",
		"tamarind":     "design beta:quince-design quince-design|map says tamarind",
		"feijoa":       "ticket alpha:kumquat-epic/01 Feijoa done|",
		"jujube":       "ticket alpha:kumquat-epic/01 Feijoa done|done says jujube",
		"longan":       "ticket alpha:papaya-backlog/01 Longan cancelled|",
		"sapote":       "ticket alpha:papaya-backlog/01 Longan cancelled|cancelled says sapote",
		"pomelo":       "ticket beta:lychee-init/01 Pomelo of initiative|",
		"rambutan":     "ticket beta:lychee-init/01 Pomelo of initiative|says rambutan",
		"cherimoya":    "ticket beta:quince-design/01 Cherimoya of map|",
		"soursop":      "ticket beta:quince-design/01 Cherimoya of map|says soursop",
		"medlar":       "follow_up alpha:follow-ups/01 Medlar follow-up|",
		"loquat":       "follow_up alpha:follow-ups/01 Medlar follow-up|follow-up says loquat",
	} {
		res := search(query)
		if got := rows(res); !slices.Equal(got, []string{want}) || res.Total != 1 {
			t.Errorf("search %q = %q total %d, want %q", query, got, res.Total, want)
		}
	}
	if res := search("papaya"); len(res.Rows) == 1 && res.Rows[0].Project != "alpha" {
		t.Errorf("project = %q, want alpha", res.Rows[0].Project)
	}
}

func TestFindText_LeavesOutWhatIsNotSearched(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	const word = "needle"
	body := servertest.TicketOpts{Sections: "has " + word}
	epicFile(t, store, "p", "control", "", "has "+word)

	ticket(t, store, "p", tickets.OneOffsEpic, "01", body)
	ticket(t, store, "p", tickets.ArchivedOneOffsEpic, "01", body)
	epicFile(t, store, "p", "needle-old-oneoff", "", "has "+word)
	writeFile(t, filepath.Join(store, "p", "needle-old-oneoff", "issues", oneoff.OneOffFile),
		servertest.TicketFrontMatter("01", servertest.TicketOpts{})+"\n# needle\n")

	ticket(t, store, "p", tickets.ArchivedFollowUpsEpic, "01", body)
	epicFile(t, store, "p", filepath.Join(".archive", "needle-archived"), "", "has "+word)
	ticket(t, store, "p", tickets.FollowUpsEpic, "01", servertest.TicketOpts{Status: "claimed", Sections: "has " + word})
	ticket(t, store, "p", tickets.FollowUpsEpic, "02", servertest.TicketOpts{JudgeResult: "ready", Sections: "has " + word})
	epicFile(t, store, "p", tickets.FollowUpsEpic, "", "has "+word)

	epicFile(t, store, "p", "plain", "", "nothing here")
	ticket(t, store, "p", "plain", "01", servertest.TicketOpts{Unique: word})
	writeFile(t, filepath.Join(store, "p", "plain", "spec.md"), "has "+word)
	writeFile(t, filepath.Join(store, "p", "plain", "run-log.jsonl"), `{"msg":"needle"}`)
	search := start(t, store)

	res := search(word)
	if got, want := addresses(res), []string{"p:control"}; !slices.Equal(got, want) || res.Total != 1 {
		t.Errorf("rows = %q total %d, want %q", got, res.Total, want)
	}
	if got := addresses(search(tickets.FollowUpsEpic)); len(got) != 0 {
		t.Errorf("search %q = %q, want none", tickets.FollowUpsEpic, got)
	}
}

func TestFindText_Matching(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	epicFile(t, store, "p", "e", "", "Blue Heron at dawn\nsecond blue heron\nsplit over\ntwo lines\ncafé éé")
	search := start(t, store)

	const address = "p:e"
	for _, c := range []struct{ query, line string }{
		{"  BLUE heron  ", "Blue Heron at dawn"},
		{"éé", "café éé"},
		{"over two", ""},
		{"é", ""},
		{" a ", ""},
		{"", ""},
	} {
		res := search(c.query)
		want := []string{}
		if c.line != "" {
			want = []string{"epic " + address + " e|" + c.line}
		}
		if got := rows(res); !slices.Equal(got, want) || res.Total != len(want) {
			t.Errorf("search %q = %q total %d, want %q", c.query, got, res.Total, want)
		}
	}
}

func TestFindText_Order(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	epicFile(t, store, "p", "e", "", "nothing")
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seed := func(id string, age int, title, text string) {
		ticket(t, store, "p", "e", id, servertest.TicketOpts{Title: title, Sections: text})
		at := old.Add(time.Duration(age) * time.Hour)
		if err := os.Chtimes(filepath.Join(store, "p", "e", "issues", id+"-t"+id+".md"), at, at); err != nil {
			t.Fatal(err)
		}
	}
	seed("01", 9, "Newest text", "otter")
	seed("02", 1, "Old otter name", "")
	seed("03", 2, "New otter name", "")
	seed("04", 5, "Tie b", "otter")
	seed("05", 5, "Tie a", "otter")
	// A map's row is ordered by the map file.
	epicFile(t, store, "p", "m", "map", "# Otter map")
	at := old.Add(7 * time.Hour)
	if err := os.Chtimes(filepath.Join(store, "p", "m", "ticket.md"), at, at); err != nil {
		t.Fatal(err)
	}
	search := start(t, store)

	want := []string{"p:e/03", "p:e/02", "p:e/01", "p:m", "p:e/04", "p:e/05"}
	if got := addresses(search("otter")); !slices.Equal(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
}

func TestFindText_CutsAt50RowsAndCountsAll(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	for i := range 51 {
		ticket(t, store, "p", "e", fmt.Sprintf("%02d", i+1), servertest.TicketOpts{Sections: "badger"})
	}
	res := start(t, store)("badger")
	if len(res.Rows) != 50 || res.Total != 51 {
		t.Errorf("rows = %d total %d, want 50 and 51", len(res.Rows), res.Total)
	}
}

func TestFindText_SkipsWhatCannotBeRead(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads a locked directory")
	}
	store := t.TempDir()
	epicFile(t, store, "good", "e", "", "ferret")
	epicFile(t, store, "locked", "e", "", "ferret")
	// A link to nothing is a ticket file that cannot be read.
	issues := filepath.Join(store, "good", "e", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(store, "gone"), filepath.Join(issues, "01-ferret.md")); err != nil {
		t.Fatal(err)
	}
	search := start(t, store)
	locked := filepath.Join(store, "locked", "e")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	res := search("ferret")
	if got, want := addresses(res), []string{"good:e"}; !slices.Equal(got, want) || res.Total != 1 {
		t.Errorf("rows = %q total %d, want %q", got, res.Total, want)
	}
}

type failingFollowUps struct{}

func (failingFollowUps) Open() (wirelist.FollowUpList, error) {
	return wirelist.FollowUpList{}, errors.New("store is gone")
}

func TestFindText_WholeSearchFailureIsAnErrorStatus(t *testing.T) {
	t.Parallel()
	searcher := &findtext.Searcher{
		Loaded:      func() map[string][]tickets.Epic { return nil },
		ProjectName: filepath.Base,
		FollowUps:   failingFollowUps{},
	}
	route := findtext.Routes(func() *findtext.Searcher { return searcher })[0]
	rec := httptest.NewRecorder()
	route.WebHandler(rec, httptest.NewRequest(http.MethodGet, "/v1/find-text/?q=otter", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
}
