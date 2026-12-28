package presentationlist_test

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/presentations"
	"github.com/elentok/gx/server/presentationlist"
	wirelist "github.com/elentok/gx/server/wire/presentationlist"
)

// put writes a presentation of the project folder, changed at minute.
func put(t *testing.T, data, folder, name, content string, minute int) {
	t.Helper()
	path := presentations.File(data, folder, name)
	writeFile(t, path, content)
	at := time.Date(2026, 1, 1, 0, minute, 0, 0, time.UTC)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func list(t *testing.T, store, data string, q wirelist.ListQuery) wirelist.PresentationList {
	t.Helper()
	got, err := presentationlist.List(store, data, q, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func addresses(l wirelist.PresentationList) []string {
	var out []string
	for _, r := range l.Presentations {
		out = append(out, r.Address)
	}
	return out
}

func TestList_IsNewestFirstWithTiesByAddress(t *testing.T) {
	t.Parallel()
	store, data := docs(t)
	writeFile(t, filepath.Join(store, "a-folder", "project.json"), `{"name":"zed"}`)
	put(t, data, "web-folder", "old", oneSlide(""), 1)
	put(t, data, "web-folder", "new", `{"version":1,"title":"New","slides":[
		{"layout":"opening","title":"Hi"},{"layout":"opening","title":"Bye"}]}`, 3)
	put(t, data, "a-folder", "tie", oneSlide(""), 2)
	put(t, data, "web-folder", "tie", oneSlide(""), 2)

	got := list(t, store, data, wirelist.ListQuery{})

	want := []string{"web:new", "web:tie", "zed:tie", "web:old"}
	if !slices.Equal(addresses(got), want) || got.Total != 4 {
		t.Fatalf("list = %q total %d, want %q total 4", addresses(got), got.Total, want)
	}
	row, err := json.Marshal(got.Presentations[0])
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(presentations.File(data, "web-folder", "new"))
	if err != nil {
		t.Fatal(err)
	}
	at, err := json.Marshal(info.ModTime())
	if err != nil {
		t.Fatal(err)
	}
	wantRow := `{"address":"web:new","project":"web","name":"new","title":"New","slide_count":2,"updated_at":` + string(at) +
		`,"first_slide":{"id":"","layout":"opening","title":"Hi"},"unreadable":false}`
	if string(row) != wantRow {
		t.Errorf("row = %s, want %s", row, wantRow)
	}
}

func TestList_StopsAtTheLimitAndCountsEveryMatch(t *testing.T) {
	t.Parallel()
	store, data := docs(t)
	for i := range 52 {
		put(t, data, "web-folder", fmt.Sprintf("d%02d", i), oneSlide(""), i)
	}

	if got := list(t, store, data, wirelist.ListQuery{}); len(got.Presentations) != 50 || got.Total != 52 {
		t.Errorf("default = %d rows total %d, want 50 and 52", len(got.Presentations), got.Total)
	}
	got := list(t, store, data, wirelist.ListQuery{Limit: 2})
	if want := []string{"web:d51", "web:d50"}; !slices.Equal(addresses(got), want) || got.Total != 52 {
		t.Errorf("limit 2 = %q total %d, want %q and 52", addresses(got), got.Total, want)
	}
}

func TestList_SearchesTheTitleTheProjectAndTheWordsOfASlide(t *testing.T) {
	t.Parallel()
	store, data := docs(t)
	writeFile(t, filepath.Join(store, "other-folder", "project.json"), `{"name":"Gadget"}`)
	put(t, data, "web-folder", "deck", `{"version":1,"title":"Roadmap","slides":[
		{"layout":"opening","title":"Hi"},
		{"layout":"content","title":"S","columns":[[
			{"type":"cards","cards":[{"title":"c","text":"Zebra crossing"}]},
			{"type":"diagram","source":"hiddensource"},
			{"type":"image","src":"img-1-0123abcd.png","alt":"hiddenalt","caption":"shown caption"}]]}]}`, 2)
	put(t, data, "other-folder", "untitled", `{"version":1,"slides":[{"layout":"opening","title":"x"}]}`, 1)

	for search, want := range map[string][]string{
		"ROADMAP":        {"web:deck"},
		"gadg":           {"Gadget:untitled"},
		"untitled":       {"Gadget:untitled"},
		"zebra CROSSING": {"web:deck"},
		"shown caption":  {"web:deck"},
		"hiddensource":   nil,
		"hiddenalt":      nil,
	} {
		got := list(t, store, data, wirelist.ListQuery{Search: search})
		if !slices.Equal(addresses(got), want) || got.Total != len(want) || got.Presentations == nil {
			t.Errorf("search %q = %#v total %d, want %q", search, addresses(got), got.Total, want)
		}
	}
}

func TestList_GivesAnUnreadableFileARowBesideTheGoodOnes(t *testing.T) {
	t.Parallel()
	store, data := docs(t)
	put(t, data, "web-folder", "good", oneSlide(""), 2)
	put(t, data, "web-folder", "bad", `{"title":"Secret`, 1)

	got := list(t, store, data, wirelist.ListQuery{})

	if len(got.Presentations) != 2 || got.Presentations[0].Title != "Deck" || got.Presentations[0].Unreadable {
		t.Fatalf("rows = %+v", got.Presentations)
	}
	bad := got.Presentations[1]
	bad.UpdatedAt = time.Time{}
	want := wirelist.PresentationRow{Address: "web:bad", Project: "web", Name: "bad", Title: "bad", Unreadable: true}
	if bad != want || got.Presentations[1].UpdatedAt.IsZero() {
		t.Errorf("unreadable row = %+v, want %+v with its time", bad, want)
	}
	for search, want := range map[string][]string{"BAD": {"web:bad"}, "secret": nil, "web": {"web:good", "web:bad"}} {
		if got := addresses(list(t, store, data, wirelist.ListQuery{Search: search})); !slices.Equal(got, want) {
			t.Errorf("search %q = %q, want %q", search, got, want)
		}
	}
}

func TestList_LeavesOutWhatIsNotAPresentationOfALiveProject(t *testing.T) {
	t.Parallel()
	store, data := docs(t)
	writeFile(t, filepath.Join(store, "locked", "project.json"), `{"name":"locked"}`)
	put(t, data, "web-folder", "deck", oneSlide(""), 1)
	put(t, data, "locked", "deck", oneSlide(""), 1)
	// A removed project keeps its folders and loses its project.json.
	put(t, data, "gone", "deck", oneSlide(""), 1)
	writeFile(t, filepath.Join(config.DocsDir(data), "web-folder", "empty", "notes.txt"), "x")
	lockedDocs := filepath.Join(config.DocsDir(data), "locked")
	if err := os.Chmod(lockedDocs, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(lockedDocs, 0o755) })
	var logged strings.Builder

	got, err := presentationlist.List(store, data, wirelist.ListQuery{}, slog.New(slog.NewTextHandler(&logged, nil)))
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"web:deck"}; !slices.Equal(addresses(got), want) {
		t.Errorf("list = %q, want %q", addresses(got), want)
	}
	if !strings.Contains(logged.String(), "project=locked") {
		t.Errorf("log = %q, want the unreadable project", logged.String())
	}
}

func TestList_OfAnEmptyStoreIsAnEmptyList(t *testing.T) {
	t.Parallel()
	out, err := json.Marshal(list(t, t.TempDir(), t.TempDir(), wirelist.ListQuery{}))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"presentations":[],"total":0}`; string(out) != want {
		t.Errorf("empty list = %s, want %s", out, want)
	}
}
