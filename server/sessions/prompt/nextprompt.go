package prompt

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/prompt/promptimages"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/prompttext"
)

type nextKind int

const (
	nextNone   nextKind = iota // a plain send
	nextStore                  // Send next: store the prompt
	nextJoin                   // a box send takes the stored Next prompt along
	nextRefuse                 // answer with res and change nothing
)

type nextPlan struct {
	kind   nextKind
	text   string // the person's words
	typed  string // text with its slide blocks
	images []string
	res    wire.SessionResult
}

// planNext decides how a send meets the Next prompt. A join folds the stored
// text first, then the new text after a blank line, and its images before the
// new ones. A refusal changes nothing: the Next prompt stays and the new text
// stays in the box. Round answers keep their own behaviour. The caller holds
// MetaMu, so the status read and the meta write sit in one hold: the Idle edge
// either sees the stored Next prompt or this call saw a promptable status.
func planNext(req wire.SessionPromptRequest, source string, meta sessions.Meta, text, dir string) nextPlan {
	plan := nextPlan{kind: nextNone, text: text, typed: chat.WithSlide(text, req.Slide), images: req.Images}
	st := meta.Info().Status
	if source != promptSourceWeb || req.Continue || req.Promote {
		return plan
	}
	refuse := func(r wire.SessionResult) nextPlan { return nextPlan{kind: nextRefuse, res: r} }
	// A Blocked agent cannot take text either, so its message waits for the Idle edge like a Working one.
	working := (st.State == wire.SessionWorking && !st.Promptable()) || st.State == wire.SessionBlocked
	if next := meta.NextPrompt; next != nil && req.SentText == nil && (st.Promptable() || (req.SendNext && working)) {
		if strings.HasPrefix(next.Text, "/") || strings.HasPrefix(text, "/") {
			return refuse(sessions.Refusal(wire.ReasonSessionNextSlash, "a slash command is never joined to a Next prompt; use Send now, Edit or Cancel on the Next prompt"))
		}
		joined, textRefusal := prompttext.ValidatePromptText(strings.TrimSpace(next.Text+"\n\n"+text), "text")
		if textRefusal != nil {
			return refuse(*textRefusal)
		}
		images := append(append([]string{}, next.Images...), req.Images...)
		if len(images) > wire.MaxPromptImages {
			noun := promptimages.Noun(dir, images)
			return refuse(sessions.Refusal(wire.ReasonImageTooMany, fmt.Sprintf("at most %d %s per prompt; the Next prompt keeps its %s", wire.MaxPromptImages, noun, noun)))
		}
		typed := joined
		if n := chat.NewNext(next, text, req.Slide, images); n.Slides != nil {
			typed = chat.TypedNext(n)
		}
		plan = nextPlan{kind: nextJoin, text: joined, typed: typed, images: images}
	}
	if req.SendNext && working {
		if meta.FirstPrompt != "" {
			return refuse(sessions.Refusal(wire.ReasonSessionFirstPromptPending, fmt.Sprintf("session %s still holds its first prompt", req.ID)))
		}
		plan.kind = nextStore
	}
	return plan
}

func (p *Prompt) storeNext(req wire.SessionPromptRequest, dir string, meta sessions.Meta, plan nextPlan) (wire.SessionResult, error) {
	meta.NextPrompt = chat.NewNext(meta.NextPrompt, req.Text, req.Slide, plan.images)
	meta.NextPrompt.Files = imagestore.PromptFiles(dir, plan.images)
	if err := sessions.WriteMeta(dir, meta); err != nil {
		return wire.SessionResult{}, err
	}
	p.events.Publish(wire.EventSessionChanged, req.ID)
	info := meta.Info()
	return wire.SessionResult{Session: &info}, nil
}

// dropNext removes the Next prompt a box send took along, in the same MetaMu
// hold as the send.
func (p *Prompt) dropNext(dir string, meta *sessions.Meta) error {
	meta.NextPrompt = nil
	if err := sessions.WriteMeta(dir, *meta); err != nil {
		return err
	}
	p.events.Publish(wire.EventSessionChanged, meta.ID)
	return nil
}
