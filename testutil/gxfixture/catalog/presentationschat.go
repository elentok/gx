package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/presentations"
	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/presentationsseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/transcript"
	"github.com/elentok/gx/transcript/slidecontext"
)

// The Sent messages a page state sends to open the chat's working card or its
// question card, to save a change to slide 4, to save a file that cannot be
// shown, or to end or crash the chat. Clicks cannot type, so it picks one from
// History.
const (
	PresentationsChatWorkingPrompt  = "Tighten the whole deck."
	PresentationsChatQuestionPrompt = "Is this slide too long?"
	PresentationsChatSavePrompt     = "Rename the next slide."
	PresentationsChatBreakPrompt    = "Drop the list title."
	PresentationsChatEndPrompt      = "That is all for today."
	PresentationsChatCrashPrompt    = "Redraw every diagram."
)

// presentationsChatScenario is the presentations scenario with one chat that
// changed a presentation.
func presentationsChatScenario() scenario {
	sc := presentationsseed.Five()
	if !slices.Contains(sc.Projects, project) {
		sc.Projects = append(sc.Projects, project)
	}
	sc.Chat = true
	sc.Sessions = []sessionSpec{{Project: project}}
	for _, text := range []string{PresentationsChatWorkingPrompt, PresentationsChatQuestionPrompt, PresentationsChatSavePrompt, PresentationsChatBreakPrompt, PresentationsChatEndPrompt, PresentationsChatCrashPrompt} {
		sc.History = append(sc.History, spec.HistoryEntry{
			List: string(drafthistory.Sent), Text: text, Project: project, Composer: string(drafthistory.ComposerChat),
		})
	}
	sc.PostStart = func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
		if _, err := writePresentationsChat(env); err != nil {
			return nil, err
		}
		return nil, holdPresentationsChat(env)
	}
	return sc
}

// holdPresentationsChat makes the chat's later turns end only on a cue: a page
// state needs it Working for as long as it looks. It needs the live fake.
func holdPresentationsChat(env output.PostStartEnv) error {
	list, err := env.Sessions()
	if err != nil || len(list) != 1 {
		return fmt.Errorf("presentations-chat: %d sessions, want 1: %v", len(list), err)
	}
	meta, err := sessions.ReadMeta(filepath.Join(env.Root, "data", "gx", "sessions", list[0].ID))
	if err != nil {
		return err
	}
	const round = "❓ **Q1** - **Split the slide**\n\nShould the list move to a slide of its own?\n\n" +
		"```gx-question\ntype: yes-no\nrecommended: yes\n```\n"
	save, err := armPresentationSave(env.Root, "saved", 4, func(slide map[string]any) {
		slide["title"] = fmt.Sprintf("%v, revised", slide["title"])
	})
	if err != nil {
		return err
	}
	// A slide with no title is one the page cannot show.
	broken, err := armPresentationSave(env.Root, "broken", 3, func(slide map[string]any) {
		delete(slide, "title")
	})
	if err != nil {
		return err
	}
	for _, c := range []agentfake.Control{
		{Action: agentfake.ActionHoldTurns},
		{Action: agentfake.ActionArmPrompt, Message: PresentationsChatSavePrompt, Run: save},
		{Action: agentfake.ActionArmPrompt, Message: PresentationsChatBreakPrompt, Run: broken},
		{Action: agentfake.ActionArmPrompt, Message: PresentationsChatWorkingPrompt},
		{Action: agentfake.ActionArmPrompt, Message: PresentationsChatQuestionPrompt, Reply: round},
		{Action: agentfake.ActionArmPrompt, Message: PresentationsChatEndPrompt, Exit: true},
		{Action: agentfake.ActionArmPrompt, Message: PresentationsChatCrashPrompt, Exit: true, Code: 1},
	} {
		if err := agentfake.SendTUIControl(filepath.Join(env.Root, "home"), meta.ConversationID, c); err != nil {
			return err
		}
	}
	return nil
}

// armPresentationSave writes a copy of the presentation with one slide changed
// and returns the script that saves it over the real one, as the Agent would.
func armPresentationSave(root, name string, number int, change func(map[string]any)) (string, error) {
	live := presentations.File(filepath.Join(root, "data", "gx"), "gx", "epic")
	raw, err := os.ReadFile(live)
	if err != nil {
		return "", err
	}
	// A map, so the copy keeps every field of the file.
	var deck map[string]any
	if err := json.Unmarshal(raw, &deck); err != nil {
		return "", err
	}
	slides, _ := deck["slides"].([]any)
	if len(slides) < number {
		return "", fmt.Errorf("presentations-chat: %d slides, want %d or more", len(slides), number)
	}
	slide, ok := slides[number-1].(map[string]any)
	if !ok {
		return "", fmt.Errorf("presentations-chat: slide %d is not an object", number)
	}
	change(slide)
	changed, err := json.Marshal(deck)
	if err != nil {
		return "", err
	}
	next := filepath.Join(root, "presentations-chat-"+name+".json")
	if err := os.WriteFile(next, changed, 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf(`cp '%s' '%s' && "$GX" server presentations changed`, next, live), nil
}

func writePresentationsChat(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
	list, err := env.Sessions()
	if err != nil || len(list) != 1 {
		return nil, fmt.Errorf("presentations-chat: %d sessions, want 1: %v", len(list), err)
	}
	data := filepath.Join(env.Root, "data", "gx")
	dir := filepath.Join(data, "sessions", list[0].ID)
	meta, err := sessions.ReadMeta(dir)
	if err != nil {
		return nil, err
	}
	const deckProject, deckName = "gx", "epic"
	address := deckProject + ":" + deckName
	if !meta.RecordPresentation(address, time.Now()) {
		return nil, fmt.Errorf("presentations-chat: session %s is not a plain chat", meta.ID)
	}
	if err := sessions.WriteMeta(dir, meta); err != nil {
		return nil, err
	}

	raw, err := os.ReadFile(presentations.File(data, deckProject, deckName))
	if err != nil {
		return nil, err
	}
	var deck presentations.Presentation
	if err := json.Unmarshal(raw, &deck); err != nil {
		return nil, err
	}
	// fromSlide is a message as the presentation page sends it.
	fromSlide := func(number int, text string) string {
		s := deck.Slides[number-1]
		return slidecontext.Append(text, slidecontext.Slide{Presentation: address, Number: number, ID: s.ID, Title: s.Title})
	}
	reply := func(text string) []map[string]any { return []map[string]any{{"type": "text", "text": text}} }

	path := transcript.PathIn(filepath.Join(env.Root, "home"), meta.Dir, meta.ConversationID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	for _, m := range []struct {
		role    string
		content any
	}{
		{"user", fromSlide(2, "Make this title shorter.")},
		{"assistant", reply("Slide 2 is now titled \"Three kinds of work\".")},
		{"user", fromSlide(3, "Add a point about code review to this list.")},
		{"assistant", reply("I added \"Review the changes before they merge\" to the list on slide 3.")},
	} {
		if err := agentfake.AppendMessage(path, m.role, m.content); err != nil {
			return nil, err
		}
	}
	return nil, nil
}
