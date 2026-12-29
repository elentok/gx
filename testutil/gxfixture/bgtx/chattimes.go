package bgtx

import (
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/transcript"
)

// Subagent of the Design session of the agents-chat-times scenario.
const (
	ChatTimesDesc  = "Survey the chat times"
	chatTimesCall  = "toolu_agent_times"
	chatTimesAgent = "a5c0de71"
)

// days are the local day starts the chat-times lines hang on. Before is the day
// before yesterday, which sits in the previous year on 1 and 2 January: no
// earlier day of the current year exists then.
type days struct{ prevYear, before, yesterday, today time.Time }

func daysOf(now time.Time) days {
	y, m, d := now.In(time.Local).Date()
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.Local) }
	return days{prevYear: at(y-1, time.June, 15), before: at(y, m, d-2), yesterday: at(y, m, d-1), today: at(y, m, d)}
}

// spread is the time of entry i of n today: from 00:00 to now, never after it.
func (d days) spread(now time.Time, i, n int) time.Time {
	return d.today.Add(now.Sub(d.today) * time.Duration(i) / time.Duration(n))
}

// textLine is a text entry; idx numbers the message id of an agent's one.
func textLine(idx int, role, text string) map[string]any {
	msg := map[string]any{"role": role, "content": []any{map[string]any{"type": "text", "text": text}}}
	if role == "assistant" {
		msg["id"] = "msg_times_" + strconv.Itoa(idx)
	}
	return map[string]any{"type": role, "message": msg}
}

// say is a text entry; even i is the person, odd i the agent.
func say(b *Lines, at time.Time, i int, text string) {
	role := "user"
	if i%2 != 0 {
		role = "assistant"
	}
	addAt(b, at, textLine(len(b.entries), role, text))
}

// bashRun is one folded tool call and its result.
func bashRun(b *Lines, at time.Time, id string) {
	addAt(b, at, map[string]any{"type": "assistant", "message": map[string]any{"id": "msg_" + id, "role": "assistant",
		"content": []any{toolUse(id, "Bash", map[string]any{"command": "make test"})}}})
	addAt(b, at, toolResult(id, "ok", nil))
}

// AgentsChatTimes is the Agents chat: 70 entries over four days, so the 60 the
// chat shows start on yesterday while 10 earlier ones are cut. It holds a
// tool run, a compaction, an interrupted turn and one line with no time.
func AgentsChatTimes(b *Lines) {
	d := daysOf(b.now)
	say(b, d.prevYear, 0, "Plan from last year")
	for i := range 9 {
		say(b, d.before.Add(time.Duration(9+i)*time.Hour), i+1, "Earlier message")
	}
	for i := range 28 {
		say(b, d.yesterday.Add(time.Duration(i)*30*time.Minute), i, "Yesterday message")
	}
	bashRun(b, d.yesterday.Add(14*time.Hour), "toolu_times_run")
	addAt(b, d.yesterday.Add(15*time.Hour), map[string]any{"type": "system", "subtype": "compact_boundary"})
	for i := range 28 {
		say(b, d.spread(b.now, i, 30), i, "Today message")
	}
	addAt(b, d.spread(b.now, 29, 30), textLine(len(b.entries), "user", transcript.InterruptedByUserText))
	addUntimed(b, d.spread(b.now, 15, 30), textLine(len(b.entries), "assistant", "A line with no time"))
}

// DesignChatTimes is the Design session: yesterday starts with a tool run that
// launches a finished subagent (whose own lines are timed), and today holds
// one tool run and nothing else.
func DesignChatTimes(b *Lines) {
	d := daysOf(b.now)
	start := d.yesterday.Add(time.Second)
	addAt(b, start, map[string]any{"type": "assistant", "message": map[string]any{"id": "msg_" + chatTimesCall, "role": "assistant",
		"content": []any{toolUse(chatTimesCall, "Agent", map[string]any{"description": ChatTimesDesc, "subagent_type": "Explore", "prompt": ChatTimesDesc + " and report back."})}}})
	addAt(b, start.Add(time.Minute), toolResult(chatTimesCall, "Done.", map[string]any{"status": "completed", "agentId": chatTimesAgent, "resolvedModel": model}))
	say(b, d.yesterday.Add(2*time.Hour), 1, "The survey is done")
	say(b, d.yesterday.Add(3*time.Hour), 0, "Thanks")
	bashRun(b, d.spread(b.now, 1, 2), "toolu_times_today")

	sub := func(at time.Time, m map[string]any) string {
		m["timestamp"] = at.UTC().Format(time.RFC3339Nano)
		return subLine(m)
	}
	file := []string{
		sub(start.Add(5*time.Second), map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": ChatTimesDesc + " and report back."}}),
		sub(start.Add(20*time.Second), map[string]any{"type": "assistant", "message": map[string]any{"id": "msg_t1", "model": model, "role": "assistant",
			"content": []any{map[string]any{"type": "text", "text": "Surveyed."}}, "usage": map[string]any{"input_tokens": 900, "output_tokens": 40}}}),
	}
	base := b.p.Subagents + "/agent-" + chatTimesAgent
	b.file(File{Path: base + ".jsonl", Content: strings.Join(file, "\n") + "\n", Mtime: start.Add(time.Minute)})
	b.file(File{Path: base + ".meta.json", Content: string(metaFor(meta{Description: ChatTimesDesc, ToolUseID: chatTimesCall, SpawnDepth: 1, RequestShape: "foreground", Finished: true})), Mtime: start.Add(time.Minute)})
}

// AgentsChatTimesSeed is the seed func of the chat-times Chat session.
func AgentsChatTimesSeed(now time.Time, p Paths) Seed {
	return chatTimesSeed(now, p, AgentsChatTimes)
}

// DesignChatTimesSeed is the seed func of the chat-times Design session.
func DesignChatTimesSeed(now time.Time, p Paths) Seed {
	seed := chatTimesSeed(now, p, DesignChatTimes)
	seed.Ready = []string{ChatTimesDesc}
	return seed
}

func chatTimesSeed(now time.Time, p Paths, build func(*Lines)) Seed {
	b := NewLines(now, p)
	build(b)
	return b.Seed()
}
