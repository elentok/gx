package agent

import (
	"bytes"
	"context"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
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
}
