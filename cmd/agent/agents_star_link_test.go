package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript"
	"github.com/spf13/cobra"
)

func TestAgentsStarLink(t *testing.T) {
	t.Parallel()
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder(), servertest.WithChatHarness(string(agentfake.HarnessKind)))
	ctx := context.Background()
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	id := res.Session.ID
	read := func() []chatlink.Link {
		t.Helper()
		var out bytes.Buffer
		if err := runAgentsChat(ctx, h.Client, &out, true, false, "", id); err != nil {
			t.Fatal(err)
		}
		var chat wire.SessionChatResponse
		if err := json.Unmarshal(out.Bytes(), &chat); err != nil {
			t.Fatalf("chat output %q: %v", out.String(), err)
		}
		return chat.Links
	}
	chat, err := h.Client.Sessions.Chat(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(h.Env("CLAUDE_CONFIG_DIR"), "projects", transcript.Slugify(res.Session.Dir), chat.ConversationID+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","uuid":"p","message":{"content":"[a](https://a.dev) https://b.dev https://c.dev"}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	client := func() (*apiclient.Client, error) { return h.Client, nil }
	run := func(newCmd func(Deps) *cobra.Command, url string) wire.SessionResult {
		t.Helper()
		c := newCmd(Deps{Env: cmdbase.Env{NewClient: client}})
		c.SilenceUsage, c.SilenceErrors = true, true
		c.SetArgs([]string{id, url, "--json"})
		var out bytes.Buffer
		c.SetOut(&out)
		c.SetErr(&bytes.Buffer{})
		err := c.ExecuteContext(ctx)
		var got wire.SessionResult
		if jsonErr := json.Unmarshal(out.Bytes(), &got); jsonErr != nil {
			t.Fatalf("%s %s = %q, %v", c.Name(), url, out.String(), err)
		}
		if got.Refused != (err != nil) {
			t.Fatalf("%s %s = %q, %v; want an error only on a refusal", c.Name(), url, out.String(), err)
		}
		return got
	}
	a := chatlink.Link{URL: "https://a.dev", Label: "a"}
	b := chatlink.Link{URL: "https://b.dev"}
	c := chatlink.Link{URL: "https://c.dev"}
	starred := func(l chatlink.Link) chatlink.Link { l.Starred = true; return l }
	check := func(step string, want ...chatlink.Link) {
		t.Helper()
		if got := read(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: links = %+v, want %+v", step, got, want)
		}
	}

	listed := read()
	if len(listed) != 3 {
		t.Fatalf("links = %+v, want 3", listed)
	}
	run(newAgentsStarLinkCmd, a.URL)
	run(newAgentsStarLinkCmd, c.URL)
	check("newest star first", starred(c), starred(a), b)
	run(newAgentsStarLinkCmd, a.URL)
	check("a second star keeps the order", starred(c), starred(a), b)
	if got := run(newAgentsStarLinkCmd, "https://nope.dev"); got.Reason != wire.ReasonSessionNoLink {
		t.Errorf("unlisted star = %+v, want %s", got, wire.ReasonSessionNoLink)
	}
	if got := run(newAgentsUnstarLinkCmd, b.URL); got.Refused {
		t.Errorf("unstar with no star = %+v", got)
	}
	check("after the refusal and the no-op", starred(c), starred(a), b)
	run(newAgentsUnstarLinkCmd, c.URL)
	run(newAgentsUnstarLinkCmd, a.URL)
	check("unstarred", listed...)

	linked, err := h.Client.Sessions.Link(ctx, wire.LinkSessionRequest{ID: id, Ticket: "auth/03"})
	if err != nil || linked.Refused {
		t.Fatalf("link = %+v, %v", linked, err)
	}
	for _, cmd := range []func(Deps) *cobra.Command{newAgentsStarLinkCmd, newAgentsUnstarLinkCmd} {
		if got := run(cmd, a.URL); got.Reason != wire.ReasonSessionNotPlain {
			t.Errorf("ticket session = %+v, want %s", got, wire.ReasonSessionNotPlain)
		}
	}
}
