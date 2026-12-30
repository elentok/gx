package presentationlist_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/presentations"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/presentationlist"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/presentationlist"
)

const png = "\x89PNG\r\n\x1a\nrest"

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	os.Exit(m.Run())
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// docs is a store with the project "web" and an empty docs folder.
func docs(t *testing.T) (store, data string) {
	t.Helper()
	store, data = t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(store, "web-folder", "project.json"), `{"name":"web"}`)
	return store, data
}

func deck(data string) string { return presentations.File(data, "web-folder", "deck") }

func oneSlide(parts string) string {
	return `{"version":1,"title":"Deck","slides":[{"layout":"content","title":"S","columns":[[` + parts + `]]}]}`
}

func TestChanged_RecordsThenPublishesThenCommits_EvenWhenTheCommitFails(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"failed commit", `{"address":"web:deck","session_id":"c1"}`,
			[]string{"record web:deck c1", "presentation-changed web:deck", "commit"}},
		{"no body", "", []string{"record  ", "presentation-changed ", "commit"}},
	} {
		var got []string
		commit := func() error {
			got = append(got, "commit")
			return errors.New("no commit")
		}
		publish := func(ev wire.Event) { got = append(got, ev.Type+" "+ev.Address) }
		record := func(address, id string) error {
			got = append(got, "record "+address+" "+id)
			return nil
		}
		routes := presentationlist.Routes(commit, publish, record, nil, nil, nil)
		i := slices.IndexFunc(routes, func(r wire.Route) bool { return r.Pattern == "POST /v1/presentations/changed" })
		w := httptest.NewRecorder()

		routes[i].Handler(w, httptest.NewRequest(http.MethodPost, "/v1/presentations/changed", strings.NewReader(tc.body)))

		if w.Code != http.StatusInternalServerError || !slices.Equal(got, tc.want) {
			t.Errorf("%s: status %d, calls %q; want 500, %q", tc.name, w.Code, got, tc.want)
		}
	}
}

func TestShow_NamesTheNewestPlainChatThatChangedThePresentation(t *testing.T) {
	t.Parallel()
	h := servertest.Start(t, servertest.WithEnv("XDG_DATA_HOME="+t.TempDir()))
	data, err := config.DirsFrom([]string{"HOME=" + h.Env("HOME"), "XDG_DATA_HOME=" + h.Env("XDG_DATA_HOME")}).DataDir()
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(h.TicketStore, "web-folder", "project.json"), `{"name":"web"}`)
	writeFile(t, deck(data), oneSlide(""))
	// chat writes the record of a chat that changed web:deck in the given year.
	chat := func(id string, year int, fields string) {
		writeFile(t, filepath.Join(h.SessionsDir, id, "meta.json"),
			fmt.Sprintf(`{"id":%q,"presentations":{"web:deck":"%d-01-01T00:00:00Z"}%s}`, id, year, fields))
	}
	wantChat := func(step, want string) {
		t.Helper()
		got, err := h.Client.Presentations.Show(t.Context(), "web:deck")
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if got.ChatID != want {
			t.Errorf("%s: chat_id = %q, want %q", step, got.ChatID, want)
		}
	}

	wantChat("no chat", "")
	// The ids sort against the times, so the order of the folders cannot pass.
	chat("a-newer", 2026, "")
	chat("b-older", 2025, "")
	wantChat("two chats", "a-newer")
	chat("a-newer", 2026, `,"flow":"design"`)
	wantChat("newer promoted", "b-older")
	chat("a-newer", 2026, "")
	writeFile(t, deck(data), "not json")
	wantChat("cannot be shown", "a-newer")
	if err := os.RemoveAll(filepath.Join(h.SessionsDir, "a-newer")); err != nil {
		t.Fatal(err)
	}
	wantChat("newer removed", "b-older")
}

func TestShow_ReturnsAGoodPresentationAndItsLaterChange(t *testing.T) {
	t.Parallel()
	store, data := docs(t)
	writeFile(t, deck(data), `{"version":1,"title":"Deck","extra":1,"slides":[
		{"id":"a","layout":"opening","title":"Hi","subtitle":"there"},
		{"layout":"content","title":"S","columns":[[{"type":"text","text":"x","extra":2}]]}]}`)

	got, err := presentationlist.Show(store, data, "web:deck")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(deck(data))
	if err != nil {
		t.Fatal(err)
	}
	want := wirelist.Presentation{
		Address: "web:deck", Project: "web", Title: "Deck", UpdatedAt: info.ModTime(),
		Slides: []wirelist.PresentationSlide{
			{ID: "a", Layout: "opening", Title: "Hi", Subtitle: "there"},
			{Layout: "content", Title: "S", Columns: [][]wirelist.PresentationPart{{{Type: "text", Text: "x"}}}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Show =\n%+v\nwant\n%+v", got, want)
	}

	writeFile(t, deck(data), strings.Replace(oneSlide(""), "Deck", "Changed", 1))
	if got, err = presentationlist.Show(store, data, "web:deck"); err != nil || got.Title != "Changed" {
		t.Errorf("after a change: title %q, err %v", got.Title, err)
	}
}

func TestShow_NamesAFileWithNoTitleAfterItsFolder(t *testing.T) {
	t.Parallel()
	store, data := docs(t)
	writeFile(t, deck(data), `{"version":1,"slides":[{"layout":"opening","title":"Hi"}]}`)

	got, err := presentationlist.Show(store, data, "web:deck")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "deck" || got.Reason != "" || len(got.Slides) != 1 {
		t.Errorf("Show = %+v, want title deck, no reason, 1 slide", got)
	}
}

func TestShow_GivesTheReasonAWholeFileCannotBeShown(t *testing.T) {
	t.Parallel()
	const good = `{"layout":"opening","title":"a"}`
	slides := func(second string) string {
		return `{"version":1,"title":"Deck","slides":[` + good + `,` + second + `]}`
	}
	for _, tc := range []struct{ name, file, want string }{
		{"not JSON", `{`, "The file is not valid JSON."},
		{"version", `{"version":2,"title":"Deck","slides":[]}`, "The file has a version gx does not know."},
		{"no slides", `{"version":1,"title":"Deck","slides":[]}`, "The file has no slides."},
		{"no title", slides(`{"layout":"opening"}`), "Slide 2 has no title."},
		{"layout", slides(`{"layout":"wide","title":"b"}`), "Slide 2 has an unknown layout."},
		{"no columns", slides(`{"layout":"content","title":"b"}`), "Slide 2 needs 1 or 2 columns."},
		{"3 columns", slides(`{"layout":"content","title":"b","columns":[[],[],[]]}`), "Slide 2 needs 1 or 2 columns."},
		{"first wins", slides(`{"layout":"wide","title":"b"},{"layout":"opening"}`), "Slide 2 has an unknown layout."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store, data := docs(t)
			writeFile(t, deck(data), tc.file)
			got, err := presentationlist.Show(store, data, "web:deck")
			if err != nil {
				t.Fatal(err)
			}
			if got.Reason != tc.want || len(got.Slides) != 0 || got.Title != "deck" || got.Project != "web" || got.UpdatedAt.IsZero() {
				t.Errorf("Show = %+v, want reason %q, title deck, no slides", got, tc.want)
			}
		})
	}
}

func TestShow_MarksOnlyTheBrokenPart(t *testing.T) {
	t.Parallel()
	const name = "img-1-0123abcd.png"
	unknown := wirelist.PresentationPart{Problem: wirelist.PresentationPartProblemUnknown}
	image := wirelist.PresentationPart{Type: "image", Src: name, Alt: "a"}
	missing := image
	missing.Problem = wirelist.PresentationPartProblemMissingImage
	imagePart := `{"type":"image","src":"` + name + `","alt":"a"}`
	for _, tc := range []struct {
		name, part string
		hasImage   bool
		want       wirelist.PresentationPart
	}{
		{"unknown type", `{"type":"video"}`, false, unknown},
		{"not an object", `7`, false, unknown},
		{"missing field", `{"type":"text"}`, false, unknown},
		{"wrong field type", `{"type":"list","items":"x"}`, false, unknown},
		{"broken card", `{"type":"cards","cards":[{"title":"t"}]}`, false, unknown},
		{"over limit", `{"type":"table","head":["1","2","3","4","5","6"],"rows":[["1"]]}`, false,
			wirelist.PresentationPart{Type: "table", Head: []string{"1", "2", "3", "4", "5", "6"}, Rows: [][]string{{"1"}}}},
		{"image", imagePart, true, image},
		{"missing image", imagePart, false, missing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store, data := docs(t)
			writeFile(t, deck(data), oneSlide(tc.part+`,{"type":"diagram","source":"d"}`))
			if tc.hasImage {
				writeFile(t, filepath.Join(filepath.Dir(deck(data)), "images", name), png)
			}
			got, err := presentationlist.Show(store, data, "web:deck")
			if err != nil {
				t.Fatal(err)
			}
			want := [][]wirelist.PresentationPart{{tc.want, {Type: "diagram", Source: "d"}}}
			if got.Reason != "" || len(got.Slides) != 1 || !reflect.DeepEqual(got.Slides[0].Columns, want) {
				t.Errorf("Show = %+v, want columns %+v", got, want)
			}
		})
	}
}

func TestShow_IsNotFoundForAnAddressWithNoPresentation(t *testing.T) {
	t.Parallel()
	store, data := docs(t)
	writeFile(t, deck(data), oneSlide(""))
	// A removed project keeps its folders and loses its project.json.
	writeFile(t, presentations.File(data, "gone", "deck"), oneSlide(""))
	writeFile(t, filepath.Join(store, "gone", "epic.md"), "")
	writeFile(t, filepath.Join(config.DocsDir(data), "slides.json"), oneSlide(""))
	for _, address := range []string{"", "web", "nope:deck", "gone:deck", "web:nope", "web:..", "web:.", "web:deck/../deck", "web:a:b", "..:deck"} {
		if _, err := presentationlist.Show(store, data, address); !errors.Is(err, presentations.ErrNoPresentation) {
			t.Errorf("Show(%q) = %v, want ErrNoPresentation", address, err)
		}
	}
}

func TestImageRoute_ServesOnlyTheImagesGxNamed(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	data, err := config.DirsFrom([]string{"HOME=" + h.Env("HOME"), "XDG_DATA_HOME=" + h.Env("XDG_DATA_HOME")}).DataDir()
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(h.TicketStore, "web-folder", "project.json"), `{"name":"web"}`)
	file := deck(data)
	images := filepath.Join(filepath.Dir(file), "images")
	writeFile(t, file, oneSlide(""))
	writeFile(t, filepath.Join(images, "img-1-0123abcd.png"), png)
	writeFile(t, filepath.Join(images, "other.png"), png)
	writeFile(t, filepath.Join(images, "img-2-0123abcd.png"), "<html>")
	outside := filepath.Join(t.TempDir(), "img-3-0123abcd.png")
	writeFile(t, outside, png)
	if err := os.Symlink(outside, filepath.Join(images, "img-3-0123abcd.png")); err != nil {
		t.Fatal(err)
	}
	cookie := servertest.Login(t, h.StateDir, base)

	get := func(path string, signedIn bool) (int, string, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if signedIn {
			req.AddCookie(cookie)
		}
		resp, err := servertest.WebClient().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header.Get("Content-Type"), string(body)
	}
	const route = "/v1/presentations/images/"
	good := route + "web:deck/img-1-0123abcd.png"
	if code, kind, body := get(good, true); code != http.StatusOK || kind != "image/png" || body != png {
		t.Errorf("GET %s = %d %q %q", good, code, kind, body)
	}
	if code, _, body := get(good, false); code == http.StatusOK || body == png {
		t.Errorf("GET %s with no login = %d", good, code)
	}
	for _, path := range []string{
		"web:deck/other.png",
		"web:deck/img-2-0123abcd.png",
		"web:deck/img-3-0123abcd.png",
		"web:deck/..%2Fslides.json",
		"web:deck/%2E%2E/slides.json",
		"web:deck%2Fimages/img-1-0123abcd.png",
		"web:nope/img-1-0123abcd.png",
		"nope:deck/img-1-0123abcd.png",
		"web:deck",
	} {
		if code, _, body := get(route+path, true); code != http.StatusNotFound || body == png {
			t.Errorf("GET %s = %d, want 404", path, code)
		}
	}
	const show = "/v1/presentations/show?address="
	code, kind, body := get(show+"web:deck", true)
	var shown wirelist.Presentation
	if err := json.Unmarshal([]byte(body), &shown); code != http.StatusOK || kind != "application/json" || err != nil || shown.Title != "Deck" {
		t.Errorf("GET %sweb:deck = %d %q %q", show, code, kind, body)
	}
	if code, _, body := get(show+"web:deck", false); code == http.StatusOK || strings.Contains(body, "Deck") {
		t.Errorf("GET %sweb:deck with no login = %d %q", show, code, body)
	}
	if code, _, body := get(show+"web:nope", true); code != http.StatusNotFound || body != "no presentation web:nope\n" {
		t.Errorf("GET %sweb:nope = %d %q", show, code, body)
	}
	for _, pattern := range server.RoutePatterns() {
		if strings.Contains(pattern, "presentations/images") {
			t.Errorf("the socket serves %s", pattern)
		}
	}
}
