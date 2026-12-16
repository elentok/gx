package claudehistory

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// fixtureExport covers: role headings, thinking (collapsible), tool_use (compact JSON),
// tool_result (truncated), sidechain marking, and noise stripping.
const fixtureExport = `{"type":"mode","mode":"normal","sessionId":"export-test"}
{"type":"ai-title","aiTitle":"Export Test","sessionId":"export-test"}
{"parentUuid":null,"isSidechain":false,"type":"user","isMeta":true,"message":{"role":"user","content":"<local-command-caveat>ignore this</local-command-caveat>"},"timestamp":"2026-01-01T10:00:00Z"}
{"parentUuid":null,"isSidechain":false,"type":"user","isMeta":false,"message":{"role":"user","content":"<command-name>/beads</command-name>\n<command-message>beads</command-message>\n<command-args>x1</command-args>"},"timestamp":"2026-01-01T10:00:01Z"}
{"parentUuid":null,"isSidechain":false,"type":"user","isMeta":false,"message":{"role":"user","content":"Hello, please help me."},"timestamp":"2026-01-01T10:00:02Z"}
{"parentUuid":null,"isSidechain":false,"type":"assistant","isMeta":false,"message":{"role":"assistant","content":[{"type":"thinking","thinking":"I should help the user."},{"type":"text","text":"Sure, let me run a command."},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls -la"}}]},"timestamp":"2026-01-01T10:00:03Z"}
{"parentUuid":null,"isSidechain":false,"type":"user","isMeta":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"file1.txt\nfile2.txt","is_error":false}]},"timestamp":"2026-01-01T10:00:04Z"}
{"parentUuid":null,"isSidechain":false,"type":"assistant","isMeta":false,"message":{"role":"assistant","content":[{"type":"text","text":"Done."}]},"timestamp":"2026-01-01T10:00:05Z"}
{"parentUuid":null,"isSidechain":true,"type":"assistant","isMeta":false,"message":{"role":"assistant","content":[{"type":"text","text":"Subagent response."}]},"timestamp":"2026-01-01T10:00:06Z"}
{"parentUuid":null,"isSidechain":false,"type":"system","subtype":"turn_duration","durationMs":100,"timestamp":"2026-01-01T10:00:07Z"}
`

func TestExportMarkdownLineLongerThanScannerLimit(t *testing.T) {
	huge := strings.Repeat("x", 2*1024*1024)
	long := `{"type":"user","message":{"role":"user","content":"` + huge + `"}}` + "\n"
	path := writeFixture(t, long+`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"after the long line"}]}}`)
	out, err := ExportMarkdown(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "after the long line") {
		t.Errorf("turn after the long line (no trailing newline) missing")
	}
}

func TestExportMarkdownUserText(t *testing.T) {
	const answer = "Q1: yes\nQ2: no\n\nNote: use a longer interval."
	const pasted = "<pasted_content>\nlog line 1\nlog <line> 2\n</pasted_content>\n\nWhy does this fail?"
	const pastedID = "<pasted_content id=\"a1\">\nlog\n</pasted_content id=\"a1\">"
	tests := []struct {
		name    string
		role    string
		content string
		compact bool
		want    string // the turn's body; empty means the turn is dropped
	}{
		{name: "multi-line answer", content: "\n" + answer + "\n", want: answer},
		{name: "pasted content", content: pasted, want: pasted},
		{name: "pasted tag with id", content: pastedID, want: pastedID},
		{name: "unknown leading tag", content: "<b>bold</b>\nrest", want: "<b>bold</b>\nrest"},
		{name: "quoted known tag", content: "see\n<system-reminder>x</system-reminder>", want: "see\n<system-reminder>x</system-reminder>"},
		{
			name:    "command, name first",
			content: "<command-name>/beads</command-name>\n<command-message>beads</command-message>\n<command-args>one\ntwo <x></command-args>",
			want:    "/beads one\ntwo <x>",
		},
		{
			name:    "command, message first, with following text",
			content: "<command-message>beads</command-message>\n<command-name>/beads</command-name>\n<command-args>one\ntwo</command-args>\nafter",
			want:    "/beads one\ntwo\n\nafter",
		},
		{name: "command, empty args", content: "<command-name>/clear</command-name>\n<command-message>clear</command-message>\n<command-args></command-args>"},
		{name: "local command output", content: "<local-command-stdout>a <b>\nc</local-command-stdout>"},
		{name: "harness blocks before text", content: "<system-reminder>\na <b>\n</system-reminder>\n<bash-stderr>e</bash-stderr>\nreal\ntext", want: "real\ntext"},
		{name: "task notification", content: "<task-notification>\n<task-id>a1</task-id>\n</task-notification>", want: "<task-notification>"},
		{name: "compact summary", content: "Summary:\nmore", compact: true, want: "Summary:"},
		{name: "assistant", role: "assistant", content: "<b>x</b>\nfirst\nsecond", want: "<b>x</b>\nfirst\nsecond"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			role, heading := "user", "## User"
			if tc.role == "assistant" {
				role, heading = "assistant", "## Assistant"
			}
			line, err := json.Marshal(map[string]any{
				"type":             role,
				"isCompactSummary": tc.compact,
				"message":          map[string]any{"role": role, "content": tc.content},
			})
			if err != nil {
				t.Fatal(err)
			}
			out, err := ExportMarkdown(writeFixture(t, string(line)+"\n"))
			if err != nil {
				t.Fatal(err)
			}
			want := ""
			if tc.want != "" {
				want = heading + "\n\n" + tc.want + "\n"
			}
			if out != want {
				t.Errorf("got %q\nwant %q", out, want)
			}
		})
	}
}

func TestExportMarkdownRoleHeadings(t *testing.T) {
	path := writeFixture(t, fixtureExport)
	out, err := ExportMarkdown(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "## User\n") {
		t.Errorf("expected ## User heading\ngot:\n%s", out)
	}
	if !strings.Contains(out, "## Assistant\n") {
		t.Errorf("expected ## Assistant heading\ngot:\n%s", out)
	}
}

func TestExportMarkdownNoiseStripped(t *testing.T) {
	path := writeFixture(t, fixtureExport)
	out, err := ExportMarkdown(path)
	if err != nil {
		t.Fatal(err)
	}
	// isMeta record and command-wrapper should not appear
	if strings.Contains(out, "local-command-caveat") {
		t.Errorf("local-command-caveat noise leaked into output")
	}
	if strings.Contains(out, "command-name") {
		t.Errorf("command-name noise leaked into output")
	}
	// system record should not appear
	if strings.Contains(out, "turn_duration") {
		t.Errorf("system record leaked into output")
	}
}

func TestExportMarkdownThinkingCollapsible(t *testing.T) {
	path := writeFixture(t, fixtureExport)
	out, err := ExportMarkdown(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "<details>") {
		t.Errorf("thinking block missing <details> tag\ngot:\n%s", out)
	}
	if !strings.Contains(out, "<summary>Thinking</summary>") {
		t.Errorf("thinking block missing <summary>Thinking</summary>\ngot:\n%s", out)
	}
	if !strings.Contains(out, "I should help the user.") {
		t.Errorf("thinking content missing\ngot:\n%s", out)
	}
	if !strings.Contains(out, "</details>") {
		t.Errorf("thinking block missing </details>\ngot:\n%s", out)
	}
}

func TestExportMarkdownToolUseCompact(t *testing.T) {
	path := writeFixture(t, fixtureExport)
	out, err := ExportMarkdown(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "**Bash**") {
		t.Errorf("tool_use name missing\ngot:\n%s", out)
	}
	if !strings.Contains(out, "```json") {
		t.Errorf("tool_use fenced json block missing\ngot:\n%s", out)
	}
	if !strings.Contains(out, `"command"`) {
		t.Errorf("tool_use input key missing\ngot:\n%s", out)
	}
}

func TestExportMarkdownToolResult(t *testing.T) {
	path := writeFixture(t, fixtureExport)
	out, err := ExportMarkdown(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "**Result:**") {
		t.Errorf("tool_result prefix missing\ngot:\n%s", out)
	}
	if !strings.Contains(out, "file1.txt") {
		t.Errorf("tool_result content missing\ngot:\n%s", out)
	}
}

// exportNumberedResult exports a tool_result of n lines ("line 1" .. "line n").
func exportNumberedResult(t *testing.T, n int, isError bool) string {
	t.Helper()
	var lines []string
	for i := 1; i <= n; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	bigResult := strings.Join(lines, `\n`) // JSON-escaped newline
	fixture := `{"type":"user","isMeta":false,"isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t2","content":"` +
		bigResult + fmt.Sprintf(`","is_error":%t}]},"timestamp":"2026-01-01T10:00:00Z"}`, isError) + "\n"

	out, err := ExportMarkdown(writeFixture(t, fixture))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestExportMarkdownDefaultKeepsFullResults(t *testing.T) {
	for _, c := range []struct {
		lines   int
		isError bool
	}{{50, false}, {100, true}} {
		if out := exportNumberedResult(t, c.lines, c.isError); strings.Contains(out, "omitted") {
			t.Errorf("%d lines (error=%t) were cut:\n%s", c.lines, c.isError, out)
		}
	}

	wide := strings.Repeat("a", 9000)
	out, err := ExportMarkdown(writeFixture(t, `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","content":"`+wide+`"}]}}`+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, wide) {
		t.Errorf("wide line was cut: %d bytes out", len(out))
	}
}

func TestExportMarkdownDefaultKeepsRepeatedResults(t *testing.T) {
	call := func(id, name string) string {
		return `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"` + id + `","name":"` + name + `","input":{"file_path":"/a"}}]}}` + "\n"
	}
	result := func(id, text string) string {
		return `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"` + id + `","content":"` + text + `"}]}}` + "\n"
	}
	out, err := ExportMarkdown(writeFixture(t, call("1", "Read")+result("1", "same-body")+
		call("2", "Read")+result("2", "same-body")+call("3", "Edit")+result("3", "edit-body")))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "same-body"); n != 2 {
		t.Errorf("repeated body appears %d times, want 2:\n%s", n, out)
	}
	if !strings.Contains(out, "edit-body") {
		t.Errorf("Edit result body is gone:\n%s", out)
	}
}

func TestExportMarkdownToolResultKeepsHeadAndTail(t *testing.T) {
	out := exportNumberedResult(t, 80, false)
	for _, want := range []string{"line 1\n", "line 25\n", "line 56\n", "line 80\n", "... (30 lines omitted)"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q\ngot:\n%s", want, out)
		}
	}
	for _, drop := range []string{"line 26\n", "line 55\n"} {
		if strings.Contains(out, drop) {
			t.Errorf("middle line %q should be omitted\ngot:\n%s", drop, out)
		}
	}
}

func TestExportMarkdownToolResultAtLimitNotCut(t *testing.T) {
	out := exportNumberedResult(t, 50, false)
	if strings.Contains(out, "omitted") {
		t.Errorf("50 lines should not be cut\ngot:\n%s", out)
	}
}

func TestExportMarkdownErrorResultHasLargerCap(t *testing.T) {
	out := exportNumberedResult(t, 100, true)
	if strings.Contains(out, "omitted") {
		t.Errorf("100-line error should not be cut\ngot:\n%s", out)
	}
	out = exportNumberedResult(t, 150, true)
	for _, want := range []string{"line 50\n", "line 101\n", "line 150\n", "... (50 lines omitted)"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q\ngot:\n%s", want, out)
		}
	}
	if strings.Contains(out, "line 51\n") {
		t.Errorf("middle line should be omitted\ngot:\n%s", out)
	}
}

// "aGVsbG8gaW1hZ2U=" decodes to the 11 bytes of "hello image".
const imageBlock = `{"type":"image","source":{"type":"base64","media_type":"image/png","data":"aGVsbG8gaW1hZ2U="}}`

func TestExportMarkdownImages(t *testing.T) {
	t.Parallel()
	const placeholder = "[image: image/png, 11 bytes]"
	toolResult := func(content string) string {
		return `[{"type":"tool_result","tool_use_id":"t1","content":[` + content + `]}]`
	}
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"image-only tool result", toolResult(imageBlock), "**Result:**\n```\n" + placeholder + "\n```"},
		{
			"text and image in order",
			toolResult(`{"type":"text","text":"before"},` + imageBlock + `,{"type":"text","text":"after"}`),
			"before\n" + placeholder + "\nafter",
		},
		{"top-level user image", `[` + imageBlock + `]`, "## User\n\n" + placeholder},
		{
			"empty data",
			toolResult(`{"type":"image","source":{"type":"base64","media_type":"image/png","data":""}}`),
			"[image: image/png, 0 bytes]",
		},
		{"no source", toolResult(`{"type":"image"}`), "[image: unknown media type, 0 bytes]"},
		{
			"data that is not base64",
			toolResult(`{"type":"image","source":{"media_type":"image/png","data":"!!!"}}`),
			"[image: image/png, undecodable data]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			line := `{"type":"user","message":{"role":"user","content":` + tt.content + `}}` + "\n"
			out, err := ExportMarkdown(writeFixture(t, line))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, tt.want) {
				t.Errorf("missing %q\ngot:\n%s", tt.want, out)
			}
			if strings.Contains(out, "aGVsbG8") {
				t.Errorf("base64 data leaked\ngot:\n%s", out)
			}
		})
	}
}

func TestExportMarkdownSidechainMarked(t *testing.T) {
	path := writeFixture(t, fixtureExport)
	out, err := ExportMarkdown(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "## Assistant (subagent)") {
		t.Errorf("sidechain turn not marked\ngot:\n%s", out)
	}
	if !strings.Contains(out, "Subagent response.") {
		t.Errorf("sidechain content missing\ngot:\n%s", out)
	}
}

func TestExportDigest_RepeatMarkerQuotesALineThatFindsTheResult(t *testing.T) {
	export := func(bodies ...string) string {
		var lines []string
		for i, body := range bodies {
			content, _ := json.Marshal(body)
			lines = append(lines, fmt.Sprintf(`{"type":"user","isMeta":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t%d","content":%s}]},"timestamp":"2026-01-01T10:00:0%dZ"}`, i, content, i))
		}
		out, err := ExportDigest(writeFixture(t, strings.Join(lines, "\n")+"\n"), strings.NewReplacer())
		if err != nil {
			t.Fatalf("ExportDigest: %v", err)
		}
		return out
	}
	const marker = "(same output as an earlier result that starts: "

	t.Run("identical JSON quotes the first field line", func(t *testing.T) {
		body := "{\n  \"name\": \"alpha\",\n  \"size\": 3\n}"
		out := export(body, body)
		if want := marker + `"name": "alpha",)`; !strings.Contains(out, want) {
			t.Errorf("want %q in\n%s", want, out)
		}
	})

	t.Run("shared first field line quotes the differing line", func(t *testing.T) {
		a := "{\n  \"kind\": \"x\",\n  \"id\": 1\n}"
		b := "{\n  \"kind\": \"x\",\n  \"id\": 2\n}"
		out := export(a, b, b)
		if want := marker + `"id": 2)`; !strings.Contains(out, want) {
			t.Errorf("want %q in\n%s", want, out)
		}
	})

	t.Run("punctuation only is shown again", func(t *testing.T) {
		out := export("[]", "[]")
		if strings.Contains(out, marker) || strings.Count(out, "[]") != 2 {
			t.Errorf("want [] twice and no marker, got\n%s", out)
		}
	})
}
