package designs_test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

// webGetRaw is a web GET that returns the status, Content-Type and body.
func (f designsFixture) webGetRaw(t *testing.T, path string) (int, string, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, f.base+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(f.ck)
	resp, err := servertest.WebClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), b
}

func TestWebDesignDraftImages_Serve(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	d := f.seedDraft(t, "proj", "s", "idea")
	cases := []struct {
		name, contentType string
		data              []byte
	}{
		{"png", "image/png", imageBytes("\x89PNG\r\n\x1a\n", 40)},
		{"jpeg", "image/jpeg", imageBytes("\xff\xd8\xff\xe0", 40)},
		{"gif", "image/gif", imageBytes("GIF89a", 40)},
		{"webp", "image/webp", append(append([]byte("RIFF\x00\x00\x00\x00WEBP"), 'V', 'P', '8', ' '), make([]byte, 20)...)},
	}
	for _, c := range cases {
		up := f.uploadDraftImage(t, d.ID, c.data)
		code, ct, body := f.webGetRaw(t, "/v1/designs/drafts/images?id="+url.QueryEscape(d.ID)+"&image="+url.QueryEscape(up.ID))
		if code != http.StatusOK || ct != c.contentType || string(body) != string(c.data) {
			t.Errorf("%s: GET = %d %q (%d bytes), want 200 %q", c.name, code, ct, len(body), c.contentType)
		}
	}

	for name, path := range map[string]string{
		"unknown image": "/v1/designs/drafts/images?id=" + d.ID + "&image=00000000",
		"traversal":     "/v1/designs/drafts/images?id=" + d.ID + "&image=..%2F..%2Fdraft.json",
		"unknown draft": "/v1/designs/drafts/images?id=0123456789abcdef&image=00000000",
		"bad draft id":  "/v1/designs/drafts/images?id=..&image=00000000",
	} {
		if code, _, _ := f.webGetRaw(t, path); code != http.StatusNotFound {
			t.Errorf("%s: GET = %d, want 404", name, code)
		}
	}
}

func TestWebDesignDraftImages_ServeGoneDraft(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	d := f.seedDraft(t, "proj", "s", "idea")
	up := f.uploadDraftImage(t, d.ID, imageBytes("\x89PNG\r\n\x1a\n", 40))
	path := "/v1/designs/drafts/images?id=" + d.ID + "&image=" + up.ID
	f.postDraftDelete(t, d.ID)
	if code, _, _ := f.webGetRaw(t, path); code != http.StatusNotFound {
		t.Errorf("GET after delete = %d, want 404", code)
	}
}

func (f designsFixture) postDraftDelete(t *testing.T, id string) {
	t.Helper()
	code, out := servertest.WebPostJSON(t, f.base+"/v1/designs/drafts/delete", `{"id":"`+id+`"}`, f.ck, "", servertest.JSONPost(f.base))
	if code != http.StatusOK {
		t.Fatalf("delete = %d %s", code, out)
	}
}

// listed is one "id name [size]" per entry of a map's list.
func listed(list []wire.SessionImageResult) string {
	out := make([]string, len(list))
	for i, e := range list {
		out[i] = e.ID + " " + e.Name
		if e.Size != nil {
			out[i] += fmt.Sprintf(" %d", *e.Size)
		}
	}
	return strings.Join(out, ", ")
}

func TestWebDesignMapImages(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "map", "01", "first", servertest.TicketOpts{})
	servertest.WriteTicketWith(t, store, "proj", "plain", "01", "first", servertest.TicketOpts{})
	servertest.WriteTicketWith(t, store, "proj", "bare", "01", "first", servertest.TicketOpts{})
	servertest.WriteTicketWith(t, store, "proj", ".archive/oldfiles", "01", "first", servertest.TicketOpts{})
	for _, epic := range []string{"map", "bare", ".archive/oldfiles"} {
		if err := os.WriteFile(filepath.Join(store, "proj", epic, "ticket.md"), []byte("---\nkind: map\n---\nsecret\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	png := imageBytes("\x89PNG\r\n\x1a\n", 40)
	// "map" has an archived namesake, "old" is archived only.
	for epic, md := range map[string]string{"map": "kind: map", "old": "kind: map", "oldplain": "status: open"} {
		servertest.WriteTicketWith(t, store, "proj", ".archive/"+epic, "01", "first", servertest.TicketOpts{})
		if err := os.WriteFile(filepath.Join(store, "proj", ".archive", epic, "ticket.md"), []byte("---\n"+md+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for path, data := range map[string][]byte{
		"map/images/img-2-bbbbbbbb.png":                         png,
		"map/images/img-1-aaaaaaaa.png":                         png,
		"map/images/notes.txt":                                  []byte("not an image gx wrote"),
		".archive/map/images/img-1-dddddddd.png":                png,
		".archive/old/images/img-1-eeeeeeee.png":                png,
		".archive/oldplain/images/img-1-ffffffff.png":           png,
		"map/.attached-files/11111111/server.log":               []byte("log"),
		"map/.attached-files/22222222/page.html":                []byte("<html></html>"),
		".archive/oldfiles/.attached-files/33333333/design.pdf": []byte("%PDF-1"),
	} {
		file := filepath.Join(store, "proj", path)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f := startDesignsIn(t, store)

	for query, id := range map[string]string{
		"proj:old":                 "eeeeeeee",
		"proj:old&archived=true":   "eeeeeeee",
		"proj:map&archived=true":   "dddddddd",
		"proj:bare&archived=true":  "",
		"proj:plain&archived=true": "",
	} {
		var got []wire.SessionImageResult
		f.webGet(t, "/v1/designs/images?epic="+query, &got)
		if id == "" {
			if len(got) != 0 {
				t.Errorf("list %s = %+v, want empty", query, got)
			}
			continue
		}
		if len(got) != 1 || got[0].ID != id {
			t.Errorf("list %s = %+v, want only %s", query, got, id)
		}
		if code, _, body := f.webGetRaw(t, "/v1/designs/images/read?epic="+query+"&id="+id); code != http.StatusOK || string(body) != string(png) {
			t.Errorf("serve %s = %d, want 200", query, code)
		}
	}

	var list []wire.SessionImageResult
	f.webGet(t, "/v1/designs/images?epic=proj:map", &list)
	if got, want := listed(list), "aaaaaaaa img-1-aaaaaaaa.png, bbbbbbbb img-2-bbbbbbbb.png, 11111111 server.log 3, 22222222 page.html 13"; got != want {
		t.Errorf("list = %s, want %s", got, want)
	}
	var archived []wire.SessionImageResult
	f.webGet(t, "/v1/designs/images?epic=proj:oldfiles", &archived)
	if got, want := listed(archived), "33333333 design.pdf 6"; got != want {
		t.Errorf("list of an archived map with only files = %s, want %s", got, want)
	}
	code, ct, body := f.webGetRaw(t, "/v1/designs/images/read?epic=proj:map&id=aaaaaaaa")
	if code != http.StatusOK || ct != "image/png" || string(body) != string(png) {
		t.Errorf("serve = %d %q, want 200 image/png", code, ct)
	}

	for name, path := range map[string]string{
		// A listed file is never served: only its name and size leave the server.
		"file id":           "/v1/designs/images/read?epic=proj:map&id=22222222",
		"archived file id":  "/v1/designs/images/read?epic=proj:oldfiles&id=33333333",
		"unknown id":        "/v1/designs/images/read?epic=proj:map&id=cccccccc",
		"traversal id":      "/v1/designs/images/read?epic=proj:map&id=..%2Fticket.md",
		"ticket.md":         "/v1/designs/images/read?epic=proj:map&id=ticket.md",
		"non-image file":    "/v1/designs/images/read?epic=proj:map&id=notes.txt",
		"traversal epic":    "/v1/designs/images/read?epic=proj:..%2Fmap&id=aaaaaaaa",
		"no images folder":  "/v1/designs/images/read?epic=proj:bare&id=aaaaaaaa",
		"non-map epic":      "/v1/designs/images/read?epic=proj:plain&id=aaaaaaaa",
		"unknown project":   "/v1/designs/images/read?epic=nope:map&id=aaaaaaaa",
		"unknown epic":      "/v1/designs/images/read?epic=proj:nope&id=aaaaaaaa",
		"malformed address": "/v1/designs/images/read?epic=map&id=aaaaaaaa",
		"archived non-map":  "/v1/designs/images/read?epic=proj:oldplain&id=ffffffff",
		"archived first":    "/v1/designs/images/read?epic=proj:map&id=aaaaaaaa&archived=true",
		"archive dir":       "/v1/designs/images/read?epic=proj:.archive%2Fold&id=eeeeeeee",
		"archived parent":   "/v1/designs/images/read?epic=proj:..&id=eeeeeeee&archived=true",
	} {
		if code, _, _ := f.webGetRaw(t, path); code != http.StatusNotFound {
			t.Errorf("%s: GET = %d, want 404", name, code)
		}
	}

	for _, epic := range []string{"proj:bare", "proj:plain", "nope:map", "proj:..%2Fmap", "proj:oldplain", "proj:.archive%2Fold"} {
		var got []wire.SessionImageResult
		f.webGet(t, "/v1/designs/images?epic="+epic, &got)
		if len(got) != 0 {
			t.Errorf("list %s = %+v, want empty", epic, got)
		}
	}
}
