package scripts_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	sessionFirst   = "11111111-1111-1111-1111-111111111111"
	sessionSecond  = "22222222-2222-2222-2222-222222222222"
	sessionMissing = "33333333-3333-3333-3333-333333333333"

	skillBody = "# gx Implement\n\nImplement a ticket."
)

type compareFixture struct {
	home, data string
}

func (f compareFixture) savedPath() string {
	return filepath.Join(f.data, "gx", "docs", "gx", "compare-implement-tickets.json")
}

func (f compareFixture) command(t *testing.T) *exec.Cmd {
	cmd := exec.CommandContext(t.Context(), "python3", "-I", "compare-implement-tickets.py")
	cmd.Env = []string{"HOME=" + f.home, "XDG_DATA_HOME=" + f.data}
	return cmd
}

func (f compareFixture) run(t *testing.T) []byte {
	t.Helper()
	out, err := f.command(t).CombinedOutput()
	if err != nil {
		t.Fatalf("compare-implement-tickets.py must exit successfully: %v\n%s", err, out)
	}
	if lines := strings.Count(string(out), "\n"); lines != 1 {
		t.Errorf("a run with no revisions must only save, got output\n%s", out)
	}
	saved, err := os.ReadFile(f.savedPath())
	if err != nil {
		t.Fatalf("the run must write the saved file: %v", err)
	}
	return saved
}

func (f compareFixture) ticket(t *testing.T, file, id, kind, status, doneAt string, sessions ...string) {
	t.Helper()
	content := "---\nid: \"" + id + "\"\ntype: " + kind + "\nstatus: " + status + "\ndone_at: " + doneAt + "\nsession_ids:\n"
	for _, session := range sessions {
		content += "    - " + session + "\n"
	}
	writeFile(t, filepath.Join(f.data, "gx", "tickets", "gx", file), content+"---\n# Ticket "+id+"\n")
}

func (f compareFixture) transcript(t *testing.T, name string, lines ...map[string]any) {
	t.Helper()
	var content strings.Builder
	for _, line := range lines {
		data, err := json.Marshal(line)
		if err != nil {
			t.Fatal(err)
		}
		content.Write(append(data, '\n'))
	}
	writeFile(t, filepath.Join(f.home, ".claude", "projects", "repo", name), content.String())
}

func userLine(at string, block map[string]any) map[string]any {
	return map[string]any{"type": "user", "timestamp": at, "message": map[string]any{"content": []any{block}}}
}

func skillLine(at string) map[string]any {
	return userLine(at, map[string]any{"type": "text", "text": "Base directory for this skill: /h/.claude/skills/gx-implement\n\n" +
		skillBody + "\n\nARGUMENTS: gx:epic-a/01"})
}

func resultLine(at, toolUse, content string) map[string]any {
	return userLine(at, map[string]any{"type": "tool_result", "tool_use_id": toolUse, "content": content})
}

type tokenUsage struct{ input, write, write1h, read, output int }

func replyLine(at, id, model string, u tokenUsage, blocks ...map[string]any) map[string]any {
	return map[string]any{"type": "assistant", "timestamp": at, "message": map[string]any{
		"id": id, "model": model, "content": blocks,
		"usage": map[string]any{
			"input_tokens": u.input, "cache_creation_input_tokens": u.write, "cache_read_input_tokens": u.read,
			"output_tokens": u.output, "cache_creation": map[string]any{"ephemeral_1h_input_tokens": u.write1h},
		},
	}}
}

func toolUse(id, name, key, value string) map[string]any {
	return map[string]any{"type": "tool_use", "id": id, "name": name, "input": map[string]any{key: value}}
}

func seedCompareStore(t *testing.T) compareFixture {
	t.Helper()
	f := compareFixture{home: t.TempDir(), data: t.TempDir()}
	f.ticket(t, "epic-a/issues/01-full.md", "01", "implement", "done", "2026-12-22T10:00:00Z", sessionFirst, sessionSecond)
	f.ticket(t, "epic-a/issues/02-early.md", "02", "implement", "done", "2026-12-20T23:59:59Z", sessionFirst)
	f.ticket(t, "epic-a/issues/03-open.md", "03", "implement", "open", "2026-12-22T10:00:00Z", sessionFirst)
	f.ticket(t, "epic-a/issues/04-verify.md", "04", "verify", "done", "2026-12-22T10:00:00Z", sessionFirst)
	f.ticket(t, ".archive/2026/epic-old/issues/05-gone.md", "05", "implement", "done", "2026-12-21T00:00:00Z", sessionMissing)

	const sonnet = "claude-sonnet-5-6"
	f.transcript(t, sessionFirst+".jsonl",
		skillLine("2026-12-22T09:00:00Z"),
		replyLine("2026-12-22T09:00:01Z", "m1", sonnet, tokenUsage{input: 999}),
		replyLine("2026-12-22T09:00:02Z", "m1", sonnet, tokenUsage{input: 10, write: 100, write1h: 60, read: 1000, output: 5},
			toolUse("t1", "Read", "file_path", "/repo/.ai/index.md")),
		resultLine("2026-12-22T09:00:03Z", "t1", "12345678"),
		replyLine("2026-12-22T09:00:05Z", "m2", sonnet, tokenUsage{output: 1},
			toolUse("t2", "Edit", "file_path", "/repo/a.go")),
		replyLine("2026-12-22T09:00:06Z", "m3", sonnet, tokenUsage{output: 1},
			toolUse("t3", "Read", "file_path", "/repo/.ai/index.md")),
		resultLine("2026-12-22T09:00:07Z", "t3", "123"),
		replyLine("2026-12-22T09:00:08Z", "m4", sonnet, tokenUsage{read: 200000, output: 2}),
		replyLine("2026-12-22T09:00:09Z", "m5", "<synthetic>", tokenUsage{input: 5000}),
	)
	f.transcript(t, sessionFirst+"/subagents/agent-1.jsonl",
		replyLine("2026-12-22T09:00:04Z", "m6", "claude-haiku-5-5", tokenUsage{input: 7, output: 1},
			toolUse("t4", "Bash", "command", "cat docs/specs/x.md")),
		resultLine("2026-12-22T09:00:04Z", "t4", "123456"),
	)
	f.transcript(t, sessionSecond+".jsonl",
		skillLine("2026-12-22T09:30:00Z"),
		replyLine("2026-12-22T09:30:01Z", "m7", "claude-opus-5-6", tokenUsage{input: 20},
			toolUse("t5", "Read", "file_path", "/repo/.ai/index.md")),
		resultLine("2026-12-22T09:30:02Z", "t5", "12"),
	)
	writeFile(t, filepath.Join(f.data, "gx", "check", "gx.jsonl"),
		`{"link":"ticket","epic":"epic-a","ticket":"01","exit":1}
{"link":"ticket","epic":"epic-a","ticket":"01","exit":0}
{"link":"other","epic":"epic-old","ticket":"05","exit":1}
`)
	return f
}

func TestCompareImplementTickets_SavesARowPerDoneImplementTicket(t *testing.T) {
	saved := seedCompareStore(t).run(t)

	var got, want map[string]any
	if err := json.Unmarshal(saved, &got); err != nil {
		t.Fatal(err)
	}
	skills, _ := got["skills"].(map[string]any)
	if len(skills) != 1 {
		t.Fatalf("skills = %v, want the one distinct launched text", skills)
	}
	var hash string
	for key, text := range skills {
		hash = key
		if text != skillBody {
			t.Errorf("skill text = %q, want %q", text, skillBody)
		}
	}
	if err := json.Unmarshal([]byte(strings.ReplaceAll(`{
  "epic-a/01": {
    "epic": "epic-a", "ticket": "01", "done_at": "2026-12-22T10:00:00Z", "transcripts_complete": true,
    "sessions": [
      {"id": "`+sessionFirst+`", "start": "2026-12-22T09:00:00Z", "models": ["claude-sonnet-5-6"],
       "skill": "HASH", "first_call_tokens": 1110, "subagents": 1},
      {"id": "`+sessionSecond+`", "start": "2026-12-22T09:30:00Z", "models": ["claude-opus-5-6"],
       "skill": "HASH", "first_call_tokens": 20, "subagents": 0}
    ],
    "tokens": {
      "claude-sonnet-5-6": {
        "short": {"input": 10, "write_5m": 40, "write_1h": 60, "cache_read": 1000, "output": 7},
        "long": {"input": 0, "write_5m": 0, "write_1h": 0, "cache_read": 200000, "output": 2}
      },
      "claude-haiku-5-5": {"short": {"input": 7, "write_5m": 0, "write_1h": 0, "cache_read": 0, "output": 1}},
      "claude-opus-5-6": {"short": {"input": 20, "write_5m": 0, "write_1h": 0, "cache_read": 0, "output": 0}}
    },
    "guidance": {".ai/index.md": 13, "docs/specs/x.md": 6},
    "guidance_before_edit": {".ai/index.md": 8, "docs/specs/x.md": 6},
    "check_recorded": true, "check_failed": true
  },
  "epic-old/05": {
    "epic": "epic-old", "ticket": "05", "done_at": "2026-12-21T00:00:00Z", "transcripts_complete": false,
    "sessions": [
      {"id": "`+sessionMissing+`", "start": null, "models": [], "skill": null, "first_call_tokens": null, "subagents": 0}
    ],
    "tokens": {}, "guidance": {}, "guidance_before_edit": {},
    "check_recorded": false, "check_failed": false
  }
}`, "HASH", hash)), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got["tickets"], any(want)) {
		t.Errorf("tickets =\n%s\nwant\n%v", saved, want)
	}
}

func TestCompareImplementTickets_KeepsSavedValuesWhenTheDataIsGone(t *testing.T) {
	for _, tc := range []struct{ name, removed string }{
		{name: "whole transcript", removed: sessionFirst + ".jsonl"},
		{name: "subagent file only", removed: sessionFirst + "/subagents/agent-1.jsonl"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := seedCompareStore(t)
			first := f.run(t)
			for _, path := range []string{
				filepath.Join(f.home, ".claude", "projects", "repo", tc.removed),
				filepath.Join(f.data, "gx", "check", "gx.jsonl"),
				filepath.Join(f.data, "gx", "tickets", "gx", ".archive", "2026", "epic-old", "issues", "05-gone.md"),
			} {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}

			if second := f.run(t); string(second) != string(first) {
				t.Errorf("second run saved\n%s\nwant the first run's file\n%s", second, first)
			}
		})
	}
}

func TestCompareImplementTickets_StopsOnADamagedFile(t *testing.T) {
	for _, tc := range []struct{ name, content string }{
		{name: "not JSON", content: `{"tickets": {`},
		{name: "wrong shape", content: `{"tickets": [], "skills": {}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := seedCompareStore(t)
			writeFile(t, f.savedPath(), tc.content)

			out, err := f.command(t).CombinedOutput()

			if err == nil || !strings.Contains(string(out), f.savedPath()) {
				t.Errorf("run = %v, %q, want a failure that names %s", err, out, f.savedPath())
			}
			if left, err := os.ReadFile(f.savedPath()); err != nil || string(left) != tc.content {
				t.Errorf("saved file = %q, %v, want it unchanged", left, err)
			}
		})
	}
}
