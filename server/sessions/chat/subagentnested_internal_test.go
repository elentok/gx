package chat

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/subagent"
)

func nestedAgentCall(id, title string) string {
	return fmt.Sprintf(`{"isSidechain":true,"type":"assistant","timestamp":%q,"message":{"content":[{"type":"tool_use","id":%q,"name":"Agent","input":{"description":%q,"prompt":"dig"}}]}}`, pageTS(30*time.Second), id, title)
}

// nestedFixture is a chain: the parent's call a1 started agent x, whose call n1
// started agent y, whose call m1 started agent z.
func nestedFixture(t *testing.T) *pageFixture {
	t.Helper()
	f := newPageFixture(t, true, pageAgentCall(time.Minute))
	f.subagent(t, "x", pageMeta, pagePrompt, nestedAgentCall("n1", "inner"))
	f.subagent(t, "y", `{"toolUseId":"n1","agentType":"Plan","parentAgentId":"x"}`, pagePrompt, nestedAgentCall("m1", "innermost"))
	f.subagent(t, "z", `{"toolUseId":"m1","agentType":"general","parentAgentId":"y"}`, pagePrompt, subagentFileBody)
	return f
}

func (f *pageFixture) pageOf(t *testing.T, call string) *subagent.SessionSubagent {
	t.Helper()
	code, body := f.getQuery(t, "/v1/sessions/chat", "subagent="+call)
	got, err := decodeChat(body)
	if err != nil || code != 200 || got.Subagent == nil {
		t.Fatalf("page %s = %d %q (%v)", call, code, body, err)
	}
	return got.Subagent
}

func decodeChat(body []byte) (wire.SessionChatResponse, error) {
	var got wire.SessionChatResponse
	err := json.Unmarshal(body, &got)
	return got, err
}

func TestSubagentPage_NestedCallNamesItsParentAndChain(t *testing.T) {
	t.Parallel()
	f := nestedFixture(t)
	h := f.pageOf(t, "m1")
	want := []subagent.SessionSubagentLink{{CallID: "a1", Title: "explore"}, {CallID: "n1", Title: "inner"}}
	if h.ParentCallID != "n1" || !reflect.DeepEqual(h.Chain, want) {
		t.Fatalf("parent %q chain %+v, want n1 %+v", h.ParentCallID, h.Chain, want)
	}
	if h.Title != "innermost" || h.Type != "general" || h.RootSessionID != "s1" || h.CallID != "m1" {
		t.Fatalf("header = %+v", h)
	}
	top := f.pageOf(t, "n1")
	if top.ParentCallID != "a1" || len(top.Chain) != 1 || top.Chain[0].Title != "explore" || top.Title != "inner" {
		t.Fatalf("second level = %+v", top)
	}
	if first := f.pageOf(t, "a1"); first.ParentCallID != "" || len(first.Chain) != 0 {
		t.Fatalf("top level has a chain: %+v", first)
	}
}

func (f *pageFixture) remove(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.Remove(filepath.Join(f.dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// Call m1 is two levels down: its holder is agent y and its child is agent z.
func TestSubagentPage_NestedCallWithDeletedFiles(t *testing.T) {
	t.Parallel()
	chain := []subagent.SessionSubagentLink{{CallID: "a1", Title: "explore"}, {CallID: "n1", Title: "inner"}}
	gone := func(head subagent.SessionSubagent) subagent.SessionSubagent {
		head.CallID, head.RootSessionID = "m1", "s1"
		head.Status, head.Unavailable = subagent.SubagentStatusNotAvailable, subagent.SubagentUnavailableGone
		return head
	}
	recorded := subagent.SessionSubagent{Title: "innermost", Prompt: "dig", ParentCallID: "n1", Chain: chain}
	cases := []struct {
		name    string
		remove  []string
		child   []string // rewrites the child file
		exited  bool
		call    string
		code    int
		want    subagent.SessionSubagent // compared when it has a status
		status  string
		watched bool
	}{
		{name: "holder and child gone", remove: []string{"agent-y.jsonl", "agent-z.jsonl"},
			code: 200, want: gone(subagent.SessionSubagent{Type: "general"})},
		{name: "sidecar and child gone", remove: []string{"agent-z.meta.json", "agent-z.jsonl"}, exited: true,
			code: 200, want: gone(recorded)},
		{name: "sidecar gone, child unnamed", remove: []string{"agent-z.meta.json"}, exited: true,
			code: 200, want: gone(recorded)},
		{name: "sidecar gone while starting", remove: []string{"agent-z.meta.json", "agent-z.jsonl"},
			code: 200, status: subagent.SubagentStatusRunning, watched: true},
		{name: "holder gone", remove: []string{"agent-y.jsonl"},
			code: 200, status: subagent.SubagentStatusStopped},
		{name: "holder gone, child handed back", remove: []string{"agent-y.jsonl"}, child: []string{pagePrompt, pageHandbk},
			code: 200, status: subagent.SubagentStatusDone},
		{name: "unknown id", call: "nope", code: 404},
		{name: "unknown id beside a deleted sidecar", remove: []string{"agent-z.meta.json"}, call: "nope", code: 404},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := nestedFixture(t)
			if tc.exited {
				f.src.meta.Status.State = wire.SessionExited
			}
			f.remove(t, tc.remove...)
			if tc.child != nil {
				writeLines(t, filepath.Join(f.dir, "agent-z.jsonl"), tc.child...)
			}
			call := cmp.Or(tc.call, "m1")

			code, body := f.getQuery(t, "/v1/sessions/chat", "subagent="+call)
			if code != tc.code {
				t.Fatalf("page = %d %q, want %d", code, body, tc.code)
			}
			if code == 200 {
				h := f.pageOf(t, call)
				if tc.want.Status != "" && !reflect.DeepEqual(*h, tc.want) {
					t.Fatalf("header = %+v, want %+v", *h, tc.want)
				}
				if tc.status != "" && h.Status != tc.status {
					t.Fatalf("status = %q, want %q", h.Status, tc.status)
				}
				if tc.watched && h.Unavailable != subagent.SubagentUnavailableStarting {
					t.Fatalf("unavailable = %q, want starting", h.Unavailable)
				}
			} else if !strings.Contains(string(body), noSuchSubagent) {
				t.Fatalf("body = %q", body)
			}

			c := claudeChat(f.src, f.config)
			c.cfg.ChatPollInterval = time.Second
			w, known := WatchSubagent(c, "s1", "dir", call, func() {})
			if w != nil {
				w.Close()
			}
			if known != (tc.code == 200) || (w != nil) != tc.watched {
				t.Fatalf("watch = %v, known %v, want watched %v", w != nil, known, tc.watched)
			}
		})
	}
}

func TestSubagentPage_NestedCallOfAnExitedSessionIsStopped(t *testing.T) {
	t.Parallel()
	f := nestedFixture(t)
	f.src.meta.Status.State = wire.SessionExited
	if h := f.pageOf(t, "m1"); h.Status != subagent.SubagentStatusStopped {
		t.Fatalf("status = %q", h.Status)
	}
}
