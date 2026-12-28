package linkparse

import (
	"reflect"
	"testing"

	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/elentok/gx/transcript"
)

func says(text string) transcript.ChatMessage {
	return transcript.ChatMessage{Role: transcript.ChatRoleAgent, Kind: transcript.ChatKindText, Text: text}
}

func bare(urls ...string) []chatlink.Link {
	out := []chatlink.Link{}
	for _, u := range urls {
		out = append(out, chatlink.Link{URL: u})
	}
	return out
}

func labelled(label, url string) chatlink.Link { return chatlink.Link{URL: url, Label: label} }

func TestLinks(t *testing.T) {
	t.Parallel()
	const a, b = "https://a.dev/x", "http://b.dev/y"
	of := func(kind, role, text string) transcript.ChatMessage {
		return transcript.ChatMessage{Role: role, Kind: kind, Text: text}
	}
	for _, tc := range []struct {
		name string
		msgs []transcript.ChatMessage
		want []chatlink.Link
	}{
		{"no address", []transcript.ChatMessage{says("nothing here, http:// alone")}, bare()},
		{"bare", []transcript.ChatMessage{says("see " + a)}, bare(a)},
		{"markdown label", []transcript.ChatMessage{says("see [The PR](" + a + ").")}, []chatlink.Link{labelled("The PR", a)}},
		{"label with brackets", []transcript.ChatMessage{says("[fix [1]](" + a + ")")}, []chatlink.Link{labelled("fix [1]", a)}},
		{"markdown keeps the exact destination", []transcript.ChatMessage{says("[dot](" + a + ".)")}, []chatlink.Link{labelled("dot", a+".")}},
		{"label that is the address", []transcript.ChatMessage{says("[" + a + "](" + a + ")")}, []chatlink.Link{labelled(a, a)}},
		{"trailing punctuation", []transcript.ChatMessage{says(a + ". " + b + "?! **https://c.dev** 'https://d.dev';")},
			bare("https://d.dev", "https://c.dev", b, a)},
		{"balanced brackets", []transcript.ChatMessage{says("(see https://w.dev/A_(b)) [https://x.dev/[1]] {https://y.dev/{z}}.")},
			bare("https://y.dev/{z}", "https://x.dev/[1]", "https://w.dev/A_(b)")},
		{"inside code", []transcript.ChatMessage{says("`" + a + "`\n```sh\ncurl \"" + b + "\"\n```")}, bare(b, a)},
		{"angle brackets and query", []transcript.ChatMessage{says("<https://q.dev/?a=1&b=2#f>")}, bare("https://q.dev/?a=1&b=2#f")},
		{"other schemes", []transcript.ChatMessage{says("ftp://f.dev file:///tmp/x mailto:p@q.dev git+https://g.dev ssh://h.dev www.i.dev")}, bare()},
		{"later bare mention keeps the label", []transcript.ChatMessage{says("[one](" + a + ")"), says(b), says(a)},
			[]chatlink.Link{labelled("one", a), {URL: b}}},
		{"newest label wins", []transcript.ChatMessage{says("[one](" + a + ")"), says("[two](" + a + ")")},
			[]chatlink.Link{labelled("two", a)}},
		{"later position in a message is newer", []transcript.ChatMessage{says(a + " " + b + " " + a)}, bare(a, b)},
		{"person prompt and command", []transcript.ChatMessage{
			of(transcript.ChatKindPrompt, transcript.ChatRolePerson, a),
			of(transcript.ChatKindCommand, transcript.ChatRolePerson, "/review "+b),
		}, bare(b, a)},
		{"excluded kinds", []transcript.ChatMessage{
			of(transcript.ChatKindOutput, transcript.ChatRoleAgent, a),
			of(transcript.ChatKindTools, transcript.ChatRoleAgent, a),
			of(transcript.ChatKindCompacted, "", a),
			of(transcript.ChatKindInterrupted, "", a),
			{Role: transcript.ChatRoleAgent, Kind: transcript.ChatKindTools, LastTool: a, Calls: []string{"Bash: curl " + b}},
		}, bare()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := Links(tc.msgs); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Links = %+v, want %+v", got, tc.want)
			}
		})
	}
}
