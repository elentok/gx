package sessions_test

import (
	"cmp"
	"context"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/closedchat"
	"github.com/elentok/gx/testutil"
)

func TestClosedChats_MarksAChatWhoseProjectIsGone(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	testutil.WriteFile(t, store, "app/project.json", `{"name":"app"}`)
	h := servertest.StartWithStore(t, store)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for id, project := range map[string]string{"kept": "app", "orphaned": "old-site"} {
		if err := conversations.Save(h.ConversationsDir, conversations.Record{
			ID: id, ChatID: id, Harness: "claude", Kind: conversations.KindSession, RecordedAt: at, LastUsedAt: at,
			Closed: &conversations.Closed{PlainChat: true, At: at, Project: project, Name: id},
		}); err != nil {
			t.Fatal(err)
		}
	}

	rows, err := h.Client.Sessions.Closed(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]bool{}
	for _, row := range rows {
		got[row.ID] = row.ProjectGone
	}
	if want := map[string]bool{"kept": false, "orphaned": true}; !maps.Equal(got, want) {
		t.Errorf("project gone = %v, want %v", got, want)
	}
}

func TestClosedChats_RecordsFromBeforeCloseRecords(t *testing.T) {
	t.Parallel()
	repo := testutil.TempDotBareRepoWithWorktrees(t, "feat")
	store := t.TempDir()
	// Only the linked worktree folder, not the repo setting, holds the worktrees.
	testutil.WriteFile(t, store, "app/project.json", `{"name":"app","repo":"`+filepath.Join(repo, ".bare")+`"}`)
	h := servertest.StartWithStore(t, store)
	projects, err := harness.ClaudeProjectsDirIn([]string{"HOME=" + h.Env("HOME"), "CLAUDE_CONFIG_DIR=" + h.Env("CLAUDE_CONFIG_DIR")})
	if err != nil {
		t.Fatal(err)
	}
	codex := cmp.Or(h.Env("CODEX_HOME"), filepath.Join(h.Env("HOME"), ".codex"))
	recorded := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	changed := recorded.Add(time.Hour)
	outside := t.TempDir()

	save := func(r conversations.Record) {
		t.Helper()
		r.Kind, r.RecordedAt = cmp.Or(r.Kind, conversations.KindSession), recorded
		if err := conversations.Save(h.ConversationsDir, r); err != nil {
			t.Fatal(err)
		}
	}
	file := func(path, content string) {
		t.Helper()
		testutil.WriteFile(t, filepath.Dir(path), filepath.Base(path), content)
		if err := os.Chtimes(path, changed, changed); err != nil {
			t.Fatal(err)
		}
	}
	transcript := func(id, content string) { file(filepath.Join(projects, "-repo", id+".jsonl"), content+"\n") }

	const codexID = "11111111-2222-3333-4444-555555555555"
	save(conversations.Record{ID: "titled", Name: "stored", Dir: filepath.Join(repo, "feat")})
	transcript("titled", `{"type":"ai-title","aiTitle":"from the transcript"}`)
	save(conversations.Record{ID: codexID, Name: "stored", Harness: "codex", Dir: filepath.Join(repo, "gone", "deep")})
	file(filepath.Join(codex, "sessions", "2026", "01", "02", "rollout-2026-01-02T03-04-05-"+codexID+".jsonl"),
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"from codex\nmore"}]}}`+"\n")
	save(conversations.Record{ID: "untitled", Name: "stored name", Dir: outside})
	transcript("untitled", `{"type":"user","message":{"content":"/clear"}}`)
	save(conversations.Record{ID: "nofile", Name: "no file", Dir: repo + "-sibling"})
	save(conversations.Record{ID: "rooted", Name: "in the root", Dir: filepath.Join(repo, ".bare")})

	save(conversations.Record{ID: "not-session", Kind: "other"})
	save(conversations.Record{ID: "flowed", Flow: "triage"})
	save(conversations.Record{ID: "designed", Design: true})
	save(conversations.Record{ID: "fixer", Name: "fix-build"})
	for _, id := range []string{"not-session", "flowed", "designed", "fixer"} {
		transcript(id, `{"type":"ai-title","aiTitle":"excluded"}`)
	}

	got, err := h.Client.Sessions.Closed(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}

	row := func(id, dir, title, project, harnessKind string, at time.Time, reason string) closedchat.Chat {
		return closedchat.Chat{
			ID: id, Title: title, Project: project, Harness: harnessKind, State: closedchat.ChatStateRemoved,
			ClosedAt: at, Conversations: []string{id}, Reason: reason, Dir: dir,
		}
	}
	want := []closedchat.Chat{
		row(codexID, filepath.Join(repo, "gone", "deep"), "from codex", "app", "codex", changed, ""),
		row("titled", filepath.Join(repo, "feat"), "from the transcript", "app", "", changed, ""),
		row("untitled", outside, "stored name", "", "", changed, ""),
		row("nofile", repo+"-sibling", "no file", "", "", recorded, closedchat.NoConversationReason),
		row("rooted", filepath.Join(repo, ".bare"), "in the root", "app", "", recorded, closedchat.NoConversationReason),
	}
	for i := range want {
		want[i].ProjectGone = want[i].Project == ""
	}
	for i := range got {
		got[i].ClosedAt = got[i].ClosedAt.UTC()
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("closed =\n%+v\nwant\n%+v", got, want)
	}
}
