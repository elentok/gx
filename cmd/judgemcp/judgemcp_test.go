package judgemcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/cmd/judgemcp"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

var (
	judged = tickets.Address{Project: "proj", Epic: "follow-ups", ID: "05"}
	judge  = tickets.Address{Project: "proj", Epic: "one-offs", ID: "01"}
)

const older = "proj:follow-ups/01"

// rig is a server holding one Judge.
type rig struct {
	h      *servertest.Harness
	judges *judges.Judges
}

// start serves a store with the judged follow-up and an older one. With git the
// project has a repo and the judged follow-up stores its commit.
func start(t *testing.T, withGit bool) rig {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "follow-ups", "01", "older",
		servertest.TicketOpts{CreatedAt: "2026-03-01T00:00:00Z"})
	opts := servertest.TicketOpts{CreatedAt: "2026-03-05T00:00:00Z"}
	servertest.WriteTicketWith(t, store, "proj", "follow-ups", "05", "judged", opts)
	if withGit {
		repo := testutil.TempRepo(t)
		testutil.WriteFile(t, repo, "a.txt", "one\n")
		testutil.CommitAll(t, repo, "stored change")
		hash, err := git.ShortHead(repo)
		if err != nil {
			t.Fatal(err)
		}
		servertest.SetProjectRepo(t, store, "proj", repo)
		path := store + "/proj/follow-ups/issues/05-judged.md"
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		testutil.WriteFile(t, store, "proj/follow-ups/issues/05-judged.md",
			strings.Replace(string(data), "---\n", "---\njudge_commit: \""+hash+"\"\n", 1))
	}
	h := servertest.StartWithStore(t, store)
	r := rig{h: h, judges: judges.New(judges.Deps{StateDir: h.StateDir})}
	if err := r.judges.Create(judge, judged, ""); err != nil {
		t.Fatal(err)
	}
	return r
}

type reply struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func request(id int, method string, params any) string {
	data, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		panic(err)
	}
	return string(data)
}

func call(id int, tool string, args any) string {
	return request(id, "tools/call", map[string]any{"name": tool, "arguments": args})
}

// session runs the command over lines, until its stdin ends, and returns the
// replies in order.
func (r rig) session(t *testing.T, env []string, followUp tickets.Address, lines ...string) []reply {
	t.Helper()
	var out bytes.Buffer
	d := judgemcp.Deps{Env: cmdbase.Env{
		Env:    env,
		Stdin:  strings.NewReader(strings.Join(lines, "\n") + "\n"),
		Stdout: &out,
	}}
	err := cmdtest.Run(t, d.Env, []string{"judge-mcp", "--judge", judge.String(), "--follow-up", followUp.String(),
		"--socket", server.SocketPath(r.h.StateDir)}, judgemcp.New(d))
	if err != nil {
		t.Fatal(err)
	}
	var replies []reply
	dec := json.NewDecoder(&out)
	for {
		var rep reply
		if err := dec.Decode(&rep); err == io.EOF {
			return replies
		} else if err != nil {
			t.Fatal(err)
		}
		replies = append(replies, rep)
	}
}

// run is a session that must answer every one of lines.
func (r rig) run(t *testing.T, lines ...string) []reply {
	t.Helper()
	got := r.session(t, nil, judged, lines...)
	if len(got) != len(lines) {
		t.Fatalf("got %d replies, want %d: %+v", len(got), len(lines), got)
	}
	return got
}

func decode[T any](t *testing.T, rep reply) T {
	t.Helper()
	var v T
	if rep.Error != nil {
		t.Fatalf("reply %d is an error: %+v", rep.ID, rep.Error)
	}
	if err := json.Unmarshal(rep.Result, &v); err != nil {
		t.Fatalf("reply %d: %v: %s", rep.ID, err, rep.Result)
	}
	return v
}

// toolText is a tool result's isError flag and text.
func toolText(t *testing.T, rep reply) (bool, string) {
	t.Helper()
	res := decode[struct {
		IsError bool `json:"isError"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}](t, rep)
	var text strings.Builder
	for _, c := range res.Content {
		if c.Type != "text" {
			t.Errorf("reply %d: content type %q", rep.ID, c.Type)
		}
		text.WriteString(c.Text)
	}
	return res.IsError, text.String()
}

type toolList struct {
	Tools []struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		InputSchema json.RawMessage `json:"inputSchema"`
		Annotations json.RawMessage `json:"annotations"`
	} `json:"tools"`
}

func TestToolsList_MarksTheReadOnlyTools(t *testing.T) {
	got := decode[toolList](t, start(t, true).run(t, request(1, "tools/list", nil))[0])

	hints := map[string]string{}
	for _, tool := range got.Tools {
		hints[tool.Name] = string(tool.Annotations)
	}
	readOnly := `{"readOnlyHint":true}`
	want := map[string]string{"read_assignment": readOnly, "submit_result": "", "open_ticket": "", "git_history": readOnly}
	if !maps.Equal(hints, want) {
		t.Errorf("annotations = %q, want %q", hints, want)
	}
}

func TestToolsList_BoundsOnlyTheQuestionOptions(t *testing.T) {
	list := decode[toolList](t, start(t, false).run(t, request(1, "tools/list", nil))[0])

	type array struct{ MinItems, MaxItems int }
	var schema struct {
		Properties struct {
			Question struct {
				Properties struct{ Options array }
			}
			OpenQuestions array
		}
	}
	for _, tool := range list.Tools {
		if tool.Name == "submit_result" {
			if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
				t.Fatal(err)
			}
		}
	}

	if got := schema.Properties.Question.Properties.Options; got != (array{2, 4}) {
		t.Errorf("question.options bounds = %+v, want 2 to 4", got)
	}
	if got := schema.Properties.OpenQuestions; got != (array{}) {
		t.Errorf("openQuestions bounds = %+v, want none", got)
	}
}

func TestSession_SpeaksTheProtocol(t *testing.T) {
	r := start(t, false)

	got := r.session(t, nil, judged,
		request(1, "initialize", map[string]any{"protocolVersion": "2099-01-01"}),
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		request(2, "ping", nil),
		request(3, "resources/list", nil),
	)

	if len(got) != 3 {
		t.Fatalf("got %d replies, want 3 (none for the notification): %+v", len(got), got)
	}
	init := decode[struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
	}](t, got[0])
	if init.ProtocolVersion != "2099-01-01" || init.Capabilities["tools"] == nil {
		t.Errorf("initialize = %+v", init)
	}
	if got[1].ID != 2 || got[1].Error != nil || string(got[1].Result) != "{}" {
		t.Errorf("ping = %+v", got[1])
	}
	if got[2].Error == nil || got[2].Error.Code != -32601 {
		t.Errorf("unknown method = %+v, want error -32601", got[2])
	}
}

func TestToolsList_HoldsTheServersToolsWithSmallSchemas(t *testing.T) {
	base := []string{"read_assignment", "submit_result", "open_ticket"}
	for name, c := range map[string]struct {
		git  bool
		want []string
	}{
		"git":    {true, append(slices.Clone(base), "git_history")},
		"no git": {false, base},
	} {
		t.Run(name, func(t *testing.T) {
			got := decode[toolList](t, start(t, c.git).run(t, request(1, "tools/list", nil))[0])

			var names []string
			for _, tool := range got.Tools {
				names = append(names, tool.Name)
				if tool.Description == "" || len(tool.InputSchema) >= 5000 {
					t.Errorf("%s: description %q, schema of %d bytes", tool.Name, tool.Description, len(tool.InputSchema))
				}
				var schema struct {
					Type       string         `json:"type"`
					Properties map[string]any `json:"properties"`
				}
				if err := json.Unmarshal(tool.InputSchema, &schema); err != nil || schema.Type != "object" {
					t.Errorf("%s: schema %s: %v", tool.Name, tool.InputSchema, err)
				}
				for _, bound := range []string{"judge", "followUp"} {
					if _, ok := schema.Properties[bound]; ok {
						t.Errorf("%s takes a %s argument", tool.Name, bound)
					}
				}
			}
			if !slices.Equal(names, c.want) {
				t.Errorf("tools = %v, want %v", names, c.want)
			}
		})
	}
}

// schemaFields is the property names of a JSON schema, as dotted paths.
func schemaFields(schema map[string]any, prefix string) []string {
	if items, ok := schema["items"].(map[string]any); ok {
		return schemaFields(items, prefix)
	}
	var out []string
	props, _ := schema["properties"].(map[string]any)
	for name, p := range props {
		out = append(out, prefix+name)
		out = append(out, schemaFields(p.(map[string]any), prefix+name+".")...)
	}
	return out
}

// wireFields is the JSON field names of a wire type, as dotted paths.
func wireFields(typ reflect.Type, prefix string) []string {
	for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return nil
	}
	var out []string
	for field := range typ.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		out = append(out, prefix+name)
		out = append(out, wireFields(field.Type, prefix+name+".")...)
	}
	return out
}

func TestToolsList_SubmitSchemaMirrorsTheWireResult(t *testing.T) {
	list := decode[toolList](t, start(t, false).run(t, request(1, "tools/list", nil))[0])

	var got []string
	for _, tool := range list.Tools {
		if tool.Name != "submit_result" {
			continue
		}
		var schema map[string]any
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			t.Fatal(err)
		}
		got = schemaFields(schema, "")
	}

	want := wireFields(reflect.TypeFor[wirejudges.Result](), "")
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("schema fields = %v, want %v", got, want)
	}
}

func TestReady_NeedsAnAnsweredToolsList(t *testing.T) {
	r := start(t, false)

	got := r.run(t, call(1, "gx_ready", nil))
	if isErr, text := toolText(t, got[0]); !isErr || text == "" {
		t.Errorf("ready before tools/list: isError %v, %q", isErr, text)
	}
	if ready, err := r.judges.Records.IsReady(judge); err != nil || ready {
		t.Fatalf("ready = %v, err = %v before tools/list", ready, err)
	}

	got = r.run(t, request(1, "tools/list", nil), call(2, "gx_ready", map[string]any{}))
	if isErr, text := toolText(t, got[1]); isErr || text != "" {
		t.Errorf("ready: isError %v, %q, want an empty answer", isErr, text)
	}
	if !strings.Contains(string(got[1].Result), `"content":[]`) {
		t.Errorf("ready = %s, want empty content", got[1].Result)
	}
	if ready, err := r.judges.Records.IsReady(judge); err != nil || !ready {
		t.Errorf("ready = %v, err = %v, want it recorded", ready, err)
	}
}

func TestReads_ReturnTheServersAnswersAndWriteNoFile(t *testing.T) {
	r := start(t, true)
	home := t.TempDir()
	env := []string{"HOME=" + home, "XDG_STATE_HOME=" + home, "XDG_CONFIG_HOME=" + home, "XDG_DATA_HOME=" + home}
	ctx := context.Background()
	assignment, err := r.h.Client.Judges.Assignment(ctx, wirejudges.AssignmentRequest{Judge: judge.String(), Part: 1})
	if err != nil {
		t.Fatal(err)
	}
	ticket, err := r.h.Client.Judges.OpenTicket(ctx, judge.String(), older)
	if err != nil {
		t.Fatal(err)
	}
	history, err := r.h.Client.Judges.History(ctx, wirejudges.HistoryRequest{Judge: judge.String(), Paths: []string{"a.txt"}})
	if err != nil {
		t.Fatal(err)
	}

	got := r.session(t, env, judged,
		call(1, "read_assignment", map[string]any{"part": 1}),
		call(2, "open_ticket", map[string]any{"address": older}),
		call(3, "git_history", map[string]any{"paths": []string{"a.txt"}}),
		call(4, "open_ticket", map[string]any{"address": "proj:follow-ups/99"}),
		call(5, "read_assignment", map[string]any{"part": 1, "judge": "proj:one-offs/02"}),
		call(6, "submit_result", map[string]any{"result": "close", "evidence": "x", "followUp": older}),
		call(7, "no_such_tool", nil),
	)

	if len(got) != 7 {
		t.Fatalf("got %d replies, want 7: %+v", len(got), got)
	}
	for i, want := range []string{assignment.Text, ticket.Text, history.Text} {
		isErr, text := toolText(t, got[i])
		if isErr || want == "" || text != want {
			t.Errorf("call %d: isError %v, text %q, want %q", i+1, isErr, text, want)
		}
	}
	for i, want := range map[int]string{3: "proj:follow-ups/99", 4: `"judge"`, 5: `"followUp"`, 6: "no_such_tool"} {
		if isErr, text := toolText(t, got[i]); !isErr || !strings.Contains(text, want) {
			t.Errorf("call %d: isError %v, text %q, want an error naming %s", i+1, isErr, text, want)
		}
	}
	if files, err := os.ReadDir(home); err != nil || len(files) > 0 {
		t.Errorf("the command wrote %v, err = %v", files, err)
	}
}

func TestSubmit_AnswersARefusalAsAnErrorAndTakesASecondCall(t *testing.T) {
	r := start(t, false)
	result := map[string]any{"result": "close", "evidence": "abc1234", "closeReason": "fixed"}
	want, err := r.h.Client.Judges.Submit(context.Background(), wirejudges.SubmitRequest{
		Judge: judge.String(), FollowUp: judged.String(),
	})
	if err != nil || want.Message == "" {
		t.Fatalf("submit = %+v, err = %v, want a refusal", want, err)
	}

	got := r.run(t, call(1, "submit_result", result), call(2, "submit_result", result))

	for _, rep := range got {
		if isErr, text := toolText(t, rep); !isErr || text != want.Message {
			t.Errorf("call %d: isError %v, text %q, want %q", rep.ID, isErr, text, want.Message)
		}
	}
	other := r.session(t, nil, tickets.Address{Project: "proj", Epic: "follow-ups", ID: "01"},
		call(1, "submit_result", result))
	if isErr, text := toolText(t, other[0]); !isErr || !strings.Contains(text, older) {
		t.Errorf("another follow-up: isError %v, text %q, want the server to refuse %s", isErr, text, older)
	}
}

func TestToolsList_ARefusalIsAProtocolError(t *testing.T) {
	r := start(t, false)
	if err := os.RemoveAll(r.h.StateDir + "/judges"); err != nil {
		t.Fatal(err)
	}

	got := r.run(t, request(1, "tools/list", nil), call(2, "gx_ready", nil))

	if got[0].Error == nil || !strings.Contains(got[0].Error.Message, judge.String()) {
		t.Errorf("tools/list = %+v, want an error naming the unknown judge", got[0])
	}
	if isErr, _ := toolText(t, got[1]); !isErr {
		t.Error("ready after a refused tools/list")
	}
}

func TestStoppedServer_GivesErrorsAndKeepsRunning(t *testing.T) {
	r := start(t, false)
	if err := r.h.Stop(); err != nil {
		t.Fatal(err)
	}

	lines := []string{request(1, "tools/list", nil)}
	tools := []string{"read_assignment", "open_ticket", "git_history", "submit_result"}
	for i, tool := range tools {
		lines = append(lines, call(i+2, tool, map[string]any{}))
	}
	got := r.run(t, append(lines, request(9, "ping", nil))...)

	if got[0].Error == nil || got[0].Error.Message == "" {
		t.Errorf("tools/list = %+v, want a protocol error", got[0])
	}
	for i, tool := range tools {
		if isErr, text := toolText(t, got[i+1]); !isErr || !strings.Contains(text, "server") {
			t.Errorf("%s: isError %v, text %q", tool, isErr, text)
		}
	}
	if last := got[len(got)-1]; last.ID != 9 || last.Error != nil {
		t.Errorf("ping after the failures = %s", fmt.Sprint(last))
	}
}
