package inlineflows_test

import (
	"image"
	_ "image/png"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/closedchat"
	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/transcript"
)

func TestMain(m *testing.M) {
	os.Exit(fixturetest.Run(m, nil))
}

// chats reads the fixture's sessions and their chats by name.
type chats struct {
	t      *testing.T
	client *apiclient.Client
	byName map[string]wire.SessionInfo
}

func readChats(t *testing.T, r *fixturetest.Running) chats {
	t.Helper()
	c := chats{t: t, client: apiclient.New(r.Socket), byName: map[string]wire.SessionInfo{}}
	list, err := c.client.Sessions.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		c.byName[s.Name] = s
	}
	return c
}

func (c chats) messages(name string) []wire.SessionChatMessage {
	c.t.Helper()
	s, ok := c.byName[name]
	if !ok {
		c.t.Fatalf("no chat %q in %v", name, c.byName)
	}
	chat, err := c.client.Sessions.Chat(c.t.Context(), s.ID)
	if err != nil {
		c.t.Fatal(err)
	}
	if chat.Truncated {
		c.t.Errorf("%q is truncated", name)
	}
	return chat.Messages
}

// replies are the texts of the chat's agent messages.
func replies(messages []wire.SessionChatMessage) (texts []string) {
	for _, m := range messages {
		if m.Role == transcript.ChatRoleAgent && m.Kind == "text" {
			texts = append(texts, m.Text)
		}
	}
	return texts
}

func person(messages []wire.SessionChatMessage) string {
	var texts []string
	for _, m := range messages {
		if m.Role == transcript.ChatRolePerson {
			texts = append(texts, m.Text)
		}
	}
	return strings.Join(texts, "\n")
}

func checkImages(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			t.Error(err)
			continue
		}
		defer f.Close()
		if _, _, err := image.Decode(f); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func checkBroken(t *testing.T, path string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, _, err := image.Decode(f); err == nil {
		t.Errorf("%s decodes as an image", path)
	}
}

func checkHas(t *testing.T, form, text, want string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Errorf("%s: %q is missing", form, want)
	}
}

func TestInlineImagesDefault(t *testing.T) {
	t.Parallel()
	r := fixturetest.Start(t, "inline-images")
	c := readChats(t, r)

	for _, chat := range []struct {
		name, person string
		reply        []string
	}{
		{"one picture", "Can you make the settings page calmer?",
			[]string{"I moved the save button into the header", "`shots/settings-desktop.png`"}},
		{"several pictures", "Show me every page you changed",
			[]string{"`shots/settings-desktop.png`", "`shots/epics-desktop.png`", "`shots/settings-phone.png`", "`shots/epics-phone.png`", "`shots/before.png`"}},
		{"odd shapes", "Do you have the diagram and the icon?",
			[]string{"[the diagram](shots/flow.svg)", "`shots/icon.png`", "`shots/timeline.png`"}},
		{"no picture", "Is the export ready?",
			[]string{"`shots/slow.png`", "`shots/broken.png`"}},
	} {
		messages := c.messages(chat.name)
		checkHas(t, chat.name, person(messages), chat.person)
		text := strings.Join(replies(messages), "\n")
		for _, want := range chat.reply {
			checkHas(t, chat.name, text, want)
		}
	}
	if len(c.byName) != 4 {
		t.Errorf("chats = %v, want 4", c.byName)
	}

	shots := filepath.Join(r.Repo(), "shots")
	checkImages(t, shots, "settings-desktop.png", "epics-desktop.png", "settings-phone.png",
		"epics-phone.png", "before.png", "slow.png", "icon.png", "timeline.png")
	checkBroken(t, filepath.Join(shots, "broken.png"))
	if _, err := os.Stat(filepath.Join(shots, "flow.svg")); err != nil {
		t.Error(err)
	}
}

func TestInlineImagesCases(t *testing.T) {
	t.Parallel()
	r := fixturetest.StartWith(t, "inline-images", nil, "--shape", "cases")
	c := readChats(t, r)
	shots := filepath.Join(r.Repo(), "shots")
	// The path inside the link is escaped as the web UI's viewerLink does it.
	var segments []string
	for s := range strings.SplitSeq(filepath.Join(shots, "epics-phone.png"), "/") {
		segments = append(segments, url.PathEscape(s))
	}
	viewer := r.WebURL + "#/files" + strings.Join(segments, "/")

	messages := c.messages("naming forms")
	texts := replies(messages)
	all := strings.Join(texts, "\n")
	for form, want := range map[string]string{
		"plain path":            "The new page is shots/settings-desktop.png now",
		"inline code":           "`shots/epics-desktop.png`",
		"markdown link":         "[the phone page](shots/settings-phone.png)",
		"viewer link":           viewer,
		"line suffix":           "shots/before.png:12",
		"heading":               "## Changes to shots/icon.png",
		"table":                 "| shots/timeline.png |",
		"blockquote":            "> See shots/flow.svg",
		"list":                  "- shots/slow.png",
		"relative image":        "![relative](shots/epics-desktop.png)",
		"home image":            "![home](~/pictures/home-shot.png)",
		"missing local image":   "![missing](shots/missing-image.png)",
		"image inside a link":   "[![linked](shots/icon.png)](https://example.com/page)",
		"remote image with alt": "![A remote chart](https://example.com/chart.png)",
		"remote image no alt":   "![](https://example.com/plain.png)",
		"host link":             "[mirror](//cdn.example.com/shot.png)",
		"code block":            "```\ncp shots/in-code.png .\n```",
		"missing file":          "shots/nope.png",
		"broken file":           "shots/broken.png",
	} {
		checkHas(t, form, all, want)
	}
	if i := slices.IndexFunc(texts, func(s string) bool { return strings.Count(s, "shots/twice.png") == 2 }); i < 0 ||
		!strings.Contains(strings.Join(texts[i+1:], "\n"), "shots/twice.png") {
		t.Errorf("twice.png is not named twice in one reply and again later: %q", texts)
	}
	checkHas(t, "person message", person(messages), "shots/person.png")
	if !slices.ContainsFunc(messages, func(m wire.SessionChatMessage) bool {
		return slices.ContainsFunc(m.Calls, func(call string) bool { return strings.Contains(call, "tool-call.png") })
	}) {
		t.Errorf("no tool call names tool-call.png: %+v", messages)
	}

	checkImages(t, shots, "settings-desktop.png", "epics-desktop.png", "settings-phone.png", "epics-phone.png",
		"before.png", "icon.png", "timeline.png", "slow.png", "twice.png", "person.png", "tool-call.png",
		"long-first.png", "long-second.png")
	checkImages(t, filepath.Join(r.Home(), "pictures"), "home-shot.png")
	checkBroken(t, filepath.Join(shots, "broken.png"))
	for _, name := range []string{"nope.png", "missing-image.png"} {
		if _, err := os.Stat(filepath.Join(shots, name)); !os.IsNotExist(err) {
			t.Errorf("%s: stat = %v, want not exist", name, err)
		}
	}

	design := c.byName["picture design"]
	if !design.Design || design.FlowKey != "demo:picture-design" {
		t.Errorf("picture design is not the Design chat of demo:picture-design: %+v", design)
	}
	if got := replies(c.messages("picture design")); !slices.Equal(got, texts) {
		t.Errorf("design replies = %q, want %q", got, texts)
	}

	ticket, err := c.client.Reads.Detail(t.Context(), "demo:picture-ticket/01")
	if err != nil {
		t.Fatal(err)
	}
	checkHas(t, "ticket", ticket.Body, "shots/settings-desktop.png")

	broken := strings.Join(replies(c.messages("broken among good")), "\n")
	first, middle, last := strings.Index(broken, "shots/settings-desktop.png"),
		strings.Index(broken, "shots/broken.png"), strings.Index(broken, "shots/epics-desktop.png")
	if first < 0 || middle < first || last < middle {
		t.Errorf("broken among good = %q, want the broken image between two good ones", broken)
	}

	long := replies(c.messages("long"))
	if len(long) < 30 {
		t.Fatalf("long has %d replies", len(long))
	}
	checkHas(t, "long", long[0], "shots/long-first.png")
	checkHas(t, "long", long[0], "shots/long-second.png")
	if strings.Contains(strings.Join(long[1:], "\n"), "shots/") {
		t.Errorf("long names a file after its first reply")
	}
	for _, name := range []string{"naming forms", "picture design", "broken among good"} {
		if strings.Contains(strings.Join(replies(c.messages(name)), "\n"), "long-") {
			t.Errorf("%q names a file of long", name)
		}
	}

	checkReports(t, r, c)
	checkClosed(t, c, shots, viewer)
}

func checkReports(t *testing.T, r *fixturetest.Running, c chats) {
	t.Helper()
	s, ok := c.byName["reports"]
	if !ok {
		t.Fatalf("no chat %q in %v", "reports", c.byName)
	}
	handback, err := c.client.Sessions.ChatSubagent(t.Context(), s.ID, bgtx.SubFinishedCall)
	if err != nil {
		t.Fatal(err)
	}
	if handback.Subagent == nil {
		t.Fatalf("no subagent head: %+v", handback)
	}
	checkHas(t, "handback report", handback.Subagent.Result, "`shots/settings-desktop.png`")
	checkHas(t, "handback code block", handback.Subagent.Result, "```\ncp shots/epics-desktop.png .\n```")

	raw, err := os.ReadFile(r.TaskFiles[bgtx.SubMarkedFileKey])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), transcript.SubagentHandbackTool) {
		t.Errorf("the second subagent has a handback:\n%s", raw)
	}
	unreported, err := c.client.Sessions.ChatSubagent(t.Context(), s.ID, bgtx.SubMarkedCall)
	if err != nil {
		t.Fatal(err)
	}
	texts := replies(unreported.Messages)
	if len(texts) == 0 {
		t.Fatalf("the second subagent has no message: %+v", unreported.Messages)
	}
	checkHas(t, "last message", texts[len(texts)-1], "`shots/settings-phone.png`")
}

func checkClosed(t *testing.T, c chats, shots, viewer string) {
	t.Helper()
	list, err := c.client.Sessions.Closed(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	for name, gone := range map[string]bool{"closed pictures": false, "closed gone folder": true} {
		if !slices.ContainsFunc(list, func(chat closedchat.Chat) bool {
			return chat.Title == name && chat.State == closedchat.ChatStateStopped
		}) {
			t.Errorf("%q is not listed as stopped: %+v", name, list)
		}
		messages := c.messages(name)
		reply := strings.Join(replies(messages), "\n")
		checkHas(t, name+" relative path", reply, "`shots/settings-desktop.png`")
		checkHas(t, name+" absolute path", reply, filepath.Join(shots, "epics-desktop.png"))
		checkHas(t, name+" viewer link", reply, viewer)
		checkHas(t, name+" person message", person(messages), "shots/person.png")
		if _, err := os.Stat(c.byName[name].Dir); os.IsNotExist(err) != gone {
			t.Errorf("%q folder %s: stat = %v, want gone = %v", name, c.byName[name].Dir, err, gone)
		}
	}
	// The relative image of "closed pictures" resolves in its folder.
	checkImages(t, c.byName["closed pictures"].Dir, filepath.Join("shots", "settings-desktop.png"))
}
