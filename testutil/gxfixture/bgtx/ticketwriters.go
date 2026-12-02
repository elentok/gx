package bgtx

import (
	"fmt"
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
	id := fmt.Sprintf("a5ubw%03d", number)
	file := []string{subAssistant("msg_"+useID, 900, 40, toolUse(useID+"_open", tool, input))}
	key := fmt.Sprintf("writer%d-", number)
	b.subagentCall(ago, useID, id, fmt.Sprintf("writer %d", number), false, file, key+"file", key+"meta")
}
