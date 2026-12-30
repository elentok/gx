// Package newfilestest holds the tests of a New Design's files. They live here
// because server/designs is at its test size limit.
package newfilestest

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

const pngMagic = "\x89PNG\r\n\x1a\n"

type fixture struct{ rigs.DesignsFixture }

func start(t *testing.T) fixture {
	t.Helper()
	return fixture{rigs.StartDesigns(t)}
}

func (f fixture) mapPath(slug string) string {
	return filepath.Join(f.H.TicketStore, "proj", slug, "ticket.md")
}

func (f fixture) openNew(t *testing.T, req wire.DesignOpenRequest) (wire.SessionResult, error) {
	t.Helper()
	req.NewDesign, req.Idea, req.Project = true, "an idea", "proj"
	return f.H.Client.Sessions.OpenDesign(f.Ctx, req)
}

func (f fixture) mustOpen(t *testing.T, req wire.DesignOpenRequest) wire.SessionResult {
	t.Helper()
	res, err := f.openNew(t, req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (f fixture) seedDraft(t *testing.T, slug string) *ops.DesignDraft {
	t.Helper()
	d, err := drafts.New(f.H.StateDir).Create("proj", slug, "an idea")
	if err != nil || d == nil {
		t.Fatalf("seed draft = %+v, %v", d, err)
	}
	return d
}

// upload adds data to the draft; a name makes a non-image a file.
func (f fixture) upload(t *testing.T, draft, name, data string) wire.SessionImageResult {
	t.Helper()
	h := map[string]string{"Origin": f.Base, "Content-Type": "application/octet-stream"}
	query := url.Values{"id": {draft}, "name": {name}}.Encode()
	code, out := servertest.WebPostJSON(t, f.Base+"/v1/designs/drafts/images?"+query, data, f.Ck, "", h)
	var res wire.SessionImageResult
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != http.StatusOK || res.Refused {
		t.Fatalf("upload = %d %s", code, out)
	}
	return res
}

func (f fixture) draftFilePath(draft, file, name string) string {
	dir := filepath.Dir(drafts.New(f.H.StateDir).ImagesDir(draft))
	return filepath.Join(dir, imagestore.FilesDir, file, name)
}

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeSources(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestNewDesignFiles_StartKeepsADraftFileOutOfGit(t *testing.T) {
	t.Parallel()
	store := testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	f := fixture{rigs.StartDesignsIn(t, store)}
	if err := os.WriteFile(filepath.Join(store, ".gitignore"), []byte("*.log"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Two Starts, so the second finds the line already there.
	slugs := []string{"fresh-idea", "second-idea"}
	for _, slug := range slugs {
		d := f.seedDraft(t, slug)
		file := f.upload(t, d.ID, "notes.txt", "hello")
		img := f.upload(t, d.ID, "", pngMagic+"body")
		if res := f.mustOpen(t, wire.DesignOpenRequest{Epic: slug, DraftID: d.ID}); res.Refused {
			t.Fatalf("open = %+v", res)
		}
		epic := filepath.Dir(f.mapPath(slug))
		copied := filepath.Join(epic, ".attached-files", file.ID, "notes.txt")
		want := "an idea\n\nImages:\n" + filepath.Join(epic, "images", img.Name) + "\n\nFiles:\n" + copied + "\n"
		if raw := readText(t, f.mapPath(slug)); !strings.Contains(raw, want) {
			t.Errorf("map lacks %q:\n%s", want, raw)
		}
		if got := readText(t, copied); got != "hello" {
			t.Errorf("copy = %q, want hello", got)
		}
		if _, err := drafts.New(f.H.StateDir).Get(d.ID); !errors.Is(err, drafts.ErrNotFound) {
			t.Errorf("draft after start: err = %v, want ErrNotFound", err)
		}
	}
	if got := readText(t, filepath.Join(store, ".gitignore")); got != "*.log\n.attached-files/\n" {
		t.Errorf(".gitignore = %q", got)
	}
	listed := testutil.GitOutput(t, store, "status", "--porcelain", "--untracked-files=all")
	for _, slug := range slugs {
		if !strings.Contains(listed, "proj/"+slug+"/ticket.md") || strings.Contains(listed, "notes.txt") {
			t.Errorf("git status for %s:\n%s", slug, listed)
		}
	}
}

func TestNewDesignFiles_UnwritableGitignoreLeavesNoMap(t *testing.T) {
	t.Parallel()
	f := start(t)
	d := f.seedDraft(t, "fresh-idea")
	file := f.upload(t, d.ID, "notes.txt", "hello")
	if err := os.Mkdir(filepath.Join(f.H.TicketStore, ".gitignore"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := f.openNew(t, wire.DesignOpenRequest{Epic: "fresh-idea", DraftID: d.ID}); err == nil {
		t.Fatal("open succeeded, want a failed .gitignore write")
	}
	if _, err := os.Stat(filepath.Dir(f.mapPath("fresh-idea"))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("map folder left: %v", err)
	}
	if got, err := drafts.New(f.H.StateDir).Get(d.ID); err != nil || len(got.Files) != 1 || got.Files[0].ID != file.ID {
		t.Errorf("draft = %+v, %v", got, err)
	}
	if _, err := os.Stat(f.draftFilePath(d.ID, file.ID, "notes.txt")); err != nil {
		t.Errorf("draft file: %v", err)
	}
}

func TestNewDesignFiles_ImagePathsSortByBytes(t *testing.T) {
	t.Parallel()
	f := start(t)
	src := writeSources(t, map[string]string{
		"x.png": "plain text", "other/x.png": "more text", "shot.dat": pngMagic,
		"a.png": pngMagic, "other/a.png": pngMagic,
	})
	path := func(name string) string { return filepath.Join(src, name) }

	res := f.mustOpen(t, wire.DesignOpenRequest{Epic: "refused", ImagePaths: []string{path("a.png"), path("other/a.png")}})
	if !res.Refused || res.Reason != wire.ReasonSessionBadRequest || !strings.Contains(res.Message, path("other/a.png")) {
		t.Errorf("two images with one name: open = %+v, want a refusal", res)
	}

	if res := f.mustOpen(t, wire.DesignOpenRequest{Epic: "fresh-idea", ImagePaths: []string{path("x.png"), path("other/x.png"), path("shot.dat")}}); res.Refused {
		t.Fatalf("open = %+v", res)
	}
	epic := filepath.Dir(f.mapPath("fresh-idea"))
	raw := readText(t, f.mapPath("fresh-idea"))
	_, after, _ := strings.Cut(raw, "Images:\n"+filepath.Join(epic, "images", "shot.dat")+"\n\nFiles:\n")
	lines := strings.Fields(after)
	if len(lines) != 2 || lines[0] == lines[1] {
		t.Fatalf("Files: lines = %q, want two paths:\n%s", lines, raw)
	}
	for i, want := range []string{"plain text", "more text"} {
		if !strings.HasPrefix(lines[i], filepath.Join(epic, ".attached-files")+string(filepath.Separator)) || filepath.Base(lines[i]) != "x.png" {
			t.Errorf("path %d = %s", i, lines[i])
		}
		if got := readText(t, lines[i]); got != want {
			t.Errorf("copy %d = %q, want %q", i, got, want)
		}
	}
}

func TestNewDesignFiles_RemovingADraftRemovesItsFiles(t *testing.T) {
	t.Parallel()
	f := start(t)
	d := f.seedDraft(t, "fresh-idea")
	file := f.upload(t, d.ID, "notes.txt", "hello")
	path := f.draftFilePath(d.ID, file.ID, "notes.txt")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("saved file: %v", err)
	}
	code, out := servertest.WebPostJSON(t, f.Base+"/v1/designs/drafts/delete", `{"id":"`+d.ID+`"}`, f.Ck, "", servertest.JSONPost(f.Base))
	if code != http.StatusOK || servertest.ReasonOf(t, out) != "" {
		t.Fatalf("delete = %d %s", code, out)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("draft file left: %v", err)
	}
}
