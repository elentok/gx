package bgtx

import (
	"fmt"
	"time"
)

// ClaudeReply is one priced assistant reply of the cost-popover scenario.
type ClaudeReply struct {
	Model                                    string
	Input, Output, CacheRead, Write5, Write1 int
	// NoText leaves only the usage, so a Design's last message stays the one its card reads.
	NoText bool
}

// Line is the transcript line of the reply, one message id per reply.
func (r ClaudeReply) Line(id string, at time.Time) string {
	content := []any{map[string]any{"type": "text", "text": "ok"}}
	if r.NoText {
		content = []any{}
	}
	return jsonLine(map[string]any{
		"type":      "assistant",
		"timestamp": at.UTC().Format(time.RFC3339Nano),
		"uuid":      "cost-" + id,
		"message": map[string]any{
			"id": "msg_" + id, "role": "assistant", "model": r.Model,
			"content": content,
			"usage": map[string]any{
				"input_tokens":                r.Input,
				"output_tokens":               r.Output,
				"cache_read_input_tokens":     r.CacheRead,
				"cache_creation_input_tokens": r.Write5 + r.Write1,
				"cache_creation": map[string]any{
					"ephemeral_5m_input_tokens": r.Write5,
					"ephemeral_1h_input_tokens": r.Write1,
				},
			},
		},
	})
}

// CodexRequest is one Codex model request; Reasoning is a subset of Output.
type CodexRequest struct{ Input, Cached, Output, Reasoning int }

// CodexLines are a rollout's model line and one token_count line per request,
// with running totals.
func CodexLines(model string, at time.Time, reqs []CodexRequest) []string {
	stamp := func(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
	out := []string{fmt.Sprintf(`{"timestamp":%q,"type":"turn_context","payload":{"model":%q}}`, stamp(at), model)}
	var in, cached, outTok, reasoning int
	for i, q := range reqs {
		in, cached, outTok, reasoning = in+q.Input, cached+q.Cached, outTok+q.Output, reasoning+q.Reasoning
		out = append(out, fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{`+
			`"total_token_usage":{"input_tokens":%d,"cached_input_tokens":%d,"cache_write_input_tokens":0,"output_tokens":%d,"reasoning_output_tokens":%d,"total_tokens":%d},`+
			`"last_token_usage":{"input_tokens":%d,"cached_input_tokens":%d,"cache_write_input_tokens":0,"output_tokens":%d,"reasoning_output_tokens":%d,"total_tokens":%d}}}}`,
			stamp(at.Add(time.Duration(i)*time.Second)),
			in, cached, outTok, reasoning, in+outTok,
			q.Input, q.Cached, q.Output, q.Reasoning, q.Input+q.Output))
	}
	return out
}
