package progress_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/elentok/gx/server/servertest/rigs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/agent"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/sessions/progress"
	"github.com/elentok/gx/server/wire"
	wireprogress "github.com/elentok/gx/server/wire/progress"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/spf13/cobra"
)

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	os.Exit(m.Run())
}

// item is "name:state" or "name:state:detail".
func items(specs ...string) []wireprogress.ProgressItem {
	var out []wireprogress.ProgressItem
	for _, spec := range specs {
		parts := strings.SplitN(spec+"::", ":", 3)
		out = append(out, wireprogress.ProgressItem{
			Name: parts[0], State: wireprogress.ProgressState(parts[1]), Detail: strings.TrimRight(parts[2], ":"),
		})
	}
	return out
}

type rule func(wireprogress.ProgressList) wireprogress.ProgressList

func advance(step, detail string) rule {
	return func(l wireprogress.ProgressList) wireprogress.ProgressList {
		l, _ = progress.Advance(l, step, detail)
		return l
	}
}

func skip(step string) rule {
	return func(l wireprogress.ProgressList) wireprogress.ProgressList {
		l, _ = progress.Skip(l, step)
		return l
	}
}

func stop(reason string) rule {
	return func(l wireprogress.ProgressList) wireprogress.ProgressList { return progress.Stop(l, reason) }
}

func TestListRules(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		from     []wireprogress.ProgressItem
		apply    rule
		want     []wireprogress.ProgressItem
		finished bool // what want expects; every list starts finished
	}{
		"first step":       {items("a:todo", "b:todo"), advance("a", ""), items("a:current", "b:todo"), false},
		"with a detail":    {items("a:todo"), advance("a", "2 of 3"), items("a:current:2 of 3"), false},
		"detail is reset":  {items("a:current:old"), advance("a", ""), items("a:current"), false},
		"skipped forward":  {items("a:current:old", "b:todo", "c:todo"), advance("c", ""), items("a:done", "b:done", "c:current"), false},
		"skipped stays":    {items("a:skipped", "b:todo"), advance("b", ""), items("a:skipped", "b:current"), false},
		"back to earlier":  {items("a:done", "b:skipped", "c:current:x"), advance("a", ""), items("a:current", "b:todo", "c:todo"), false},
		"onto a done step": {items("a:done", "b:done", "c:todo"), advance("b", ""), items("a:done", "b:current", "c:todo"), false},
		"onto a skipped":   {items("a:todo", "b:skipped"), advance("b", ""), items("a:done", "b:current"), false},
		"clears a stop":    {items("a:stopped:why", "b:todo"), advance("b", ""), items("a:done", "b:current"), false},

		"skip drops a detail": {items("a:current:x", "b:todo"), skip("a"), items("a:skipped", "b:todo"), true},
		"skip the stop":       {items("a:done", "b:stopped:why"), skip("b"), items("a:done", "b:skipped"), true},

		"stop the current":   {items("a:todo", "b:current:x"), stop("why"), items("a:todo", "b:stopped:why"), true},
		"stop a first to do": {items("a:done", "b:todo", "c:todo"), stop("why"), items("a:done", "b:stopped:why", "c:todo"), true},
		"stop with no to do": {items("a:done", "b:skipped"), stop("why"), items("a:done", "b:stopped:why"), true},
		"stop again":         {items("a:todo", "b:stopped:old"), stop("new"), items("a:todo", "b:stopped:new"), true},

		"finish": {items("a:done", "b:skipped", "c:current:x", "d:stopped:why", "e:todo"), progress.Finish,
			items("a:done", "b:skipped", "c:done", "d:done", "e:done"), true},
	} {
		got := tc.apply(wireprogress.ProgressList{Steps: tc.from, Finished: true, ConversationID: "conv"})
		if !slices.Equal(got.Steps, tc.want) || got.Finished != tc.finished || got.ConversationID != "conv" {
			t.Errorf("%s: got %+v; want %+v, finished %v, same conversation", name, got, tc.want, tc.finished)
		}
	}
	if got := progress.Finish(wireprogress.ProgressList{Steps: items("a:todo")}); !got.Finished {
		t.Errorf("Finish = %+v, want finished", got)
	}
	list := wireprogress.ProgressList{Steps: items("a:todo")}
	if _, ok := progress.Advance(list, "A", ""); ok {
		t.Error("Advance(A) on step a = ok, want names to match exactly")
	}
	if _, ok := progress.Skip(list, "A"); ok {
		t.Error("Skip(A) on step a = ok, want names to match exactly")
	}
}

// cliRoot runs `gx <root> ...` inside gx session id and returns its output.
func cliRoot(newRoot func(agent.Deps) *cobra.Command, client func() (*apiclient.Client, error), id string, env map[string]string, args ...string) (string, error) {
	cmd := newRoot(agent.Deps{Env: cmdbase.Env{
		NewClient: client,
		Getenv: func(k string) string {
			if k == holder.AgentSessionEnv {
				return id
			}
			return env[k]
		},
	}})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

// cli runs `gx agent progress` inside gx session id and returns its output.
func cli(client func() (*apiclient.Client, error), id string, env map[string]string, args ...string) (string, error) {
	return cliRoot(agent.New, client, id, env, append([]string{"progress"}, args...)...)
}

type chat struct {
	h    *servertest.Harness
	ctx  context.Context
	evs  <-chan wire.Event
	id   string
	conv string
}

func newChat(t *testing.T) chat {
	t.Helper()
	h, ctx, evs, id, conv := servertest.StartFakeSession(t)
	return chat{h, ctx, evs, id, conv}
}

func (c chat) client() (*apiclient.Client, error) { return c.h.Client, nil }

func (c chat) run(t *testing.T, args ...string) {
	t.Helper()
	if out, err := cli(c.client, c.id, nil, args...); err != nil {
		t.Fatalf("progress %q = %v, %s", args, err, out)
	}
}

// list is the saved list as the session info carries it; nil when there is none.
func (c chat) list(t *testing.T, id string) *wireprogress.ProgressList {
	t.Helper()
	all, err := c.h.Client.Sessions.List(c.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range all {
		if s.ID == id {
			return s.Progress
		}
	}
	t.Fatalf("no session %s in %+v", id, all)
	return nil
}

func (c chat) wantSteps(t *testing.T, want ...string) {
	t.Helper()
	got := c.list(t, c.id)
	if got == nil || !slices.Equal(got.Steps, items(want...)) {
		t.Errorf("list = %+v, want steps %q", got, want)
	}
}

func TestProgress_StartAndStep(t *testing.T) {
	t.Parallel()
	c := newChat(t)

	out, err := cli(c.client, c.id, map[string]string{"CLAUDE_CODE_SESSION_ID": "conv-1"}, "start", "Read", "Build", "Check")
	if err != nil || strings.TrimSpace(out) != c.id {
		t.Fatalf("start = %q, %v; want the session id", out, err)
	}
	servertest.WaitForSession(c.ctx, t, c.h, c.evs, c.id, func(s wire.SessionInfo) bool { return s.Progress != nil })
	c.wantSteps(t, "Read:todo", "Build:todo", "Check:todo")

	c.run(t, "step", "Build", "--detail", "the server")
	c.wantSteps(t, "Read:done", "Build:current:the server", "Check:todo")
	if got := c.list(t, c.id).ConversationID; got != "conv-1" {
		t.Errorf("conversation after step = %q, want the declaring conv-1", got)
	}

	_, err = cli(c.client, c.id, nil, "step", "build")
	if err == nil || !strings.Contains(err.Error(), `"Read", "Build", "Check"`) {
		t.Errorf("step build = %v, want a refusal listing the step names", err)
	}
	_, err = cli(c.client, c.id, nil, "start", "Other")
	if err == nil || !strings.Contains(err.Error(), `"Read", "Build", "Check"`) {
		t.Errorf("start over a running list = %v, want a refusal naming its steps", err)
	}
	c.wantSteps(t, "Read:done", "Build:current:the server", "Check:todo")

	c.run(t, "start", "Other", "--replace")
	c.wantSteps(t, "Other:todo")
	if got := c.list(t, c.id).ConversationID; got != "" {
		t.Errorf("conversation with no agent variable = %q, want empty", got)
	}

	out, err = cli(c.client, c.id, nil, "step", "Other", "--json")
	var res wire.SessionResult
	if err != nil || json.Unmarshal([]byte(out), &res) != nil || res.Session == nil || res.Session.Progress == nil {
		t.Errorf("step --json = %q, %v; want the session with its list", out, err)
	}
}

// editMeta changes the saved session record behind the server's back.
func (c chat) editMeta(t *testing.T, change func(map[string]any)) {
	t.Helper()
	meta := servertest.ReadMeta(t, c.h, c.id)
	change(meta)
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.h.SessionsDir, c.id, "meta.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestProgress_StartOverAnEndedList(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	for name, end := range map[string]func(list map[string]any){
		"finished": func(list map[string]any) { list["finished"] = true },
		"stopped": func(list map[string]any) {
			list["steps"].([]any)[0].(map[string]any)["state"] = "stopped"
		},
	} {
		c.run(t, "start", "Read", "--replace")
		c.editMeta(t, func(meta map[string]any) { end(meta["progress"].(map[string]any)) })
		if out, err := cli(c.client, c.id, nil, "start", "Next"); err != nil {
			t.Errorf("start over a %s list = %v, %s", name, err, out)
		}
	}
}

func TestProgress_NotesSaveNothing(t *testing.T) {
	t.Parallel()
	c := newChat(t)

	noServer := func() (*apiclient.Client, error) { return apiclient.New(filepath.Join(t.TempDir(), "none.sock")), nil }
	for name, tc := range map[string]struct {
		client func() (*apiclient.Client, error)
		id     string
		args   []string
		want   string
	}{
		"no session id": {c.client, "", []string{"start", "a"}, "not in a gx session"},
		"no server":     {noServer, c.id, []string{"start", "a"}, "server not running"},
		"queue agent":   {c.client, queue.AgentIDPrefix + "1", []string{"start", "a"}, "not a Chat session"},
		"step, no list": {c.client, c.id, []string{"step", "a"}, "no step list"},
	} {
		out, err := cli(tc.client, tc.id, nil, tc.args...)
		if err != nil || !strings.Contains(out, tc.want) || strings.Count(out, "\n") != 1 {
			t.Errorf("%s: %q = %q, %v; want one line with %q", name, tc.args, out, err, tc.want)
		}
	}
	for field, value := range map[string]string{"ticket": "proj:epic/01", "flow": "triage", "fix_of": "proj"} {
		c.editMeta(t, func(meta map[string]any) { meta[field] = value })
		out, err := cli(c.client, c.id, nil, "start", "a")
		if err != nil || !strings.Contains(out, "not a Chat session") || strings.Count(out, "\n") != 1 {
			t.Errorf("chat with %s: start = %q, %v; want the not-a-chat note", field, out, err)
		}
		c.editMeta(t, func(meta map[string]any) { delete(meta, field) })
	}
	if got := c.list(t, c.id); got != nil {
		t.Errorf("list = %+v, want none saved", got)
	}
}

func TestProgress_LimitsNeedNoSession(t *testing.T) {
	t.Parallel()
	noClient := func() (*apiclient.Client, error) {
		t.Error("dialed the server before checking the limits")
		return nil, os.ErrNotExist
	}
	long := strings.Repeat("é", 41)
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"no steps":        {[]string{"start"}, "1 to 12 steps"},
		"13 steps":        {append([]string{"start"}, strings.Fields("a b c d e f g h i j k l m")...), "1 to 12 steps"},
		"empty name":      {[]string{"start", ""}, "1 to 40 characters"},
		"long name":       {[]string{"start", long}, "1 to 40 characters"},
		"same name twice": {[]string{"start", "a", "a"}, "no two step names"},
		"long detail":     {[]string{"step", "a", "--detail", strings.Repeat("x", 121)}, "at most 120 characters"},
		"two lines":       {[]string{"step", "a", "--detail", "x\ny"}, "one line"},
		"empty reason":    {[]string{"stop", ""}, "a reason is not empty"},
		"long reason":     {[]string{"stop", strings.Repeat("x", 121)}, "a reason has at most 120 characters"},
		"two-line reason": {[]string{"stop", "x\ny"}, "a reason is one line"},
	} {
		if _, err := cli(noClient, "", nil, tc.args...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want one naming %q", name, err, tc.want)
		}
	}
	atLimit := append([]string{"start", strings.Repeat("é", 40)}, strings.Fields("a b c d e f g h i j k")...)
	if _, err := cli(noClient, "", nil, atLimit...); err != nil {
		t.Errorf("12 steps and a 40-character name = %v, want accepted", err)
	}
	if _, err := cli(noClient, "", nil, "step", "a", "--detail", strings.Repeat("é", 120)); err != nil {
		t.Errorf("a 120-character detail = %v, want accepted", err)
	}
}

func TestProgress_EndStates(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	for _, args := range [][]string{{"skip", "a"}, {"stop", "why"}, {"finish"}} {
		out, err := cli(c.client, c.id, nil, args...)
		if err != nil || !strings.Contains(out, "no step list") || strings.Count(out, "\n") != 1 {
			t.Errorf("%q with no list = %q, %v; want the one-line note", args, out, err)
		}
	}

	c.run(t, "start", "Read", "Build", "Check")
	c.run(t, "skip", "Read")
	c.run(t, "stop", "no access")
	c.wantSteps(t, "Read:skipped", "Build:stopped:no access", "Check:todo")
	_, err := cli(c.client, c.id, nil, "skip", "build")
	if err == nil || !strings.Contains(err.Error(), `"Read", "Build", "Check"`) {
		t.Errorf("skip build = %v, want a refusal listing the step names", err)
	}

	// Reports made at once all land on the newest saved list.
	var wg sync.WaitGroup
	for _, step := range []string{"Build", "Check"} {
		wg.Go(func() {
			if out, err := cli(c.client, c.id, nil, "skip", step); err != nil {
				t.Errorf("skip %s = %v, %s", step, err, out)
			}
		})
	}
	wg.Wait()
	c.wantSteps(t, "Read:skipped", "Build:skipped", "Check:skipped")

	c.run(t, "start", "Read", "Build", "--replace")
	c.run(t, "finish")
	c.run(t, "finish")
	c.wantSteps(t, "Read:done", "Build:done")
	out, err := cli(c.client, c.id, nil, "stop", "late")
	if err != nil || !strings.Contains(out, "finished") || strings.Count(out, "\n") != 1 {
		t.Errorf("stop on a finished list = %q, %v; want a one-line note", out, err)
	}
	c.wantSteps(t, "Read:done", "Build:done")
}

// removeList runs `gx agents remove-progress` on the chat.
func (c chat) removeList(t *testing.T) {
	t.Helper()
	out, err := cliRoot(agent.NewAgents, c.client, "", nil, "remove-progress", c.id)
	if err != nil || strings.TrimSpace(out) != c.id {
		t.Fatalf("remove-progress = %q, %v; want the session id", out, err)
	}
}

func TestProgress_RemoveWorksOnAnExitedChat(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	c.removeList(t)

	c.run(t, "start", "Read")
	servertest.StopFakeSession(c.ctx, t, c.h, c.evs, c.id)
	for _, args := range [][]string{{"skip", "Read"}, {"stop", "why"}, {"finish"}} {
		if _, err := cli(c.client, c.id, nil, args...); err == nil || !strings.Contains(err.Error(), "has exited") {
			t.Errorf("%q on an Exited chat = %v, want refused", args, err)
		}
	}
	c.removeList(t)
	if got := c.list(t, c.id); got != nil {
		t.Errorf("list after remove = %+v, want none", got)
	}
}

func TestProgress_RemoveOverTheWeb(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := servertest.StartFakeSession(t, func(cfg *server.Config) { cfg.WebAddr = "127.0.0.1:0" })
	c := chat{h, ctx, evs, id, conv}
	c.run(t, "start", "Read")
	hs, err := h.Client.Handshake(ctx)
	if err != nil {
		t.Fatal(err)
	}
	base := servertest.WebBase(hs.WebURL)
	_, body := servertest.WebPostJSON(t, base+"/v1/sessions/progress/remove", `{"id":"`+id+`"}`,
		servertest.Login(t, h.StateDir, base), "", servertest.JSONPost(base))
	if got := c.list(t, id); got != nil {
		t.Errorf("list after web remove = %+v, want none; response %q", got, body)
	}
}

func TestProgress_ListOutlivesTurnExitAndRestart(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	rigs.RegisterProj(t, c.h)
	c.run(t, "start", "Read", "Build")
	c.run(t, "step", "Build")

	// A Design step report clears at the end of a turn; the list does not.
	servertest.Report(t, c.conv, agentfake.Control{State: "working"})
	servertest.WaitForSession(c.ctx, t, c.h, c.evs, c.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	if res, err := c.h.Client.Sessions.ReportStep(c.ctx, wire.ReportStepRequest{ID: c.id, Step: "spec"}); err != nil || res.Refused {
		t.Fatalf("report step = %+v, %v", res, err)
	}
	servertest.Report(t, c.conv, agentfake.Control{State: "done"})
	servertest.WaitForSession(c.ctx, t, c.h, c.evs, c.id, func(s wire.SessionInfo) bool {
		return s.Status.State == wire.SessionIdle && s.ReportedStep == ""
	})
	c.wantSteps(t, "Read:done", "Build:current")

	other, err := c.h.Client.Sessions.Create(c.ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || other.Session == nil {
		t.Fatalf("create = %+v, %v", other, err)
	}
	if got := c.list(t, other.Session.ID); got != nil {
		t.Errorf("a new chat's list = %+v, want none", got)
	}

	servertest.StopFakeSession(c.ctx, t, c.h, c.evs, c.id)
	if _, err := cli(c.client, c.id, nil, "step", "Read"); err == nil || !strings.Contains(err.Error(), "has exited") {
		t.Errorf("step on an Exited chat = %v, want refused", err)
	}
	if _, err := cli(c.client, c.id, nil, "start", "Read", "--replace"); err == nil || !strings.Contains(err.Error(), "has exited") {
		t.Errorf("start on an Exited chat = %v, want refused", err)
	}
	c.wantSteps(t, "Read:done", "Build:current")

	if res, err := c.h.Client.Sessions.Resume(c.ctx, c.id); err != nil || res.Refused {
		t.Fatalf("resume = %+v, %v", res, err)
	}
	c.wantSteps(t, "Read:done", "Build:current")

	c.h.Restart(t)
	c.wantSteps(t, "Read:done", "Build:current")
}
