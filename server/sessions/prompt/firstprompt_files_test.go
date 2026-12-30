package prompt_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript"
)

type fileChat struct {
	rigs.DesignsFixture
	id, conv string
	// ids are the image and the file, in attach order; block ends the typed text.
	ids   []string
	path  string
	block string
}

// startFileChat starts a chat from a draft with one image and one file.
func startFileChat(t *testing.T, tune func(*server.Config)) fileChat {
	t.Helper()
	opts := []func(*server.Config){servertest.WithEnv(agentfake.ProgramInputEnv + "=1")}
	if tune != nil {
		opts = append(opts, tune)
	}
	f := fileChat{DesignsFixture: rigs.StartDesigns(t, opts...)}
	post := func(path, body string, out any) {
		t.Helper()
		code, res := servertest.WebPostJSON(t, f.Base+"/v1/agents/drafts/"+path, body, f.Ck, "", servertest.JSONPost(f.Base))
		if code != http.StatusOK {
			t.Fatalf("POST %s = %d %s", path, code, res)
		}
		if err := json.Unmarshal([]byte(res), out); err != nil {
			t.Fatalf("POST %s body %s: %v", path, res, err)
		}
	}
	body, err := json.Marshal(ops.ChatDraftCreateRequest{Project: "proj", Brief: "look", Folder: ops.ChatDraftFolderTrunk})
	if err != nil {
		t.Fatal(err)
	}
	var draft ops.ChatDraftResult
	post("create", string(body), &draft)
	if draft.Draft == nil {
		t.Fatalf("create = %+v", draft)
	}
	for query, data := range map[string]string{"": "\x89PNG\r\n\x1a\nimg", "&name=notes.txt": "hello"} {
		var up wire.SessionImageResult
		post("images?id="+draft.Draft.ID+query, data, &up)
		if up.ID == "" {
			t.Fatalf("upload %q = %+v", query, up)
		}
	}
	var started ops.ChatDraftResult
	post("start", `{"id":"`+draft.Draft.ID+`"}`, &started)
	if f.id = started.Started; f.id == "" {
		t.Fatalf("start = %+v", started)
	}
	meta := servertest.ReadMeta(t, f.H, f.id)
	f.conv, _ = meta["conversation_id"].(string)
	for _, key := range []string{"first_images", "first_files"} {
		list, _ := meta[key].([]any)
		if len(list) != 1 {
			t.Fatalf("meta %s = %v, want one id", key, meta[key])
		}
		f.ids = append(f.ids, list[0].(string))
	}
	path, ok := imagestore.FindFile(filepath.Join(f.H.SessionsDir, f.id, imagestore.FilesDir), f.ids[1])
	if !ok {
		t.Fatalf("no file %s in the session's files folder", f.ids[1])
	}
	f.path, f.block = path, transcript.AttachedFilesHeader+"\n"+path
	return f
}

// waitForBlock waits for a submitted prompt that ends in the files block.
func (f fileChat) waitForBlock(t *testing.T) {
	t.Helper()
	quoted := strconv.Quote("\n\n" + f.block)
	want := quoted[1:]
	if !servertest.Poll(10*time.Second, func() bool { return strings.Contains(servertest.Submitted(t, f.conv), want) }) {
		t.Fatalf("submitted = %q, want a prompt ending %q", servertest.Submitted(t, f.conv), want)
	}
}

func (f fileChat) card(t *testing.T) wire.SessionActionable {
	t.Helper()
	got := waitForSession(f.Ctx, t, f.H, f.Evs, f.id, func(s wire.SessionInfo) bool { return s.Actionable.GxRaised }).Actionable
	if !slices.Equal(got.Images, f.ids) {
		t.Errorf("card images = %v, want %v (%+v)", got.Images, f.ids, got)
	}
	return got
}

func (f fileChat) retry(t *testing.T) {
	t.Helper()
	if res, err := f.H.Client.Sessions.RunAction(f.Ctx, f.id); err != nil || res.Refused {
		t.Fatalf("run-action = %+v, %v", res, err)
	}
	f.waitForBlock(t)
}

// Large: the agent could be told paths that are not there, which needs the live server, a real pty and a fake agent.
func TestFirstPromptFiles_TypesTheSessionsPaths(t *testing.T) {
	t.Parallel()
	f := startFileChat(t, nil)
	report(t, f.conv, agentfake.Control{State: "idle"})
	f.waitForBlock(t)
	// Start removed the draft, so this file is the session's own copy.
	if data, err := os.ReadFile(f.path); err != nil || string(data) != "hello" {
		t.Errorf("file = %q, %v", data, err)
	}
}

// Large: a failed first prompt could lose the attachments on Retry, which needs the live server, a real pty and a fake agent.
func TestFirstPromptFiles_FailureCardsKeepTheAttachments(t *testing.T) {
	t.Parallel()
	t.Run("still starting", func(t *testing.T) {
		t.Parallel()
		f := startFileChat(t, func(c *server.Config) { c.FirstPromptStartTimeout = firstPromptStartTimeout })
		if got := f.card(t); got.Blocking != wire.BlockingStarting {
			t.Fatalf("card = %+v, want the still-starting one", got)
		}
		report(t, f.conv, agentfake.Control{State: "idle"})
		waitForSession(f.Ctx, t, f.H, f.Evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
		f.retry(t)
	})
	t.Run("send failed", func(t *testing.T) {
		t.Parallel()
		f := startFileChat(t, func(c *server.Config) { c.PromptGrace = firstPromptGrace })
		// One per Enter of the first send and its nudges: the fake counts them, so
		// a spare one would swallow Retry's.
		for range 1 + deliver.DefaultNudgeCaps.Nudges {
			if err := agentfake.SendProgramControl(f.conv, agentfake.Control{Action: agentfake.ActionSwallowEnter}); err != nil {
				t.Fatal(err)
			}
		}
		report(t, f.conv, agentfake.Control{State: "idle"})
		got := f.card(t)
		if got.Kind != wire.DeliverySendFailed || got.Reason != "agent never started" || got.CopyText != "look" {
			t.Fatalf("card = %+v, want send failed with the clean prompt and the input cleared", got)
		}
		f.retry(t)
	})
}
