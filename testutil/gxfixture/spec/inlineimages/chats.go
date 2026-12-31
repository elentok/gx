package inlineimages

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/testutil/gxfixture/output"
)

// message is one transcript line.
type message struct {
	role    string
	content any
}

func ask(text string) message { return message{"user", text} }

func say(text string) message {
	return message{"assistant", []map[string]any{{"type": "text", "text": text}}}
}

// readCall is a finished Read of path: an unanswered call would show as running.
func readCall(path string) []message {
	const id = "toolu_inline_images"
	return []message{
		{"assistant", []map[string]any{{"type": "tool_use", "id": id, "name": "Read", "input": map[string]any{"file_path": path}}}},
		{"user", []map[string]any{{"type": "tool_result", "tool_use_id": id, "content": "read"}}},
	}
}

// defaultChats are the default shape's chats by session name.
var defaultChats = map[string][]message{
	"one picture": {
		ask("Can you make the settings page calmer?"),
		say("I moved the save button into the header and removed the second border. The new page is in `shots/settings-desktop.png`.\n\nThe tests pass. The header now stays in place while the list scrolls, so the button is always in reach."),
	},
	"several pictures": {
		ask("Show me every page you changed"),
		say("I changed four pages:\n\n- Settings: `shots/settings-desktop.png`\n- Epics: `shots/epics-desktop.png`\n- Settings on a phone: `shots/settings-phone.png`\n- Epics on a phone: `shots/epics-phone.png`\n- The old settings page, to compare: `shots/before.png`\n\nThe phone pages use one column. Nothing else moved."),
	},
	"odd shapes": {
		ask("Do you have the diagram and the icon?"),
		say("The flow is in [the diagram](shots/flow.svg). It has no background of its own.\n\nThe new icon is `shots/icon.png`, and the timeline strip is `shots/timeline.png`."),
	},
	"no picture": {
		ask("Is the export ready?"),
		say("The first export is `shots/slow.png`.\n\nThe second one is `shots/broken.png`. I can run it again if you need it."),
	},
}

// longReplies is enough text after the first reply to push it off screen on a
// desktop and on a phone, and few enough that the chat read keeps it.
const longReplies = 40

// caseChats are the cases shape's chats by session name. The viewer link and the
// tool call hold the fixture's own address and paths.
func caseChats(env output.PostStartEnv) map[string][]message {
	forms := namingForms(env)
	long := []message{
		ask("Compare the two exports, then check every part of the page."),
		say("The two exports are `shots/long-first.png` and `shots/long-second.png`."),
	}
	for i := range longReplies {
		long = append(long, say(fmt.Sprintf("Checked part %d of the page. The spacing matches the design, the labels line up, and the keyboard focus moves in reading order.", i+1)))
	}
	return map[string][]message{
		"naming forms":   forms,
		"picture design": forms,
		"broken among good": {
			ask("Show me all three exports"),
			say("The first is `shots/settings-desktop.png`, the second is `shots/broken.png` and the third is `shots/epics-desktop.png`."),
		},
		"long":               long,
		"closed pictures":    closedChat(env),
		"closed gone folder": closedChat(env),
	}
}

// viewerLink is the form of webui's viewerLink; WebURL already ends in "/".
func viewerLink(env output.PostStartEnv, path string) string {
	var segments []string
	for s := range strings.SplitSeq(path, "/") {
		segments = append(segments, url.PathEscape(s))
	}
	return env.WebURL + "#/files" + strings.Join(segments, "/")
}

// closedChat names an image relative to its folder, and two by paths that stay
// valid when the folder is gone.
func closedChat(env output.PostStartEnv) []message {
	shots := filepath.Join(env.Repo, "shots")
	return []message{
		ask("Is `shots/person.png` what you meant?"),
		say("The settings page is `shots/settings-desktop.png`. The epics page is " + filepath.Join(shots, "epics-desktop.png") +
			" and the phone page is at " + viewerLink(env, filepath.Join(shots, "epics-phone.png")) + " in the viewer."),
	}
}

// namingForms is a chat that names image files in every way a reply can.
func namingForms(env output.PostStartEnv) []message {
	viewer := viewerLink(env, filepath.Join(env.Repo, "shots", "epics-phone.png"))

	chat := []message{
		ask("Is `shots/person.png` what you meant? Show me every way you can name a picture."),
		say("The new page is shots/settings-desktop.png now, and `shots/epics-desktop.png` goes with it.\n\nSee [the phone page](shots/settings-phone.png), or open " + viewer + " in the viewer. The header is at shots/before.png:12."),
		say("## Changes to shots/icon.png\n\n| File | What |\n| --- | --- |\n| shots/timeline.png | the strip |\n\n> See shots/flow.svg for the flow.\n\n- shots/slow.png"),
		say("![relative](shots/epics-desktop.png)\n\n![home](~/pictures/home-shot.png)\n\n![missing](shots/missing-image.png)\n\n[![linked](shots/icon.png)](https://example.com/page)"),
		say("![A remote chart](https://example.com/chart.png)\n\n![](https://example.com/plain.png)\n\nThere is also a [mirror](//cdn.example.com/shot.png)."),
		say("I wrote shots/twice.png, so look at shots/twice.png first."),
		say("To copy it:\n\n```\ncp shots/in-code.png .\n```\n\nshots/nope.png was never made, and shots/broken.png does not open."),
	}
	chat = append(chat, readCall(filepath.Join(env.Repo, "shots", "tool-call.png"))...)
	return append(chat, say("shots/twice.png is still the one to look at."))
}
