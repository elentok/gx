package promptimages_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/sessions/prompt/promptimages"
	"github.com/elentok/gx/server/wire"
)

var png = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x00")

// upload posts data as the web page does, with a file name.
func upload(t *testing.T, f rigs.PromptFixture, name string, data []byte) wire.SessionImageResult {
	t.Helper()
	u := f.Base + "/v1/sessions/images?id=" + url.QueryEscape(f.ID) + "&name=" + url.QueryEscape(name)
	code, body := servertest.WebPostJSON(t, u, string(data), f.Ck, "", map[string]string{"Origin": f.Base})
	var res wire.SessionImageResult
	if err := json.Unmarshal([]byte(body), &res); err != nil || code != http.StatusOK {
		t.Fatalf("upload %q = %d %s (%v)", name, code, body, err)
	}
	return res
}

func savedPath(f rigs.PromptFixture, res wire.SessionImageResult) string {
	return filepath.Join(f.H.SessionsDir, f.ID, "files", res.ID, res.Name)
}

func TestSessionFile_UploadSavesUnderItsName(t *testing.T) {
	t.Parallel()
	f := rigs.StartPromptSession(t, 30*time.Second)
	for name, data := range map[string][]byte{
		"photo.heic": []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"),
		"logo.svg":   []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`),
		"empty.log":  {},
	} {
		res := upload(t, f, name, data)
		if res.Refused || res.Name != name || res.ID == "" {
			t.Fatalf("upload %s = %+v, want it saved", name, res)
		}
		got, err := os.ReadFile(savedPath(f, res))
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("saved %s = %q, %v", name, got, err)
		}
	}
	if res := upload(t, f, "", []byte("text")); res.Refused || res.Name != "file" {
		t.Fatalf("upload with an empty name = %+v, want it saved as file", res)
	}
	if res := upload(t, f, "big.bin", make([]byte, imagestore.MaxBytes+1)); res.Reason != wire.ReasonImageTooLarge {
		t.Fatalf("upload over the limit = %+v, want too large", res)
	}
	res := upload(t, f, "shot.txt", png)
	if _, err := os.Stat(filepath.Join(f.H.SessionsDir, f.ID, "images", res.Name)); res.Refused || err != nil || filepath.Ext(res.Name) != ".png" {
		t.Fatalf("upload of PNG bytes = %+v, %v, want an image", res, err)
	}
}

func TestSessionFile_IsNeverServed(t *testing.T) {
	t.Parallel()
	f := rigs.StartPromptSession(t, 30*time.Second)
	res := upload(t, f, "notes.txt", []byte("secret"))
	if res.Refused {
		t.Fatalf("upload = %+v", res)
	}
	req, err := http.NewRequest(http.MethodGet, f.Base+"/v1/sessions/images?session="+f.ID+"&id="+res.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(f.Ck)
	resp, err := servertest.WebClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("serve a file id = %d, want 404", resp.StatusCode)
	}
}

// No prompt can name a file yet, so the store is called directly.
func TestStore_MarksAndRemovesFilesOfASessionWithNoImages(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	queued := filepath.Join(dir, "files", "0000000a", "a.txt")
	if err := os.MkdirAll(filepath.Dir(queued), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(queued, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := promptimages.New(nil, nil)
	if err := store.MarkImagesSent(dir, []string{"0000000b"}); err != nil {
		t.Fatalf("MarkImagesSent = %v", err)
	}
	if err := store.DeleteImages(dir, []string{"0000000a", "0000000b"}); err != nil {
		t.Fatalf("DeleteImages = %v", err)
	}
	if _, err := os.Stat(queued); !os.IsNotExist(err) {
		t.Fatalf("queued file still there: %v", err)
	}
}

func TestSessionFile_DeleteRemovesOnlyAnUnsentFile(t *testing.T) {
	t.Parallel()
	f := rigs.StartPromptSession(t, 30*time.Second)
	unsent := upload(t, f, "a.txt", []byte("a"))
	sent := upload(t, f, "b.txt", []byte("b"))
	if unsent.Refused || sent.Refused {
		t.Fatalf("uploads = %+v, %+v", unsent, sent)
	}
	// Typing a file's path into a prompt is a later change, so the marker a
	// send leaves is written here.
	marker := filepath.Join(f.H.SessionsDir, f.ID, "images", ".sent-"+sent.ID)
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := f.H.Client.Sessions.RemoveImage(f.Ctx, wire.SessionImageRequest{ID: f.ID, Image: unsent.ID})
	if err != nil || res.Refused || res.Name != "a.txt" {
		t.Fatalf("delete of an unsent file = %+v, %v", res, err)
	}
	if _, err := os.Stat(savedPath(f, unsent)); !os.IsNotExist(err) {
		t.Fatalf("unsent file still there: %v", err)
	}
	res, err = f.H.Client.Sessions.RemoveImage(f.Ctx, wire.SessionImageRequest{ID: f.ID, Image: sent.ID})
	if err != nil || res.Reason != wire.ReasonImageSent {
		t.Fatalf("delete of a sent file = %+v, %v, want image-sent", res, err)
	}
	if _, err := os.Stat(savedPath(f, sent)); err != nil {
		t.Fatalf("sent file is gone: %v", err)
	}
}
