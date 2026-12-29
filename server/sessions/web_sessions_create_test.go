package sessions_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

func (f designsFixture) webCreate(t *testing.T, body string) (int, wire.SessionResult) {
	t.Helper()
	code, out := servertest.WebPostJSON(t, f.base+"/v1/sessions/create", body, f.ck, "", servertest.JSONPost(f.base))
	var res wire.SessionResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("body %q: %v", out, err)
	}
	return code, res
}

func (f designsFixture) projectRoot(t *testing.T) string {
	t.Helper()
	list, err := f.h.Client.Reads.ProjectWorktrees(f.ctx)
	if err != nil || len(list) == 0 || list[0].Project != "proj" {
		t.Fatalf("worktrees = %+v, %v", list, err)
	}
	return list[0].Root
}

func sameDir(t *testing.T, a, b string) bool {
	t.Helper()
	ra, _ := filepath.EvalSymlinks(a)
	rb, _ := filepath.EvalSymlinks(b)
	return ra == rb
}

func TestWebSessionCreate_StartsASessionInTheProjectRoot(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	root := f.projectRoot(t)
	body, _ := json.Marshal(sessions.WebCreateSessionRequest{Project: "proj", Dir: root, Name: "chat", Prompt: "hello"})
	code, res := f.webCreate(t, string(body))
	if code != http.StatusOK || res.Refused || res.Session == nil {
		t.Fatalf("create = %d %+v", code, res)
	}
	if !sameDir(t, res.Session.Dir, root) || res.Session.Name != "chat" || res.Session.Harness != string(agentfake.HarnessKind) {
		t.Errorf("session = %+v, want dir %s, name chat, the chat harness", res.Session, root)
	}
	if code, res = f.webCreate(t, `{"project":"proj","dir":"`+root+`","prompt":"/clear"}`); code != http.StatusOK || res.Refused || res.Session == nil {
		t.Errorf("slash prompt create = %d %+v, want accepted", code, res)
	}
}

func TestWebSessionCreate_Refusals(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	root := f.projectRoot(t)
	for name, tc := range map[string]struct{ body, want string }{
		"ticket":          {`{"project":"proj","dir":"` + root + `","ticket":"proj:map"}`, wire.ReasonSessionBadRequest},
		"made worktree":   {`{"project":"proj","dir":"` + root + `","made_worktree":true}`, wire.ReasonSessionBadRequest},
		"not json":        {`nope`, wire.ReasonSessionBadRequest},
		"bang prompt":     {`{"project":"proj","dir":"` + root + `","prompt":" !ls"}`, wire.ReasonPromptPrefixNotAllowed},
		"long prompt":     {`{"project":"proj","dir":"` + root + `","prompt":"` + strings.Repeat("a", 32*1024+1) + `"}`, wire.ReasonPromptTextTooLong},
		"unknown project": {`{"project":"nope","dir":"` + root + `"}`, wire.ReasonSessionBadRequest},
		"foreign dir":     {`{"project":"proj","dir":"` + t.TempDir() + `"}`, wire.ReasonSessionBadRequest},
		"bad worktree":    {`{"project":"proj","worktree":"../escape"}`, wire.ReasonSessionBadRequest},
	} {
		code, res := f.webCreate(t, tc.body)
		if code != http.StatusOK || !res.Refused || res.Reason != tc.want {
			t.Errorf("%s: create = %d %+v, want refusal %q", name, code, res, tc.want)
		}
	}
	if live := f.live(t); len(live) != 0 {
		t.Errorf("refusals started %d sessions", len(live))
	}
}

func TestWebSessionCreate_NewWorktreeRunsTheSessionThere(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	code, res := f.webCreate(t, `{"project":"proj","worktree":"fresh"}`)
	if code != http.StatusOK || res.Refused || res.Session == nil {
		t.Fatalf("create = %d %+v", code, res)
	}
	if filepath.Base(res.Session.Dir) != "fresh" || sameDir(t, res.Session.Dir, f.projectRoot(t)) || res.Session.Name != "fresh" {
		t.Errorf("session = %+v, want a worktree dir named fresh", res.Session)
	}
	list, err := f.h.Client.Reads.ProjectWorktrees(f.ctx)
	if err != nil || len(list) == 0 || !strings.Contains(strings.Join(list[0].Worktrees, "\n"), "fresh") {
		t.Errorf("worktrees = %+v, %v; want fresh listed", list, err)
	}
}

// workspaceMembers is the member count of each workspace by name.
func (f designsFixture) workspaceMembers(t *testing.T) map[string]int {
	t.Helper()
	l, err := f.h.Client.Reads.Workspaces(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, w := range l.Workspaces {
		out[w.Name] = w.Members
	}
	return out
}

func TestWebSessionCreate_WorkspaceNameDecidesWhereTheChatLands(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	root := f.projectRoot(t)
	if _, err := f.h.Client.Admin.CreateWorkspace(f.ctx, "Bugs"); err != nil {
		t.Fatal(err)
	}
	create := func(workspace string) {
		t.Helper()
		body, _ := json.Marshal(sessions.WebCreateSessionRequest{Project: "proj", Dir: root, Workspace: workspace})
		if code, res := f.webCreate(t, string(body)); code != http.StatusOK || res.Refused || res.Session == nil {
			t.Fatalf("create %q = %d %+v", workspace, code, res)
		}
	}
	create("Bugs")
	create("")
	create("No such workspace")
	got := f.workspaceMembers(t)
	if got["Bugs"] != 1 {
		t.Errorf("Bugs members = %d, want 1 (members %v)", got["Bugs"], got)
	}
}

func TestSessionCreate_CliRoute(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	if _, err := f.h.Client.Admin.CreateWorkspace(f.ctx, "Bugs"); err != nil {
		t.Fatal(err)
	}
	for _, prompt := range []string{"", "/x"} {
		res, err := f.h.Client.Sessions.Create(f.ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Prompt: prompt})
		if err != nil || res.Refused || res.Session == nil {
			t.Fatalf("create prompt %q = %+v, %v; want accepted", prompt, res, err)
		}
	}
	if got := f.workspaceMembers(t); got["Bugs"] != 0 {
		t.Errorf("Bugs members = %d, want 0 (members %v)", got["Bugs"], got)
	}
}

func TestWebSessionCreate_ModelAndEffort(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	body, _ := json.Marshal(sessions.WebCreateSessionRequest{Project: "proj", Dir: f.projectRoot(t), Tier: agent.TierLight, Model: "opus", Effort: "high"})
	code, res := f.webCreate(t, string(body))
	if code != http.StatusOK || res.Refused || res.Session == nil {
		t.Fatalf("create = %d %+v", code, res)
	}
	meta := readMeta(t, f.h, res.Session.ID)
	if meta["model"] != "opus" || meta["effort"] != "high" || meta["tier"] != string(agent.TierLight) {
		t.Errorf("meta model %v effort %v tier %v, want opus high light", meta["model"], meta["effort"], meta["tier"])
	}
}

func TestWebSessionCreate_EffortWithoutModelRefused(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	code, res := f.webCreate(t, `{"project":"proj","dir":"`+f.projectRoot(t)+`","effort":"high"}`)
	if code != http.StatusOK || !res.Refused || res.Reason != wire.ReasonSessionBadRequest || len(f.live(t)) != 0 {
		t.Errorf("create = %d %+v, want a bad-request refusal and no session", code, res)
	}
}
