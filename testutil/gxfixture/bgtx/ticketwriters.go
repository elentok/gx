package bgtx

import (
	"fmt"
	"strings"
	"time"
)

// The Agent calls of the ticket-writers scenario. The server matches a writer by
// its call description, "writer <number>".
const (
	Writer1Call = "toolu_writer_1"
	Writer2Call = "toolu_writer_2"
	Writer3Call = "toolu_writer_3"

	writerDraftDir = "/.scratch/ticket-drafts/"
)

// TicketWritersShape is three running writer subagents, each with one open call.
var TicketWritersShape = Subagent{
	Build: func(b *Lines) {
		write := func(name string) map[string]any {
			return map[string]any{"file_path": b.p.Session + writerDraftDir + name}
		}
		b.writer(1, 4*minute+12*sec, Writer1Call, "Write", write("05-run-state.md"))
		b.writer(2, 4*minute+7*sec, Writer2Call, "Bash", map[string]any{"command": "gx tickets submit 07-writer-rows.md"})
		b.writer(3, 3*minute+59*sec, Writer3Call, "Write", write("08-list-card.md"))
	},
	Calls: map[string]string{"writer1": Writer1Call, "writer2": Writer2Call, "writer3": Writer3Call},
	Ready: []string{"writer 1", "writer 2", "writer 3"},
}

const ticketWritersRound = "❓ **Q1** - **Where should the per-ticket writing state live?**: " +
	"Ticket 05 stores it in the run folder. That folder is removed when the run ends.\n\n" +
	"```gx-question\ntype: options\nrecommended: b\noptions:\n" +
	"  - id: a\n    label: Keep it in the run folder\n    consequence: Failed writers' tickets are forgotten after the run.\n" +
	"  - id: b\n    label: Store it beside the map\n    consequence: It survives a server restart. One more file to clean up.\n```"

// TicketWritersRound is the main agent's open Grilling round, said after it
// started the writers: the server reads a round from the trailing agent text,
// whatever the session is doing.
func (b *Lines) TicketWritersRound() {
	b.add(2*minute, map[string]any{"type": "assistant", "message": map[string]any{"id": "msg_writers_round",
		"role": "assistant", "content": []any{map[string]any{"type": "text", "text": ticketWritersRound}}}})
}

// writer is a running subagent whose one tool call has no result yet.
func (b *Lines) writer(number int, ago time.Duration, useID, tool string, input map[string]any) {
	file := []string{subAssistant("msg_"+useID, 900, 40, toolUse(useID+"_open", tool, input))}
	b.writerCall(number, ago, useID, false, file)
}

// idleWriter is a running writer whose last tool call, still open, was made
// callAgo before the seed: only a timed line gives the writer a last call time.
func (b *Lines) idleWriter(number int, ago, callAgo time.Duration, useID string) {
	b.writerCall(number, ago, useID, false, []string{subLine(map[string]any{"type": "assistant", "timestamp": b.when(callAgo).UTC().Format(time.RFC3339Nano),
		"message": map[string]any{"id": "msg_" + useID, "model": model, "role": "assistant",
			"content": []any{toolUse(useID+"_open", "Bash", map[string]any{"command": "make verify"})},
			"usage":   map[string]any{"input_tokens": 900, "output_tokens": 40}}})})
}

// endedWriter is a writer whose Agent call returned after it ran for ran, with no
// outcome. finished marks its meta.json, as a writer that reported does.
func (b *Lines) endedWriter(number int, ago, ran time.Duration, useID string, finished bool) {
	id := b.writerCall(number, ago, useID, finished, surveyFile())
	b.result(ago-ran, useID, "The writer returned.", map[string]any{"status": "completed", "agentId": id, "resolvedModel": model})
}

// writerCall is the Agent call and files of one writer spawn, and its agent id.
// The id comes from the call, so a retry of a number keeps its own files.
func (b *Lines) writerCall(number int, ago time.Duration, useID string, finished bool, file []string) string {
	id := "a5ub-" + useID
	b.subagentCall(ago, useID, id, fmt.Sprintf("writer %d", number), finished, file, useID+"-file", useID+"-meta")
	return id
}

// TicketWritersFailedShape is writer 1 still running, writer 2 ended with tickets
// not handed in and writer 3 finished.
var TicketWritersFailedShape = Subagent{
	Build: func(b *Lines) {
		b.writer(1, 8*minute+41*sec, Writer1Call, "Write", map[string]any{"file_path": b.p.Session + writerDraftDir + "13-skill-text.md"})
		b.endedWriter(2, 8*minute, 6*minute+28*sec, Writer2Call, false)
		b.endedWriter(3, 8*minute+30*sec, 7*minute+44*sec, Writer3Call, true)
	},
	Calls: map[string]string{"writer1": Writer1Call, "writer2": Writer2Call, "writer3": Writer3Call},
	Ready: []string{"writer 1", "writer 2", "writer 3"},
}

// TicketWritersPublishedShape is three writers that all finished.
var TicketWritersPublishedShape = Subagent{
	Build: func(b *Lines) {
		b.endedWriter(1, 12*minute, 11*minute+2*sec, Writer1Call, true)
		b.endedWriter(2, 11*minute+30*sec, 9*minute+58*sec, Writer2Call, true)
		b.endedWriter(3, 11*minute, 7*minute+44*sec, Writer3Call, true)
	},
	Calls: map[string]string{"writer1": Writer1Call, "writer2": Writer2Call, "writer3": Writer3Call},
	Ready: []string{"writer 1", "writer 2", "writer 3"},
}

// TicketWritersMainShape is no writer subagent: the main session writes the
// tickets itself, with one open call.
var TicketWritersMainShape = Subagent{
	Build: func(b *Lines) {
		b.use(8*sec, "toolu_main_write", "Write", map[string]any{"file_path": b.p.Session + writerDraftDir + "02-writer-split.md"})
	},
	Ready: []string{"02-writer-split.md"},
}

// Writer2RetryCall is the second spawn of writer 2 in the waiting shape.
const Writer2RetryCall = "toolu_writer_2_retry"

// TicketWritersWaitingShape is writer 1 silent for a long time, writer 2 spawned
// again after its first run ended, and no spawn for writer 3.
var TicketWritersWaitingShape = Subagent{
	Build: func(b *Lines) {
		b.idleWriter(1, 35*minute, 30*minute, Writer1Call)
		b.endedWriter(2, 25*minute, 5*minute, Writer2Call, false)
		b.idleWriter(2, 15*minute, 10*minute, Writer2RetryCall)
	},
	Calls: map[string]string{"writer1": Writer1Call, "writer2": Writer2RetryCall, "writer2_first": Writer2Call},
	Ready: []string{"writer 1", "writer 2"},
}

// TicketWritersCodexShape is a Codex parent: writers 1 to 3 running (writer 3
// reopened by a follow-up task), no spawn for writer 4, writer 5 finished,
// writer 6 stopped and writer 7's spawn refused.
var TicketWritersCodexShape = Subagent{
	Codex: true,
	Build: func(b *Lines) {
		b.codexWriter(1, 9*minute, "task_started")
		b.codexWriter(2, 8*minute, "task_started")
		b.codexWriter(3, 7*minute, "task_started", "task_complete", "task_started")
		b.codexWriter(5, 6*minute, "task_started", "task_complete")
		b.codexWriter(6, 5*minute, "task_started", "turn_aborted")
		refused := codexWriterCall(7)
		b.fnCall(4*minute, refused, "spawn_agent", jsonLine(map[string]any{"task_name": "writer_7", "message": "Write your tickets."}))
		b.fnOut(4*minute-sec, refused, "collab spawn failed: agent thread limit reached")
	},
	Calls: map[string]string{
		"writer1": codexWriterCall(1), "writer2": codexWriterCall(2), "writer3": codexWriterCall(3),
		"writer5": codexWriterCall(5), "writer6": codexWriterCall(6), "writer7": codexWriterCall(7),
	},
	Version: CodexSubVersion,
	Tasks:   6,
	Linked:  true,
}

func codexWriterCall(number int) string { return fmt.Sprintf("cxsp-writer-%d", number) }

// codexWriter spawns writer_<number> and writes its child rollout: one turn event
// per entry of turns, and one tool call after the first.
func (b *Lines) codexWriter(number int, ago time.Duration, turns ...string) {
	thread := fmt.Sprintf("00000000-0000-4000-8000-0000000001%02d", number)
	b.codexSpawn(ago, codexWriterCall(number), fmt.Sprintf("writer_%d", number), thread, true)
	var lines []string
	// The server reads a child's own lines by the ordinal each one carries.
	line := func(at time.Duration, typ string, payload map[string]any) string {
		return jsonLine(map[string]any{"timestamp": b.when(at).UTC().Format(time.RFC3339Nano), "ordinal": len(lines), "type": typ, "payload": payload})
	}
	lines = append(lines, line(ago, "session_meta", map[string]any{"id": thread, "cli_version": CodexSubVersion, "agent_path": fmt.Sprintf("/root/writer_%d", number)}))
	for i, turn := range turns {
		at := ago - time.Duration(i+1)*20*sec
		payload := map[string]any{"type": turn}
		if turn == "turn_aborted" {
			payload["reason"] = "interrupted"
		}
		lines = append(lines, line(at, "event_msg", payload))
		if i == 0 {
			lines = append(lines, line(at-sec, "response_item", map[string]any{"type": "function_call", "name": "exec_command",
				"call_id": "cxw-open", "arguments": jsonLine(map[string]any{"cmd": "gx tickets draft submit"})}))
		}
	}
	b.file(File{Path: b.p.Rollouts + "/rollout-2026-01-01T00-00-00-" + thread + ".jsonl", Content: strings.Join(lines, "\n") + "\n"})
}
