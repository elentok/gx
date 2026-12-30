package presentations

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/transcript"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

const deck = `{"version": 1, "title": "Demo", "slides": [
  {"layout": "content", "title": "One", "columns": [[{"type": "diagram", "source": "flowchart TD\n  A --> B"}]]}
]}`

// brokenDeck is deck with a diagram Pele cannot draw.
var brokenDeck = strings.Replace(deck, "flowchart TD", "nothing", 1)

const brokenDiagram = "slide 1, column 1, component 1: the diagram cannot be drawn: No diagram type detected"

type fixture struct {
	repo, docs, input string
}

// setup is an isolated store holding project "mine", whose store folder is
// "mine-folder", and a deck file in the repo.
func setup(t *testing.T) fixture {
	t.Helper()
	store := cmdtest.IsolateTicketStore(t)
	repo := testutil.TempRepo(t)
	dir := cmdtest.AddProject(t, store, "mine", repo)
	if err := os.Rename(dir, filepath.Join(store, "mine-folder")); err != nil {
		t.Fatal(err)
	}
	f := fixture{repo: repo, docs: filepath.Join(filepath.Dir(store), "docs"), input: filepath.Join(repo, "deck.json")}
	writeFile(t, f.input, deck)
	return f
}

func (f fixture) slidesPath(name string) string {
	return filepath.Join(f.docs, "mine-folder", name, "slides.json")
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func run(t *testing.T, cwd string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	return runWith(t, cwd, nil, args...)
}

// pingServer serves the changed ping on a unix socket, and returns the dialer
// for it and the bodies of the pings so far.
func pingServer(t *testing.T) (func() (*apiclient.Client, error), func() []string) {
	t.Helper()
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var pings []string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/presentations/changed", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		pings = append(pings, string(body))
		w.WriteHeader(http.StatusNoContent)
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	dial := func() (*apiclient.Client, error) { return apiclient.New(sock), nil }
	return dial, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(pings)
	}
}

func runWith(t *testing.T, cwd string, dial func() (*apiclient.Client, error), args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	env := cmdbase.Env{
		Stdout:    &out,
		Stderr:    &errOut,
		Getwd:     func() (string, error) { return cwd, nil },
		Env:       cmdtest.EnvFor(t),
		Getenv:    os.Getenv,
		NewClient: dial,
	}
	err = cmdtest.Run(t, env, append([]string{"presentations"}, args...), New(Deps{Env: env}))
	return out.String(), errOut.String(), err
}

// handshakeServer is a running server whose web UI is at webURL, "" for off.
func handshakeServer(t *testing.T, webURL string) func() (*apiclient.Client, error) {
	t.Helper()
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/handshake", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(wire.Handshake{APIVersion: wire.APIVersion, WebURL: webURL})
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return func() (*apiclient.Client, error) { return apiclient.New(sock), nil }
}

func TestCreateAndSave_PrintThePageLinkOrTheAddress(t *testing.T) {
	const address = "mine:my deck #1"
	down := func(t *testing.T) func() (*apiclient.Client, error) {
		sock := filepath.Join(cmdtest.ShortTempDir(t), "none.sock")
		return func() (*apiclient.Client, error) { return apiclient.New(sock), nil }
	}
	tests := []struct {
		name string
		dial func(*testing.T) func() (*apiclient.Client, error)
		want string
	}{
		{"web on", func(t *testing.T) func() (*apiclient.Client, error) {
			return handshakeServer(t, "http://gx.test:1234/")
		}, "http://gx.test:1234/#/presentations/mine:my%20deck%20%231\n"},
		{"web off", func(t *testing.T) func() (*apiclient.Client, error) { return handshakeServer(t, "") }, address + "\n"},
		{"server down", down, address + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t)
			dial := tt.dial(t)

			out, _, err := runWith(t, f.repo, dial, "create", address, f.input)
			if err != nil || out != tt.want {
				t.Errorf("create = %q, %v; want %q", out, err, tt.want)
			}

			base := fmt.Sprintf("%x", sha256.Sum256([]byte(readFile(t, f.slidesPath("my deck #1")))))
			out, _, err = runWith(t, f.repo, dial, "save", address, f.input, "--base", base)
			if err != nil || out != tt.want {
				t.Errorf("save = %q, %v; want %q", out, err, tt.want)
			}
		})
	}
}

func revisionLine(content string) string {
	return fmt.Sprintf("revision: %x\n", sha256.Sum256([]byte(content)))
}

func TestWrites_PingTheServerOnlyWhenTheyWrite(t *testing.T) {
	f := setup(t)
	dial, pings := pingServer(t)
	broken := filepath.Join(f.repo, "broken.json")
	writeFile(t, broken, brokenDeck)
	writeFile(t, filepath.Join(f.repo, "a.png"), "\x89PNG\r\n\x1a\n")
	for _, step := range []struct {
		args    []string
		refused bool
		pings   int
	}{
		{args: []string{"create", "mine:demo", "broken.json"}, refused: true, pings: 0},
		{args: []string{"create", "mine:demo", "deck.json"}, pings: 1},
		{args: []string{"save", "mine:demo", "deck.json", "--base", "stale"}, refused: true, pings: 1},
		{args: []string{"save", "mine:demo", "deck.json", "--base", "current"}, pings: 2},
		{args: []string{"add-image", "mine:none", "a.png"}, refused: true, pings: 2},
		{args: []string{"add-image", "mine:demo", "a.png"}, pings: 3},
	} {
		if n := len(step.args) - 1; step.args[n] == "current" {
			step.args[n] = fmt.Sprintf("%x", sha256.Sum256([]byte(readFile(t, f.slidesPath("demo")))))
		}

		_, _, err := runWith(t, f.repo, dial, step.args...)

		if (err != nil) != step.refused {
			t.Fatalf("%v: err = %v, want refused = %v", step.args, err, step.refused)
		}
		if got := len(pings()); got != step.pings {
			t.Errorf("%v: pings = %d, want %d", step.args, got, step.pings)
		}
	}
}

func TestWrites_SendTheAddressAndTheChatID(t *testing.T) {
	for _, session := range []string{"chat-1", ""} {
		t.Run("session="+session, func(t *testing.T) {
			t.Setenv("GX_AGENT_SESSION", session)
			f := setup(t)
			dial, pings := pingServer(t)
			writeFile(t, filepath.Join(f.repo, "a.png"), "\x89PNG\r\n\x1a\n")
			write := func(args ...string) {
				t.Helper()
				if _, _, err := runWith(t, f.repo, dial, args...); err != nil {
					t.Fatalf("%v: %v", args, err)
				}
			}

			write("create", "demo", "deck.json")
			revision := fmt.Sprintf("%x", sha256.Sum256([]byte(readFile(t, f.slidesPath("demo")))))
			write("save", "demo", "deck.json", "--base", revision)
			write("add-image", "demo", "a.png")

			want := `{"address":"mine:demo","session_id":"chat-1"}`
			if session == "" {
				want = `{"address":"mine:demo"}`
			}
			if got := pings(); !slices.Equal(got, []string{want, want, want}) {
				t.Errorf("bodies = %q, want 3 of %q", got, want)
			}
		})
	}
}

func TestCreateThenShow_ReturnsTheWrittenFileAndItsRevision(t *testing.T) {
	f := setup(t)

	out, _, err := run(t, f.repo, "create", "mine:demo", "deck.json")
	if err != nil {
		t.Fatal(err)
	}
	if out != "mine:demo\n" {
		t.Errorf("create printed %q; want the address only", out)
	}
	written := readFile(t, f.slidesPath("demo"))
	if strings.Count(written, `"id": "`) != 2 || !strings.Contains(written, "A --> B") {
		t.Errorf("written file = %s; want indented, unescaped, with both ids", written)
	}

	out, errOut, err := run(t, f.repo, "show", "mine:demo")
	if err != nil {
		t.Fatal(err)
	}
	if out != written {
		t.Errorf("show printed %q; want the file %q", out, written)
	}
	if errOut != revisionLine(written) {
		t.Errorf("stderr = %q; want %q", errOut, revisionLine(written))
	}
}

func TestCreate_ABareNameBelongsToTheProjectOfTheCurrentFolder(t *testing.T) {
	f := setup(t)

	out, _, err := run(t, f.repo, "create", "demo", f.input)
	if err != nil {
		t.Fatal(err)
	}
	if out != "mine:demo\n" {
		t.Errorf("create printed %q", out)
	}
	if out, _, err = run(t, f.repo, "show", "demo"); err != nil || out != readFile(t, f.slidesPath("demo")) {
		t.Errorf("show by bare name = %q, %v", out, err)
	}
}

func TestCreate_Refusals(t *testing.T) {
	tests := []struct {
		name, address, content, want string
	}{
		{"unknown project", "other:demo", deck, `no project "other"`},
		{"dot name", "mine:.demo", deck, "invalid presentation name"},
		{"dot dot", "mine:..", deck, "invalid presentation name"},
		{"slash", "mine:a/b", deck, "invalid presentation name"},
		{"backslash", `mine:a\b`, deck, "invalid presentation name"},
		{"colon", "mine:a:b", deck, "invalid presentation name"},
		{"empty name", "mine:", deck, "invalid presentation name"},
		{"broken file", "mine:demo", `{"version": 1, "title": "Demo", "slides": []}`, "there are no slides"},
		{"broken diagram", "mine:demo", brokenDeck, brokenDiagram},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t)
			writeFile(t, f.input, tt.content)

			_, _, err := run(t, f.repo, "create", tt.address, f.input)

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v; want %q", err, tt.want)
			}
			if _, err := os.Stat(f.docs); !os.IsNotExist(err) {
				t.Errorf("docs folder: %v; want nothing written", err)
			}
		})
	}
}

func TestCreate_RefusesAnExistingPresentationAndLeavesIt(t *testing.T) {
	f := setup(t)
	if _, _, err := run(t, f.repo, "create", "mine:demo", f.input); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, f.slidesPath("demo"))
	writeFile(t, f.input, strings.Replace(deck, "Demo", "Changed", 1))

	_, _, err := run(t, f.repo, "create", "mine:demo", f.input)

	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("err = %v; want already exists", err)
	}
	if got := readFile(t, f.slidesPath("demo")); got != before {
		t.Errorf("file changed to %s", got)
	}
}

func TestShow_PrintsABrokenFileAsItIs(t *testing.T) {
	f := setup(t)
	const broken = `{"version": 7,`
	if err := os.MkdirAll(filepath.Dir(f.slidesPath("demo")), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, f.slidesPath("demo"), broken)

	out, errOut, err := run(t, f.repo, "show", "mine:demo")

	if err != nil || out != broken || errOut != revisionLine(broken) {
		t.Errorf("show = %q, %q, %v; want the file and its revision", out, errOut, err)
	}
}

func TestSave_WithTheShownRevisionOnceOnly(t *testing.T) {
	f := setup(t)
	if _, _, err := run(t, f.repo, "create", "mine:demo", f.input); err != nil {
		t.Fatal(err)
	}
	_, shown, err := run(t, f.repo, "show", "mine:demo")
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSpace(strings.TrimPrefix(shown, "revision: "))
	writeFile(t, f.input, strings.Replace(deck, "Demo", "Changed", 1))

	out, _, err := run(t, f.repo, "save", "mine:demo", "deck.json", "--base", base)

	if err != nil || out != "mine:demo\n" {
		t.Fatalf("save = %q, %v; want the address only", out, err)
	}
	saved := readFile(t, f.slidesPath("demo"))
	if !strings.Contains(saved, "Changed") {
		t.Errorf("file = %s; want the change", saved)
	}

	_, _, err = run(t, f.repo, "save", "mine:demo", "deck.json", "--base", base)

	if err == nil || !strings.Contains(err.Error(), "gx presentations show mine:demo") {
		t.Errorf("err = %v; want a refusal that names show", err)
	}
	if got := readFile(t, f.slidesPath("demo")); got != saved {
		t.Errorf("file changed to %s", got)
	}
}

func TestSave_Refusals(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no base", []string{"mine:demo", "deck.json"}, `"base" not set`},
		{"missing presentation", []string{"mine:demo", "deck.json", "--base", "abc"}, "no presentation mine:demo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t)

			_, _, err := run(t, f.repo, append([]string{"save"}, tt.args...)...)

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v; want %q", err, tt.want)
			}
			if _, err := os.Stat(f.docs); !os.IsNotExist(err) {
				t.Errorf("docs folder: %v; want nothing written", err)
			}
		})
	}
}

func TestSave_RefusesABrokenDiagramAndLeavesTheFile(t *testing.T) {
	f := setup(t)
	if _, _, err := run(t, f.repo, "create", "mine:demo", f.input); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, f.slidesPath("demo"))
	writeFile(t, f.input, brokenDeck)

	_, _, err := run(t, f.repo, "save", "mine:demo", f.input, "--base", fmt.Sprintf("%x", sha256.Sum256([]byte(before))))

	if err == nil || !strings.Contains(err.Error(), brokenDiagram) {
		t.Fatalf("err = %v; want %q", err, brokenDiagram)
	}
	if got := readFile(t, f.slidesPath("demo")); got != before {
		t.Errorf("file changed to %s", got)
	}
}

func TestCreateAndSave_PrintWarningsOnStderr(t *testing.T) {
	f := setup(t)
	writeFile(t, f.input, strings.Replace(deck, "One", strings.Repeat("w ", 101), 1))
	const want = "warning: slide 1: 101 words, more than 100\n"

	_, errOut, err := run(t, f.repo, "create", "mine:demo", f.input)
	if err != nil || errOut != want {
		t.Errorf("create: stderr = %q, %v; want %q", errOut, err, want)
	}

	base := fmt.Sprintf("%x", sha256.Sum256([]byte(readFile(t, f.slidesPath("demo")))))
	_, errOut, err = run(t, f.repo, "save", "mine:demo", f.input, "--base", base)
	if err != nil || errOut != want {
		t.Errorf("save: stderr = %q, %v; want %q", errOut, err, want)
	}
}

func TestList_PrintsAddressAndTitle(t *testing.T) {
	f := setup(t)
	if _, _, err := run(t, f.repo, "create", "mine:demo", f.input); err != nil {
		t.Fatal(err)
	}
	writeFile(t, f.input, strings.Replace(deck, "Demo", `Two\nlines`, 1))
	if _, _, err := run(t, f.repo, "create", "mine:other", f.input); err != nil {
		t.Fatal(err)
	}
	writeFile(t, f.slidesPath("demo"), "{")

	out, _, err := run(t, f.repo, "list")

	const want = "mine:demo\t(unreadable)\nmine:other\tTwo lines\n"
	if err != nil || out != want {
		t.Errorf("list = %q, %v; want %q", out, err, want)
	}
}

func TestList_PrintsTheFolderNameForAFileWithNoTitle(t *testing.T) {
	f := setup(t)
	if _, _, err := run(t, f.repo, "create", "mine:demo", f.input); err != nil {
		t.Fatal(err)
	}
	// Only a hand edit can drop the title, as create and save refuse that.
	writeFile(t, f.slidesPath("demo"), `{"version":1,"slides":[{"layout":"opening","title":"Hi"}]}`)

	out, _, err := run(t, f.repo, "list")

	const want = "mine:demo\tdemo\n"
	if err != nil || out != want {
		t.Errorf("list = %q, %v; want %q", out, err, want)
	}
}

// png is bytes that pass as a PNG.
const png = "\x89PNG\r\n\x1a\n"

func TestAddImage_PrintsTheNameOfTheCopy(t *testing.T) {
	f := setup(t)
	if _, _, err := run(t, f.repo, "create", "mine:demo", f.input); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, f.slidesPath("demo"))
	// The type is read from the bytes, not the extension.
	writeFile(t, filepath.Join(f.repo, "shot.txt"), png)

	out, _, err := run(t, f.repo, "add-image", "mine:demo", "shot.txt")
	if err != nil {
		t.Fatal(err)
	}

	name := strings.TrimSuffix(out, "\n")
	if _, _, ok := transcript.ParseSavedImageName(name); !ok || out != name+"\n" {
		t.Fatalf("add-image printed %q; want a file name only", out)
	}
	if got := readFile(t, filepath.Join(filepath.Dir(f.slidesPath("demo")), "images", name)); got != png {
		t.Errorf("copy = %q; want the source bytes", got)
	}
	if got := readFile(t, f.slidesPath("demo")); got != before {
		t.Errorf("slides.json changed to %s", got)
	}
}

func TestAddImage_Refusals(t *testing.T) {
	tests := []struct {
		name, address, content, want string
	}{
		{"text file", "mine:demo", "not an image", "only PNG, JPEG, GIF and WebP"},
		{"over 20 MB", "mine:demo", png + strings.Repeat("x", imagestore.MaxBytes), "over 20 MB"},
		{"missing presentation", "mine:other", png, "no presentation mine:other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t)
			if _, _, err := run(t, f.repo, "create", "mine:demo", f.input); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(f.repo, "shot.png"), tt.content)

			_, _, err := run(t, f.repo, "add-image", tt.address, "shot.png")

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v; want %q", err, tt.want)
			}
			copied, err := filepath.Glob(filepath.Join(f.docs, "mine-folder", "*", "images", "*"))
			if err != nil || len(copied) != 0 {
				t.Errorf("copied %q, %v; want nothing", copied, err)
			}
			if _, err := os.Stat(filepath.Dir(f.slidesPath("other"))); !os.IsNotExist(err) {
				t.Errorf("folder of a missing presentation: %v; want none", err)
			}
		})
	}
}

func TestShow_RefusesAMissingPresentation(t *testing.T) {
	f := setup(t)

	_, _, err := run(t, f.repo, "show", "mine:demo")

	if err == nil || !strings.Contains(err.Error(), "no presentation mine:demo") {
		t.Errorf("err = %v; want no presentation", err)
	}
}
