package designstats_test

import (
	"encoding/json"
	"math"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/designstats"
	"github.com/elentok/gx/tickets/schema"
)

// seedMap writes the map's files and returns its directory.
func seedMap(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), []byte(content))
	}
	return dir
}

const progressName = "drafts/manifest.progress.json"

func assertJSON(t *testing.T, name string, got any, want string) {
	t.Helper()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != want {
		t.Errorf("%s = %s\nwant %s", name, raw, want)
	}
}

// assertWriter compares one entry, its cost as a count of requests.
func assertWriter(t *testing.T, got schema.DesignWriterStat, writer, tickets, seconds, requests int, requestCost float64, peak, toolCalls int) {
	t.Helper()
	if got.Cost == nil || math.Abs(*got.Cost-float64(requests)*requestCost) > 1e-9 {
		t.Errorf("writer %d cost = %v, want %d requests", writer, got.Cost, requests)
	}
	got.Cost = nil
	assertJSON(t, "writer", got, string(marshal(t, schema.DesignWriterStat{
		Writer: writer, Tickets: &tickets, Seconds: &seconds, PeakContext: &peak, ToolCalls: &toolCalls,
	})))
}

func TestMeasure_WritersAndFaultsOfAClaudeDesign(t *testing.T) {
	t.Parallel()
	homes := newHomes(t)
	seedRecord(t, homes, "main", "demo:shiny")
	main := writeTranscript(t, filepath.Join(homes.Claude, ".claude", "projects", "p", "main.jsonl"),
		prompt(0),
		response(10, "m1", call("s1", "SendMessage", line{"to": "spec1", "message": "redraft"})),
		result(11, "s1"),
		// After the review starts, a message amends the spec: not a redraft.
		response(60, "m2", call("s2", "SendMessage", line{"to": "spec1", "message": "amend"})),
		result(61, "s2"),
		response(500, "m3"),
	)
	writeSubagent(t, main, "agent-spec1", "Draft the spec", prompt(5), response(8, "s1m"))
	writeSubagent(t, main, "agent-rev", "Review the spec", prompt(50), response(55, "r1m"))
	writeSubagent(t, main, "agent-w1", "writer 1",
		prompt(100), response(110, "w1a", bash("c1", "ls"), bash("c2", "ls")), result(120, "c1"), result(121, "c2"))
	// The retry of writer 1, which repeats a message and a call of the first run.
	writeSubagent(t, main, "agent-w1b", "writer 1",
		prompt(200), response(210, "w1a", bash("c1", "ls")), response(220, "w1b", bash("c3", "ls")), result(230, "c3"))
	writeSubagent(t, main, "agent-w2", "writer 2", prompt(300), response(340, "w2a"))
	mapDir := seedMap(t, map[string]string{
		progressName: `{"refusals":3,"tickets":[
			{"slug":"a","writer":1,"state":"written","tries":[1,1]},
			{"slug":"b","writer":0,"state":"written","tries":[1,1]},
			{"slug":"c","writer":2,"state":"waiting","tries":[2]},
			{"slug":"d","writer":0,"state":"written"}]}`,
		"ticket.md": "---\nstatus: open\n---\n\n## Review findings\n\n" +
			"- [x] One thing\n  fixed (stories/scope changed)\n- [ ] Another\n\n## Re-review findings\n\n- [x] No findings\n",
		"claim-check/pass-1.md": "## C1: verified\n\n## C2: wrong\n\n## C3: not verified\n",
		"claim-check/pass-2.md": "## C4: wrong\n",
	})

	got, err := designstats.Measure(homes, "demo", "shiny", mapDir)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Writers) != 2 {
		t.Fatalf("writers = %+v, want one entry for 1 and for 2", got.Writers)
	}
	// Both runs of writer 1: 20 and 30 seconds, messages w1a and w1b once each.
	assertWriter(t, got.Writers[0], 1, 2, 51, 2, responseCost, 1500, 3)
	assertWriter(t, got.Writers[1], 2, 1, 40, 1, responseCost, 1500, 0)
	// Writer 1: both tries failed. Writer 2: its one try did.
	assertJSON(t, "faults", got.Faults, `{"failed_writers":3,"restarted_writers":1,"refused_hand_ins":3,`+
		`"spec_redrafts":1,"review_findings":2,"scope_findings":1,"wrong_claims":2}`)
}

func TestMeasure_FaultsWithoutASourceAreAbsentAndMeasuredZerosStay(t *testing.T) {
	t.Parallel()
	homes := newHomes(t)

	bare, err := designstats.Measure(homes, "demo", "shiny", seedMap(t, map[string]string{"ticket.md": "## Notes\n"}))
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "faults", bare.Faults, `{}`)
	assertJSON(t, "writers", bare.Writers, `null`)

	seedRecord(t, homes, "main", "demo:shiny")
	main := writeTranscript(t, filepath.Join(homes.Claude, ".claude", "projects", "p", "main.jsonl"), prompt(0), response(500, "m1"))
	writeSubagent(t, main, "agent-spec1", "Draft the spec", prompt(5), response(8, "s1m"))
	zero, err := designstats.Measure(homes, "demo", "shiny", seedMap(t, map[string]string{
		progressName:            `{"refusals":0,"tickets":[{"slug":"a","writer":0,"state":"written"}]}`,
		"ticket.md":             "## Review findings\n\n- [x] No findings\n",
		"claim-check/pass-1.md": "## C1: verified\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "faults", zero.Faults, `{"failed_writers":0,"restarted_writers":0,"refused_hand_ins":0,`+
		`"spec_redrafts":0,"review_findings":0,"scope_findings":0,"wrong_claims":0}`)
}

func TestMeasure_WritersAndRedraftsOfACodexDesign(t *testing.T) {
	t.Parallel()
	homes := newCodexHomes(t)
	seedRecord(t, homes, "main-thread", "demo:shiny")
	writeRollout(t, homes.Codex, "sessions", "main-thread",
		meta("main-thread", otherCwd, nil),
		turnContext(),
		event(0, "task_started"),
		command(1, 2, "gx agent step spec"),
		codexLine(20, "response_item", line{
			"type": "function_call", "name": "followup_task", "call_id": "f1",
			"arguments": `{"target":"/root/spec_writer","message":"redraft"}`,
		}),
		tokenCount(500, 1),
	)
	writeRollout(t, homes.Codex, "sessions", "spec-thread",
		child("spec-thread", "main-thread", "spec_writer"), turnContext(), event(5, "task_started"), tokenCount(10, 1))
	writeRollout(t, homes.Codex, "sessions", "w1",
		child("w1", "main-thread", "writer_1"), turnContext(), event(100, "task_started"),
		codexLine(105, "response_item", line{"type": "function_call", "name": "exec_command", "call_id": "c1"}),
		codexLine(106, "response_item", line{"type": "custom_tool_call", "name": "apply_patch", "call_id": "c2"}),
		tokenCount(110, 1))
	writeRollout(t, homes.Codex, "sessions", "w1-retry",
		child("w1-retry", "main-thread", "writer_1_2"), turnContext(), event(200, "task_started"), tokenCount(230, 1))

	got, err := designstats.Measure(homes, "demo", "shiny", seedMap(t, map[string]string{
		progressName: `{"tickets":[{"slug":"a","writer":1,"state":"written"},{"slug":"b","writer":1,"state":"written"}]}`,
	}))
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Writers) != 1 {
		t.Fatalf("writers = %+v, want one entry for writer 1", got.Writers)
	}
	assertWriter(t, got.Writers[0], 1, 2, 40, 2, codexCost, 1000, 2)
	assertJSON(t, "faults", got.Faults, `{"failed_writers":0,"restarted_writers":0,"spec_redrafts":1}`)
}
