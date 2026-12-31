package findtext_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/chatdrafts"
	designdrafts "github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
)

func chatDraft(t *testing.T, stateDir, project, name, brief string) string {
	t.Helper()
	id, err := chatdrafts.NewID()
	if err != nil {
		t.Fatal(err)
	}
	d := &ops.ChatDraft{ID: id, Project: project, Name: name, Brief: brief}
	if err := chatdrafts.New(stateDir).Create(d); err != nil {
		t.Fatal(err)
	}
	return id
}

func designDraft(t *testing.T, stateDir, project, slug, idea string) string {
	t.Helper()
	d, err := designdrafts.New(stateDir).Create(project, slug, idea)
	if err != nil {
		t.Fatal(err)
	}
	return d.ID
}

func TestFindText_FindsDrafts(t *testing.T) {
	t.Parallel()
	stateDir, search := startWithState(t, t.TempDir())
	named := chatDraft(t, stateDir, "alpha", "Kumquat plan", "intro\n  brief says mango  ")
	// The label is the brief's first five words.
	unnamed := chatDraft(t, stateDir, "", "", "lychee one two three four\nthen guava")
	slugged := designDraft(t, stateDir, "beta", "quince-slug", "intro\n  idea says durian  ")
	idea := designDraft(t, stateDir, "", "", "papaya one two three four\nthen tamarind")

	for query, want := range map[string]string{
		"kumquat":  "chat_draft " + named + " Kumquat plan|",
		"mango":    "chat_draft " + named + " Kumquat plan|brief says mango",
		"lychee":   "chat_draft " + unnamed + " lychee one two three four|",
		"guava":    "chat_draft " + unnamed + " lychee one two three four|then guava",
		"quince":   "design_draft " + slugged + " quince-slug|",
		"durian":   "design_draft " + slugged + " quince-slug|idea says durian",
		"papaya":   "design_draft " + idea + " papaya one two three four|",
		"tamarind": "design_draft " + idea + " papaya one two three four|then tamarind",
	} {
		if got := rows(search(query)); !slices.Equal(got, []string{want}) {
			t.Errorf("search %q = %q, want %q", query, got, want)
		}
	}
	for query, project := range map[string]string{"mango": "alpha", "guava": "", "durian": "beta"} {
		if res := search(query); len(res.Rows) != 1 || res.Rows[0].Project != project {
			t.Errorf("search %q = %+v, want project %q", query, res.Rows, project)
		}
	}
}

func TestFindText_DraftsShareTheOrderAndTotal(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	epicFile(t, store, "p", "e", "", "nothing")
	ticket(t, store, "p", "e", "01", servertest.TicketOpts{Sections: "otter"})
	stateDir, search := startWithState(t, store)
	chat := chatDraft(t, stateDir, "p", "", "a b c d e otter")
	design := designDraft(t, stateDir, "p", "", "a b c d e otter")

	// The file times disagree with the order the drafts were saved in.
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for path, age := range map[string]int{
		filepath.Join(stateDir, "design-drafts", design, "draft.json"): 1,
		filepath.Join(store, "p", "e", "issues", "01-t01.md"):          2,
		filepath.Join(stateDir, "chat-drafts", chat, "draft.json"):     3,
	} {
		at := old.Add(time.Duration(age) * time.Hour)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}

	res := search("otter")
	if got, want := addresses(res), []string{chat, "p:e/01", design}; !slices.Equal(got, want) || res.Total != 3 {
		t.Errorf("order = %q total %d, want %q", got, res.Total, want)
	}
}

func TestFindText_SkipsAnUnreadableDraftStore(t *testing.T) {
	t.Parallel()
	for _, broken := range []string{"chat-drafts", "design-drafts"} {
		t.Run(broken, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			epicFile(t, store, "p", "e", "", "ferret")
			stateDir, search := startWithState(t, store)
			chat := chatDraft(t, stateDir, "p", "ferret chat", "")
			design := designDraft(t, stateDir, "p", "ferret-design", "")
			// A file where the store's folder should be cannot be listed.
			dir := filepath.Join(stateDir, broken)
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
			writeFile(t, dir, "")

			want := []string{"p:e", chat}
			if broken == "chat-drafts" {
				want = []string{"p:e", design}
			}
			res := search("ferret")
			got := addresses(res)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) || res.Total != len(want) {
				t.Errorf("rows = %q total %d, want %q", got, res.Total, want)
			}
		})
	}
}
