package agent

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

func TestAgentsLinkWorktree(t *testing.T) {
	store := t.TempDir()
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature")
	servertest.WriteTicketWith(t, store, "proj", "epic", "01", "t", servertest.TicketOpts{})
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder())
	created, err := h.Client.Sessions.Create(context.Background(), wire.CreateSessionRequest{Project: "proj", Dir: repo, Harness: string(agentfake.HarnessKind)})
	if err != nil || created.Session == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	id := created.Session.ID

	dialed := 0
	run := func(env string, args ...string) error {
		d := Deps{Env: cmdbase.Env{
			Getenv:    func(k string) string { return map[string]string{holder.AgentSessionEnv: env}[k] },
			NewClient: func() (*apiclient.Client, error) { dialed++; return h.Client, nil },
		}}
		c := newAgentsLinkWorktreeCmd(d)
		c.SilenceUsage, c.SilenceErrors = true, true
		c.SetArgs(append(args, "--json"))
		c.SetOut(&bytes.Buffer{})
		c.SetErr(&bytes.Buffer{})
		return c.ExecuteContext(context.Background())
	}
	linked := func() string {
		list, err := h.Client.Sessions.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range list {
			if s.ID == id {
				return s.LinkedWorktree
			}
		}
		t.Fatalf("session %s not listed", id)
		return ""
	}

	if err := run("", wt); err == nil || dialed != 0 || linked() != "" {
		t.Fatalf("no chat: err = %v, dialed %d, linked %q; want an error before any request", err, dialed, linked())
	}
	if err := run(id, wt); err != nil || linked() != wt {
		t.Fatalf("env link: err = %v, linked %q, want %q", err, linked(), wt)
	}
	if err := run(id, "--clear"); err != nil || linked() != "" {
		t.Fatalf("clear: err = %v, linked %q", err, linked())
	}
	if err := run("not-this-one", "--session", id, wt); err != nil || linked() != wt {
		t.Fatalf("--session link: err = %v, linked %q, want %q", err, linked(), wt)
	}
	before := dialed
	for name, args := range map[string][]string{"--clear with a path": {"--clear", wt}, "no arguments": nil} {
		if err := run(id, args...); err == nil || dialed != before {
			t.Errorf("%s: err = %v, dialed %d, want an error and %d", name, err, dialed, before)
		}
	}
}

func TestAgentsResume_RestoresARemovedChat(t *testing.T) {
	store := t.TempDir()
	testutil.WriteFile(t, store, "proj/project.json", `{"name":"proj"}`)
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder())
	conv := agentfake.NewConversationID(t)
	if err := conversations.Save(h.ConversationsDir, conversations.Record{
		ID: conv, Kind: conversations.KindSession, Harness: string(agentfake.HarnessKind),
		Dir: t.TempDir(), ChatID: conv, RecordedAt: time.Now(),
		Closed: &conversations.Closed{PlainChat: true, At: time.Now(), Project: "proj", Name: "chat", Tier: "worker"},
	}); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	err := runAgentsSessionWrite(context.Background(), h.Client, &out, false, (*apiclient.Sessions).Resume, conv)

	if err != nil {
		t.Fatalf("resume of a removed chat = %v, %q; want exit 0", err, out.String())
	}
	list, err := h.Client.Sessions.List(t.Context())
	if err != nil || len(list) != 1 || list[0].Status.State == wire.SessionExited {
		t.Errorf("sessions = %+v, %v; want the restored chat", list, err)
	}
	if err := runAgentsSessionWrite(context.Background(), h.Client, &out, false, (*apiclient.Sessions).Resume, conv); err != nil {
		t.Errorf("second resume = %v, %q; want exit 0", err, out.String())
	}
	if again, err := h.Client.Sessions.List(t.Context()); err != nil || len(again) != 1 || again[0].ID != list[0].ID {
		t.Errorf("sessions = %+v, %v; want the same one", again, err)
	}
}
