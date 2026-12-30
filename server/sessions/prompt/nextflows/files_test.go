package nextflows_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/prompttext"
)

// addFiles saves n files in the session's files folder.
func (f fx) addFiles(t *testing.T, n int) (ids, paths []string) {
	t.Helper()
	folder := filepath.Join(f.H.SessionsDir, f.ID, imagestore.FilesDir)
	for i := range n {
		name := "log" + strconv.Itoa(i) + ".txt"
		res, err := imagestore.SaveFile(folder, name, []byte("data"))
		if err != nil || res.Refused {
			t.Fatalf("save file = %+v, %v", res, err)
		}
		ids = append(ids, res.ID)
		paths = append(paths, filepath.Join(folder, res.ID, name))
	}
	return ids, paths
}

func attached(text string, paths ...string) string {
	block := "Attached files:\n" + strings.Join(paths, "\n")
	if text == "" {
		return block
	}
	return text + "\n\n" + block
}

func (f fx) removeAttachment(t *testing.T, id string) wire.SessionImageResult {
	t.Helper()
	res, err := f.H.Client.Sessions.RemoveImage(f.Ctx, wire.SessionImageRequest{ID: f.ID, Image: id})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// Large: only a fake agent on a real pty shows what was pasted and typed.
func TestPromptFiles_TypesThePathsAfterTheText(t *testing.T) {
	t.Parallel()
	f := start(t)
	imageIDs, images := f.Upload(t, 1)
	fileIDs, files := f.addFiles(t, 2)
	spare, _ := f.addFiles(t, 1)

	res := f.webSend(t, wire.SessionPromptRequest{ID: queue.AgentIDPrefix + "x", Text: "look", Images: fileIDs})
	if !res.Refused || res.Reason != wire.ReasonSessionQueue {
		t.Errorf("Queue agent = %+v, want %s", res, wire.ReasonSessionQueue)
	}
	// The text is at the cap, so the block must not count against it.
	text := strings.Repeat("a", prompttext.MaxSessionPromptBytes)
	ids := []string{fileIDs[0], imageIDs[0], fileIDs[1]}
	res, err := f.H.Client.Sessions.Prompt(f.Ctx, wire.SessionPromptRequest{ID: f.ID, Text: text, Images: ids})
	if err != nil || res.Refused {
		t.Fatalf("prompt = %s %s, %v", res.Reason, res.Message, err)
	}
	// A text this long goes in as one paste.
	paste := func(s string) string { return "\x1b[200~" + s + "\x1b[201~" }
	servertest.WaitForSubmitted(t, f.Conv, strconv.Quote(paste(images[0])+paste(" "+attached(text, files...)))+"\n")
	if got := f.removeAttachment(t, fileIDs[1]); got.Reason != wire.ReasonImageSent {
		t.Errorf("delete of a sent file = %+v, want %s", got, wire.ReasonImageSent)
	}
	if got := f.removeAttachment(t, spare[0]); got.Refused {
		t.Errorf("delete of an unsent file = %+v", got)
	}
}

func TestPromptFiles_FilesOnlyIsTheBlockAlone(t *testing.T) {
	t.Parallel()
	f := start(t)
	ids, files := f.addFiles(t, 1)
	if res := f.webSend(t, wire.SessionPromptRequest{ID: f.ID, Images: ids, SendNext: true}); res.Refused {
		t.Fatalf("prompt = %+v", res)
	}
	servertest.WaitForSubmitted(t, f.Conv, strconv.Quote(attached("", files...))+"\n")
}

func TestPromptFiles_NextPromptKeepsCleanTextAndTypesTheBlock(t *testing.T) {
	t.Parallel()
	f := start(t)
	ids, files := f.addFiles(t, 2)
	f.GoWorking(t)
	f.SendNext(t, "first", ids[0])
	if res := f.SendNext(t, "second", ids[1]); res.Refused {
		t.Fatalf("join = %+v", res)
	}
	next := f.StoredNext(t)
	if next["text"] != "first\n\nsecond" {
		t.Errorf("stored text = %q", next["text"])
	}
	entries, _ := next["files"].([]any)
	if len(entries) != 2 {
		t.Fatalf("stored files = %v, want 2", next["files"])
	}
	if got := entries[1].(map[string]any); got["id"] != ids[1] || got["name"] != "log1.txt" || got["size"] != float64(4) {
		t.Errorf("second file = %v", got)
	}
	f.goIdle(t)
	servertest.WaitForSubmitted(t, f.Conv, strconv.Quote(attached("first\n\nsecond", files...))+"\n")
	if sent := f.waitSent(t, 1); sent[0].Text != "first\n\nsecond" {
		t.Errorf("history text = %q", sent[0].Text)
	}
}

func TestPromptFiles_NextPromptJoinLimitAndCancel(t *testing.T) {
	t.Parallel()
	f := start(t)
	images, _ := f.Upload(t, wire.MaxPromptImages)
	ids, files := f.addFiles(t, 1)
	f.GoWorking(t)
	f.SendNext(t, "first", ids[0])
	res := f.SendNext(t, "second", images...)
	if !res.Refused || res.Reason != wire.ReasonImageTooMany || !strings.Contains(res.Message, "files") {
		t.Fatalf("join over the limit = %+v, want %s naming files", res, wire.ReasonImageTooMany)
	}
	if res := f.nextOp(t, "cancel"); res.Refused {
		t.Fatalf("cancel = %+v", res)
	}
	if _, err := os.Stat(files[0]); !os.IsNotExist(err) {
		t.Errorf("file after Cancel: %v, want it gone", err)
	}
}

func TestPromptFiles_ResendTypesTheBlockAgain(t *testing.T) {
	t.Parallel()
	f := start(t)
	ids, files := f.addFiles(t, 1)
	servertest.EditMeta(t, f.H, f.ID, func(meta map[string]any) {
		meta["actionable"] = wire.SessionActionable{Kind: wire.DeliverySendFailed, Reason: "failed", Action: []string{"again"}, CopyText: "again", Images: ids, GxRaised: true}
	})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Actionable.Reason == "failed" })
	if res, err := f.H.Client.Sessions.RunAction(f.Ctx, f.ID); err != nil || res.Refused {
		t.Fatalf("resend = %+v, %v", res, err)
	}
	servertest.WaitForSubmitted(t, f.Conv, strconv.Quote(attached("again", files...))+"\n")
}
