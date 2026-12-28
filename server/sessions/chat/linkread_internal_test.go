package chat

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire/chatlink"
)

func bare(urls ...string) []chatlink.Link {
	out := []chatlink.Link{}
	for _, u := range urls {
		out = append(out, chatlink.Link{URL: u})
	}
	return out
}

func labelled(label, url string) chatlink.Link { return chatlink.Link{URL: url, Label: label} }

func TestRead_SubagentPageLinksAreAnEmptyList(t *testing.T) {
	t.Parallel()
	f := plainChat(newClaudeFixture(t))
	// No transcript: the call's page reads as gone, not as unknown.
	_, body := f.getQuery(t, "/v1/sessions/chat", "subagent=x")
	var got struct{ Links json.RawMessage }
	if err := json.Unmarshal(body, &got); err != nil || string(got.Links) != "[]" {
		t.Errorf("links = %s (%v), want []; body %s", got.Links, err, body)
	}
}

// plainChat makes the fixture's session one that has links.
func plainChat(f *readFixture) *readFixture {
	f.src.meta.Flow = FlowRef{}
	f.src.meta.PlainChat = true
	return f
}

func TestRead_ListsLinksOfTheWholeConversation(t *testing.T) {
	t.Parallel()
	lines := []string{
		personPrompt("p0", "start from https://old.dev"),
		personPrompt("c1", "<command-name>/review</command-name><command-args>https://arg.dev</command-args>"),
		personPrompt("o1", "<local-command-stdout>https://output.dev</local-command-stdout>"),
		strings.Replace(personPrompt("s1", "https://summary.dev"), `"type":"user"`, `"type":"user","isCompactSummary":true`, 1),
		strings.Replace(assistantText("sc", "https://sidechain.dev"), `"type":"assistant"`, `"type":"assistant","isSidechain":true`, 1),
	}
	for i := range maxChatMessages {
		lines = append(lines, assistantText(fmt.Sprintf("a%d", i), "filler"))
	}
	f := plainChat(newClaudeFixture(t))
	writeLines(t, f.path, lines...)
	got := f.chat(t, "/v1/sessions/chat")
	if !got.Truncated {
		t.Fatal("the first message is not beyond the cap")
	}
	if want := bare("https://arg.dev", "https://old.dev"); !reflect.DeepEqual(got.Links, want) {
		t.Errorf("links = %+v, want %+v", got.Links, want)
	}
}

func TestRead_ArchivedRolloutListsLinks(t *testing.T) {
	t.Parallel()
	f := plainChat(newCodexFixture(t))
	writeZstd(t, f.path,
		archivedRollout[0],
		`{"timestamp":"2026-01-01T10:00:01Z","ordinal":1,"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"see [docs](https://docs.dev)"}]}}`)
	got := f.chat(t, "/v1/sessions/chat/archive")
	if want := []chatlink.Link{labelled("docs", "https://docs.dev")}; !reflect.DeepEqual(got.Links, want) {
		t.Errorf("links = %+v, want %+v", got.Links, want)
	}
}

func TestRead_LinksAreAnEmptyList(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*Meta){
		"not a plain chat": func(m *Meta) { m.PlainChat = false },
		"unsupported":      func(m *Meta) { m.Harness = "fake" },
		"no transcript":    func(m *Meta) { m.ConversationID = "none" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := plainChat(newClaudeFixture(t))
			writeLines(t, f.path, personPrompt("p", "https://a.dev"))
			change(&f.src.meta)
			_, body := f.get(t, "/v1/sessions/chat")
			var got struct{ Links json.RawMessage }
			if err := json.Unmarshal(body, &got); err != nil || string(got.Links) != "[]" {
				t.Errorf("links = %s (%v), want []; body %s", got.Links, err, body)
			}
		})
	}
}
