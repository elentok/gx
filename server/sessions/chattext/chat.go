// Package chattext groups sessions and conversation records into chats and reads
// the text of their conversation files.
package chattext

import (
	"cmp"
	"log/slog"
	"slices"
	"strings"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/sessions/convrecord"
	"github.com/elentok/gx/server/sessions/sessmeta"
	"github.com/elentok/gx/server/wire"
)

// Chat is everything known about one chat identity.
type Chat struct {
	// Sessions are the sessions of the chat; none once it is removed.
	Sessions []sessmeta.Meta
	// Held are the conversations that belong to the chat.
	Held []conversations.Record
	// Records are those that name the chat as their last user, held or not.
	Records []conversations.Record
	// Old is the chat's record from before records had a chat identity.
	Old *conversations.Record
}

// ReadRecords returns the conversation records that can be read, logging the
// rest.
func ReadRecords(conv *convrecord.Recorder, log *slog.Logger) []conversations.Record {
	records, err := conversations.ListReadable(conv.Dir)
	if err != nil {
		log.Warn("read conversation records", "err", err)
	}
	return records
}

// Group sorts the sessions and records into chats. A conversation belongs to the
// chat whose session holds it, else to the chat that used it last.
func Group(metas []sessmeta.Meta, records []conversations.Record) map[string]*Chat {
	chats := map[string]*Chat{}
	of := func(id string) *Chat {
		if chats[id] == nil {
			chats[id] = &Chat{}
		}
		return chats[id]
	}
	lastUser := map[string]string{}
	for _, r := range records {
		lastUser[r.ID] = r.ChatID
	}
	holders := map[string]sessmeta.Meta{}
	for _, m := range metas {
		c := of(identity(m))
		c.Sessions = append(c.Sessions, m)
		if m.ConversationID == "" {
			continue
		}
		prev, ok := holders[m.ConversationID]
		if !ok || HoldsOver(m, prev, lastUser[m.ConversationID]) {
			holders[m.ConversationID] = m
		}
	}
	recorded := map[string]bool{}
	for _, r := range records {
		recorded[r.ID] = true
		if r.ChatID != "" {
			of(r.ChatID).Records = append(of(r.ChatID).Records, r)
		}
		owner := r.ChatID
		if m, ok := holders[r.ID]; ok {
			owner = identity(m)
			// The session may have switched harness since the record was written.
			r.Harness = m.Harness
		} else if countsAsChat(r) {
			owner = r.ID
			of(owner).Old = &r
		}
		if owner != "" {
			of(owner).Held = append(of(owner).Held, r)
		}
	}
	for id, m := range holders {
		if !recorded[id] {
			c := of(identity(m))
			c.Held = append(c.Held, conversations.Record{ID: id, Harness: m.Harness, LastUsedAt: m.StatusChangedAt})
		}
	}
	return chats
}

// countsAsChat reports whether a record from before chats had identities and
// close records was a plain chat.
func countsAsChat(r conversations.Record) bool {
	return r.ChatID == "" && r.Closed == nil && r.Kind == conversations.KindSession &&
		r.Flow == "" && !r.Design && !strings.HasPrefix(r.Name, "fix-")
}

// identity is the chat identity of a session. One that never reported a
// conversation goes by its own id.
func identity(m sessmeta.Meta) string { return cmp.Or(m.ChatIdentity(), m.ID) }

// HoldsOver reports whether session a, not b, holds their shared conversation: a
// live one does, then the chat that used it last, then the latest to change.
func HoldsOver(a, b sessmeta.Meta, lastUser string) bool {
	if Live(a) != Live(b) {
		return Live(a)
	}
	if (identity(a) == lastUser) != (identity(b) == lastUser) {
		return identity(a) == lastUser
	}
	return a.StatusChangedAt.After(b.StatusChangedAt)
}

// Live reports whether the session has not exited.
func Live(m sessmeta.Meta) bool { return m.Status.State != wire.SessionExited }

// IsOld reports whether the chat is known only from its old record. A session or
// a record naming the chat says more about it.
func (c *Chat) IsOld() bool { return c.Old != nil && len(c.Sessions) == 0 && len(c.Records) == 0 }

// SortHeld puts the held conversations in the order the chat last used them.
func (c *Chat) SortHeld() {
	slices.SortStableFunc(c.Held, func(a, b conversations.Record) int { return a.LastUsedAt.Compare(b.LastUsedAt) })
}

// LatestSession is the session that changed last. The chat must have one.
func (c *Chat) LatestSession() sessmeta.Meta {
	return slices.MaxFunc(c.Sessions, func(a, b sessmeta.Meta) int { return a.StatusChangedAt.Compare(b.StatusChangedAt) })
}

// OpenSession is the chat's session named id, else its live one, else the latest
// to change. The chat must have a session.
func (c *Chat) OpenSession(id string) sessmeta.Meta {
	if i := slices.IndexFunc(c.Sessions, func(m sessmeta.Meta) bool { return m.ID == id }); i >= 0 {
		return c.Sessions[i]
	}
	if i := slices.IndexFunc(c.Sessions, Live); i >= 0 {
		return c.Sessions[i]
	}
	return c.LatestSession()
}
