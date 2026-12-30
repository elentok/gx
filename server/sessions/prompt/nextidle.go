package prompt

import (
	"path/filepath"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/prompt/promptimages"
	"github.com/elentok/gx/server/wire"
)

// TakeNext is the Idle edge's step on the Next prompt. The watch calls it
// inside its meta update, so the take and the status change are one hold: a
// second take, an Edit or a Cancel then finds nothing. A held Next prompt
// stays. Either kind of Next prompt keeps a Design from starting
// Auto-advance at this edge (the watch sets that). It reports the prompt it
// took, or nil.
func (p *turnSettler) TakeNext(m *sessions.Meta) *wire.NextPrompt {
	next := m.NextPrompt
	if next == nil || next.Held {
		return nil
	}
	m.NextPrompt = nil
	return next
}

// SendNext types a Next prompt TakeNext took, alone, through the web send path:
// one Sent messages entry first, then the slash watch and the typing. Its images
// and files are copied into history with the entry. If one no longer resolves,
// all are left out; the text still goes.
func (p *turnSettler) SendNext(dir, id string, meta sessions.Meta, next *wire.NextPrompt) {
	var imgs promptimages.Set
	if paths, refusal := p.images.ResolveImages(dir, next.Images, false); refusal != nil {
		p.log.Warn("sending next prompt: images dropped", "session", id, "reason", refusal.Reason)
	} else {
		imgs = p.images.SetOf(p.log, dir, next.Images, paths)
	}
	saveSent(p.history, p.log, meta, next.Text, imgs.Paths)
	p.typeNow(dir, id, chat.TypedNext(next), imgs)
	if name, ok := renameCommandArg(next.Text); ok { // pinned like a plain send's
		p.sessions.UpdateSessionMetaOrWarn(dir, id, func(m *sessions.Meta) bool { m.Name, m.AutoName = name, false; return true })
	}
	p.events.Publish(wire.EventSessionChanged, filepath.Base(dir))
}
