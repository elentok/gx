package bgtx

const chatQuestionsRound = "❓ **Q1** - **Where should the retry live?**: The upload can fail halfway.\n\n" +
	"```gx-question\ntype: options\nrecommended: a\noptions:\n  - id: a\n    label: In the client\n  - id: b\n    label: In the server\n```\n\n---\n\n" +
	"❓ **Q2** - **Keep the old endpoint?**: Two scripts still call it.\n\n" +
	"```gx-question\ntype: yes-no\nrecommended: yes\nyes: The scripts keep working.\nno: The scripts must move first.\n```"

// ChatQuestions seeds one running background shell, then a Grilling round as the
// last agent text.
func ChatQuestions(b *Lines) {
	b.shell(minute, "toolu_chat_watch", "bchat0001", "make watch", "watching\n", 20*sec)
	b.add(10*sec, map[string]any{"type": "assistant", "message": map[string]any{"id": "msg_chat_round",
		"role": "assistant", "content": []any{map[string]any{"type": "text", "text": chatQuestionsRound}}}})
}
