package presentations

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
	deckfile "github.com/elentok/gx/presentations"
	"github.com/elentok/gx/server/presentationlist"
	wirelist "github.com/elentok/gx/server/wire/presentationlist"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

// addListRoute serves the real list route over a docs folder of two
// presentations of the project "p".
func addListRoute(t *testing.T, mux *http.ServeMux) {
	t.Helper()
	store, home := t.TempDir(), t.TempDir()
	env := []string{"HOME=" + home, "XDG_DATA_HOME=" + home}
	data, err := config.DirsFrom(env).DataDir()
	if err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(store, "p", "project.json"): `{"name":"p"}`,
		deckfile.File(data, "p", "deck"):          `{"version":1,"title":"Two\nlines\there","slides":[{"layout":"opening","title":"Hi"}]}`,
		deckfile.File(data, "p", "bad"):           `{`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Unix(100, 0)
	if err := os.Chtimes(deckfile.File(data, "p", "bad"), at, at); err != nil {
		t.Fatal(err)
	}
	for _, r := range presentationlist.Routes(nil, nil, nil, nil, func() (string, []string) { return store, env },
		func() *slog.Logger { return slog.New(slog.DiscardHandler) }) {
		if r.Pattern == "GET /v1/presentations" {
			mux.HandleFunc(r.Pattern, r.Handler)
		}
	}
}

func TestListVerb_PrintsOneLinePerPresentation(t *testing.T) {
	out, err := run(t, "list")
	if err != nil {
		t.Fatal(err)
	}
	want := "p:deck\t1\tTwo lines here\np:bad\tunreadable\tbad\n"
	if out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}

func TestListVerb_PrintsTheRoutesAnswerForItsQuery(t *testing.T) {
	out, err := run(t, "list", "--search", "lines", "--limit", "1", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got wirelist.PresentationList
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Total != 1 || len(got.Presentations) != 1 || got.Presentations[0].Address != "p:deck" {
		t.Errorf("output = %q, err %v", out, err)
	}
	out, err = run(t, "list", "--limit", "1", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Total != 2 || len(got.Presentations) != 1 {
		t.Errorf("output = %q, err %v", out, err)
	}
}

// run runs `presentations` against a fake server that shows only "p:deck".
func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	addListRoute(t, mux)
	mux.HandleFunc("GET /v1/presentations/show", func(w http.ResponseWriter, r *http.Request) {
		if address := r.URL.Query().Get("address"); address != "p:deck" {
			http.Error(w, "no presentation "+address, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(wirelist.Presentation{
			Address: "p:deck", Project: "p", Title: "Deck", UpdatedAt: time.Unix(0, 0).UTC(),
			Slides: []wirelist.PresentationSlide{
				{Layout: "opening", Title: "Hi", Subtitle: "there"},
				{Layout: "content", Title: "second\nline", Columns: [][]wirelist.PresentationPart{
					{{Type: "text", Text: "x"}},
					{{Type: "image", Problem: wirelist.PresentationPartProblemMissingImage}, {Problem: wirelist.PresentationPartProblemUnknown}},
				}},
			},
		})
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	cmd := NewCmd(cmdbase.Env{Env: cmdtest.EnvFor(t), NewClient: func() (*apiclient.Client, error) { return apiclient.New(sock), nil }})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err = cmd.Execute()
	return out.String(), err
}

func TestShowVerb_PrintsTheSlidesAndTheirParts(t *testing.T) {
	out, err := run(t, "show", "p:deck")
	if err != nil {
		t.Fatal(err)
	}
	want := "p:deck\tDeck\n" +
		"1\topening\tHi\n" +
		"2\tcontent\tsecond line\n" +
		"\ttext\n" +
		"\timage (missing image)\n" +
		"\tunknown part\n"
	if out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}

func TestShowVerb_PrintsJSON(t *testing.T) {
	out, err := run(t, "show", "p:deck", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got wirelist.Presentation
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Title != "Deck" || len(got.Slides) != 2 {
		t.Errorf("output = %q, err %v", out, err)
	}
}

func TestShowVerb_SaysThereIsNoSuchPresentation(t *testing.T) {
	_, err := run(t, "show", "p:nope")
	const want = "server read failed: no presentation p:nope"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}
