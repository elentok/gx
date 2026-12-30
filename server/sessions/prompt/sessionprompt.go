package prompt

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/prompt/promptimages"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/prompttext"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/runlog"
)

// Sources of a session prompt, as the event's source.
const (
	promptSourceWeb = "web"
	promptSourceCLI = "cli"
)

func (p *Prompt) promptHandler(source string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req wire.SessionPromptRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := p.promptSession(req, source)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}
}

// promptSession types a person's text into an Idle Claude session, in the
// background so the nudges outlive the request. Continue is for design
// sessions only: it types /clear and /gx-design. It skips the draft guard:
// gx.follow-ups/07 tracks that.
//
// A web send is saved to the Sent messages list just before it starts. A Round
// answer sets req.SentText to the note the person typed, which is saved in
// place of the round text the server built; nil saves the validated text.
func (p *Prompt) promptSession(req wire.SessionPromptRequest, source string) (wire.SessionResult, error) {
	if req.RetryRateLimit != "" {
		return retryRateLimited(p, req, source)
	}
	if strings.HasPrefix(req.ID, queue.AgentIDPrefix) {
		return p.promptQueueAgent(req, source)
	}
	p.sessions.Watches.MetaMu.Lock()
	defer p.sessions.Watches.MetaMu.Unlock()
	dir, meta, res, err := p.sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	if req.Continue && req.Promote {
		return sessions.Refusal(wire.ReasonSessionBadRequest, "continue and promote cannot be combined"), nil
	}
	if req.Continue && !meta.IsStepped() {
		return sessions.Refusal(wire.ReasonSessionNotDesign, fmt.Sprintf("session %s is not a stepped session", req.ID)), nil
	}
	if req.Promote {
		// A Queue agent never gets here: SessionDir refuses its id as unknown.
		if meta.IsStepped() {
			return sessions.Refusal(wire.ReasonSessionNotPlain, fmt.Sprintf("session %s is a stepped session, not a plain one", req.ID)), nil
		}
		// The server builds the command, so the prefix rule stays closed to the page.
		req.Text = harness.SkillCommand(meta.Harness, "gx-promote-to-design", "")
	}
	if !p.settings.Load().HasChatReader(meta.Harness) {
		return sessions.Refusal(wire.ReasonPromptHarnessNotSupported, fmt.Sprintf("session %s runs a harness with no chat", req.ID)), nil
	}
	text, refusal := prompttext.ValidatePromptText(req.Text, "text")
	if !req.Continue {
		if refusal != nil {
			return *refusal, nil
		}
		if text == "" && len(req.Images) == 0 {
			return sessions.Refusal(wire.ReasonEmptyPrompt, "text to type is required"), nil
		}
	}
	plan := planNext(req, source, meta, text, dir)
	text = plan.text
	var imgs promptimages.Set
	if !req.Continue && plan.kind != nextRefuse {
		paths, refusal := p.images.ResolveImages(dir, plan.images, false)
		if refusal != nil {
			return *refusal, nil
		}
		imgs = p.images.SetOf(p.log, dir, plan.images, paths)
	}
	switch plan.kind {
	case nextRefuse:
		return plan.res, nil
	case nextStore:
		return p.storeNext(req, dir, meta, plan)
	}
	if source == promptSourceWeb && !req.SendNext {
		last, err := p.lastChatMessageID(req.ID, dir, meta)
		if err != nil {
			return wire.SessionResult{}, err
		}
		if last != req.LastMessage {
			return sessions.Refusal(wire.ReasonStale, "the conversation moved; review it first"), nil
		}
	}
	if st := meta.Info().Status; !st.Promptable() {
		return sessions.Refusal(wire.ReasonSessionNotIdle, fmt.Sprintf("session %s is %s, not idle", req.ID, st.State)), nil
	}
	ev := runlog.Event{
		Time: time.Now(), Type: string(events.SessionPrompted),
		Session: req.ID, Source: source, Action: "text", Bytes: len(text),
	}
	if req.Promote {
		ev.Action = "promote"
	}
	if req.Continue {
		// The server builds the slash commands, so the prefix rule stays closed
		// to the page.
		action := chat.ContinueAction(meta.FlowRef(), meta.Harness)
		if res, refused := p.resumer.HandoffRefusal(meta, true); refused {
			return res, nil
		}
		p.CancelAutoAdvance(req.ID, "Auto-advance stopped: you continued")
		meta.Actionable = wire.SessionActionable{}
		meta.AutoSends, meta.AutoAdvanceWaiting = 0, false
		if err := sessions.WriteMeta(dir, meta); err != nil {
			return wire.SessionResult{}, err
		}
		p.events.Publish(wire.EventSessionChanged, req.ID)
		p.resumer.StartContinue(dir, meta, "Continue", action, true)
		ev.Action = "continue"
		for _, a := range action {
			ev.Bytes += len(a)
		}
	} else {
		if source == promptSourceWeb && !req.Promote {
			saved := text
			if req.SentText != nil {
				saved = *req.SentText
			}
			saveSent(p.history, p.log, meta, saved, imgs.Paths)
		}
		if plan.kind == nextJoin {
			if err := p.dropNext(dir, &meta); err != nil {
				return wire.SessionResult{}, err
			}
		}
		p.typeNow(dir, req.ID, plan.typed, imgs)
		if name, ok := renameCommandArg(text); ok {
			// The harness renames itself, but a typed name never follows the
			// terminal title, so the Agents tab would keep the old one.
			if _, err := (namer{p}).setName(dir, &meta, name); err != nil {
				return wire.SessionResult{}, err
			}
		}
		if err := p.notePersonTyped(dir, meta, "Auto-advance stopped: you typed"); err != nil {
			return wire.SessionResult{}, err
		}
		p.sessions.Conv.SaveHuh(meta.ConvSession(), huhItems(req, meta, time.Now()))
	}
	if err := runlog.AppendServerEvent(p.cfg.TicketStore, ev); err != nil {
		p.log.Warn("logging session prompt", "session", req.ID, "err", err)
	}
	info := meta.Info()
	return wire.SessionResult{Session: &info}, nil
}

// typeNow starts the send of text in the background. A slash command's output
// watch starts first, so its baseline cannot already hold fast output. Shared
// by the web send and the Idle edge's Next prompt.
func (p *Prompt) typeNow(dir, id, text string, imgs promptimages.Set) {
	if strings.HasPrefix(text, "/") {
		p.sessions.Watches.Start(p.sessionChat.WatchOutput(dir, id, slashOutputWindow))
	}
	p.sessions.Watches.Start(func() { p.sendPrompt(dir, text, imgs) })
}

// huhItems is the record of each question the round sent as Huh?; the round's
// message is the last one the page saw.
func huhItems(req wire.SessionPromptRequest, meta sessions.Meta, at time.Time) []conversations.HuhItem {
	var out []conversations.HuhItem
	for _, h := range req.Huh {
		out = append(out, conversations.HuhItem{Question: h.Question, Title: h.Title, MessageID: req.LastMessage, Harness: meta.Harness, Session: meta.ID, At: at})
	}
	return out
}

// notePersonTyped records a person's input on a session: it stops a running
// auto-advance countdown or a wait for the Claude login, resets the auto-send
// count and, with neither to stop, clears a derived Continue. The caller holds
// metaMu.
func (p *Prompt) notePersonTyped(dir string, meta sessions.Meta, why string) error {
	stopped := p.CancelAutoAdvance(meta.ID, why)
	waited := meta.AutoAdvanceWaiting
	changed := waited || meta.AutoSends != 0
	meta.AutoSends, meta.AutoAdvanceWaiting = 0, false
	if !stopped && !waited && !meta.Actionable.GxRaised && meta.Actionable.Reason != "" {
		meta.Actionable = wire.SessionActionable{}
		changed = true
	}
	if !changed {
		return nil
	}
	if err := sessions.WriteMeta(dir, meta); err != nil {
		return err
	}
	p.events.Publish(wire.EventSessionChanged, meta.ID)
	return nil
}

// lastChatMessageID is the id of the newest visible message of the session's
// chat, or "" with none.
func (p *Prompt) lastChatMessageID(id, dir string, meta sessions.Meta) (string, error) {
	path, kind, ok := p.sessionChat.Transcript(id, meta.ChatMeta())
	if !ok {
		return "", nil
	}
	snap, err := p.sessionChat.ReadSnapshot(path, kind, meta.FlowRef(), dir)
	if os.IsNotExist(err) || len(snap.Msgs) == 0 {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return snap.Msgs[len(snap.Msgs)-1].ID, nil
}

// renameCommandArg is the new name in a "/rename <name>" or "/name <name>"
// prompt. A bare command (which asks the harness to pick a name) has none.
func renameCommandArg(text string) (string, bool) {
	cmd, arg, _ := strings.Cut(strings.TrimSpace(text), " ")
	if cmd != "/rename" && cmd != "/name" {
		return "", false
	}
	return validName(arg)
}

// promptQueueAgent types a person's text into a live Queue agent. The person
// took the agent over on purpose (the web composer asks first), so ralph-loop
// is not told. A Queue agent has no sessions-dir state, so only plain text
// goes: no images, Continue or Promote, and nothing is saved beside the agent.
func (p *Prompt) promptQueueAgent(req wire.SessionPromptRequest, source string) (wire.SessionResult, error) {
	if req.Continue || req.Promote || len(req.Images) > 0 {
		return sessions.Refusal(wire.ReasonSessionQueue, fmt.Sprintf("session %s is a Queue agent; it takes plain text only", req.ID)), nil
	}
	text, refusal := prompttext.ValidatePromptText(req.Text, "text")
	if refusal != nil {
		return *refusal, nil
	}
	if text == "" {
		return sessions.Refusal(wire.ReasonEmptyPrompt, "text to type is required"), nil
	}
	row, send, ok := p.sessions.QueueAgentPrompter(req.ID)
	if !ok {
		return sessions.Refusal(wire.ReasonSessionUnknown, fmt.Sprintf("Queue agent %s not found; it may have finished or been stopped", req.ID)), nil
	}
	if !row.Status.Promptable() {
		return sessions.Refusal(wire.ReasonSessionNotIdle, fmt.Sprintf("session %s is %s, not idle", req.ID, row.Status.State)), nil
	}
	typed := chat.WithSlide(text, req.Slide)
	p.sessions.Watches.Start(func() {
		if err := send(typed); err != nil {
			p.log.Warn("prompt to Queue agent failed", "session", req.ID, "err", err)
		}
	})
	ev := runlog.Event{
		Time: time.Now(), Type: string(events.SessionPrompted),
		Session: req.ID, Source: source, Action: "text", Bytes: len(text),
	}
	if err := runlog.AppendServerEvent(p.cfg.TicketStore, ev); err != nil {
		p.log.Warn("logging session prompt", "session", req.ID, "err", err)
	}
	return wire.SessionResult{Session: &row}, nil
}
