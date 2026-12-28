package sessions_test

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/klauspost/compress/zstd"
)

// pastedPNG is the image the Person pasted, as its conversation file holds it.
const pastedPNG = "\x89PNG\r\n\x1a\nthe pasted image"

// claudePasted is a Claude prompt with one image whose gx copy is at source.
func claudePasted(data, source string) []string {
	return []string{
		`{"type":"user","uuid":"u1","promptId":"p1","timestamp":"2026-01-01T10:00:00Z","message":{"content":[{"type":"text","text":"look"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + base64.StdEncoding.EncodeToString([]byte(data)) + `"}}]}}`,
		`{"type":"user","isMeta":true,"promptId":"p1","message":{"content":[{"type":"text","text":"[Image: source: ` + source + `]"}]}}`,
	}
}

// codexPasted is the same prompt in a Codex rollout.
func codexPasted(data, source string) []string {
	return []string{
		`{"timestamp":"2026-01-01T10:00:00Z","ordinal":0,"type":"session_meta","payload":{"cli_version":"0.166.0"}}`,
		`{"timestamp":"2026-01-01T10:00:01Z","ordinal":1,"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<image name=[Image #1] path=\"` + source + `\">"},{"type":"input_image","image_url":"data:image/png;base64,` + base64.StdEncoding.EncodeToString([]byte(data)) + `"},{"type":"input_text","text":"</image>"},{"type":"input_text","text":"look"}]}}`,
	}
}

func (r chatRig) get(t *testing.T, path string) (*http.Response, []byte) {
	t.Helper()
	res, err := r.h.RawGet(r.ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, body
}

func (r chatRig) image(t *testing.T, owner, id string) (*http.Response, []byte) {
	t.Helper()
	return r.get(t, "/v1/sessions/images?session="+url.QueryEscape(owner)+"&id="+url.QueryEscape(id))
}

func (r chatRig) read(t *testing.T, id string) wire.SessionChatResponse {
	t.Helper()
	res, body := r.get(t, "/v1/sessions/chat?session="+url.QueryEscape(id))
	var got wire.SessionChatResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("chat read = %d %q: %v", res.StatusCode, body, err)
	}
	return got
}

// onlyImage is the one image of the one message that has any.
func onlyImage(t *testing.T, res wire.SessionChatResponse) wire.SessionChatImage {
	t.Helper()
	var images []wire.SessionChatImage
	for _, m := range res.Messages {
		images = append(images, m.Images...)
	}
	if len(images) != 1 {
		t.Fatalf("messages = %+v, want one image", res.Messages)
	}
	return images[0]
}

func (r chatRig) wantPNG(t *testing.T, owner, id string) {
	t.Helper()
	res, body := r.image(t, owner, id)
	if res.StatusCode != http.StatusOK || string(body) != pastedPNG || res.Header.Get("Content-Type") != "image/png" {
		t.Errorf("image %s of %s = %d %q %q, want the pasted PNG", id, owner, res.StatusCode, res.Header.Get("Content-Type"), body)
	}
}

func (r chatRig) wantNoImage(t *testing.T, owner, id string) {
	t.Helper()
	if res, body := r.image(t, owner, id); res.StatusCode != http.StatusNotFound {
		t.Errorf("image %s of %s = %d %q, want not found", id, owner, res.StatusCode, body)
	}
}

func TestRestoredAfterRemove_ServesImagesFromTheConversation(t *testing.T) {
	t.Parallel()
	const codexConv = "01900000-0000-7000-8000-000000000011"
	for name, write := range map[string]func(*testing.T, chatRig, string, string) string{
		"claude": func(t *testing.T, r chatRig, id, conv string) string {
			editMeta(t, r.h, id, map[string]any{"harness": "claude"})
			r.claudeFile(t, conv, claudePasted(pastedPNG, "/gone/img-1-aa11aa11.png")...)
			return conv
		},
		"codex": func(t *testing.T, r chatRig, id, _ string) string {
			editMeta(t, r.h, id, map[string]any{"harness": "codex", "conversation_id": codexConv})
			writeLines(t, filepath.Join(r.codexHome(), "sessions", "2026", "01", "02", "rollout-2026-01-02T03-04-05-"+codexConv+".jsonl"),
				[]byte(strings.Join(codexPasted(pastedPNG, "/gone/img-1-aa11aa11.png"), "\n")+"\n"))
			return codexConv
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, id, first := newChatRig(t, name)
			r.stop(t, id)
			conv := write(t, r, id, first)

			if got := onlyImage(t, r.read(t, id)); !got.Placeholder {
				t.Fatalf("without the mark: image = %+v, want the placeholder", got)
			}
			editMeta(t, r.h, id, map[string]any{"restored_after_remove": true})
			image := onlyImage(t, r.read(t, id))
			if image.Placeholder || image.ID == "" {
				t.Fatalf("with the mark: image = %+v, want one to fetch", image)
			}
			r.wantPNG(t, id, image.ID)
			r.wantNoImage(t, id, image.ID+"9")
			r.wantNoImage(t, id, strings.Replace(image.ID, conv, agentfake.NewConversationID(t), 1))

			editMeta(t, r.h, id, map[string]any{"restored_after_remove": false})
			r.wantNoImage(t, id, image.ID)
		})
	}
}

func TestClosedTranscript_RemovedChatServesItsImages(t *testing.T) {
	t.Parallel()
	r, id, conv := newChatRig(t, "removed")
	copyPath := filepath.Join(r.h.SessionsDir, id, "images", "img-1-aa11aa11.png")
	writeLines(t, copyPath, []byte(pastedPNG))
	r.claudeFile(t, conv, claudePasted(pastedPNG, copyPath)...)
	r.stop(t, id)

	// The gx copy wins while it exists, and one owner serves it too.
	saved := onlyImage(t, r.transcript(t, conv))
	if saved.ID != "aa11aa11" {
		t.Fatalf("stopped: image = %+v, want the gx copy", saved)
	}
	r.wantPNG(t, conv, saved.ID)

	removeChat(r.ctx, t, r.h, id, false)
	image := onlyImage(t, r.transcript(t, conv))
	if image.Placeholder || image.ID == saved.ID {
		t.Fatalf("removed: image = %+v, want one from the conversation", image)
	}
	r.wantPNG(t, conv, image.ID)
	r.wantNoImage(t, conv, saved.ID)
	r.wantNoImage(t, "no-such-chat", image.ID)
	r.wantNoImage(t, conv, strings.Replace(image.ID, conv, agentfake.NewConversationID(t), 1))
}

func TestClosedTranscript_CompressedCodexImages(t *testing.T) {
	t.Parallel()
	const conv = "01900000-0000-7000-8000-000000000012"
	r, id, _ := newChatRig(t, "packed images")
	r.stop(t, id)
	editMeta(t, r.h, id, map[string]any{"harness": "codex", "conversation_id": conv})
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	// The conversation file is not gx's upload, so only an image type is served.
	lines := append(codexPasted(pastedPNG, "/gone/img-1-aa11aa11.png"),
		strings.Replace(codexPasted("<html>", "/gone/img-2-bb22bb22.png")[1], `"ordinal":1`, `"ordinal":2`, 1))
	writeLines(t, filepath.Join(r.codexHome(), "sessions", "2026", "01", "02", "rollout-2026-01-02T03-04-05-"+conv+".jsonl.zst"),
		enc.EncodeAll([]byte(strings.Join(lines, "\n")+"\n"), nil))

	var images []wire.SessionChatImage
	for _, m := range r.transcript(t, conv).Messages {
		images = append(images, m.Images...)
	}
	if len(images) != 2 {
		t.Fatalf("images = %+v, want 2", images)
	}
	r.wantPNG(t, conv, images[0].ID)
	r.wantNoImage(t, conv, images[1].ID)
}
