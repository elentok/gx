// Package closedchats lists the plain chats that are stopped or removed.
package closedchats

import (
	"cmp"
	"log/slog"
	"slices"
	"strings"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/sessions/chattext"
	"github.com/elentok/gx/server/sessions/convrecord"
	"github.com/elentok/gx/server/sessions/sessmeta"
	"github.com/elentok/gx/server/wire/closedchat"
)

// List returns the closed chats, newest closed first. folders maps each
// registered project's folders to its name. A non-blank search keeps the chats
// whose title or messages hold it, ignoring case.
func List(metas []sessmeta.Meta, conv *convrecord.Recorder, folders map[string]string, search string, env []string, log *slog.Logger) ([]closedchat.Chat, error) {
	query := strings.ToLower(strings.TrimSpace(search))
	records := chattext.ReadRecords(conv, log)
	files, err := chattext.ConversationFiles(conv, env, log)
	if err != nil {
		return nil, err
	}

	out := []closedchat.Chat{}
	for id, c := range chattext.Group(metas, records) {
		row, ok := listRow(c)
		if c.IsOld() {
			row, ok = oldRow(*c.Old, files.Path(c.Old.Harness, c.Old.ID), folders, log), true
		}
		if !ok {
			continue
		}
		row.ID = id
		c.SortHeld()
		row.Reason = closedchat.NoConversationReason
		// No fallback to an older folder: its relative names are not these ones.
		if n := len(c.Held); n > 0 {
			row.Dir = c.Held[n-1].Dir
		}
		for _, r := range c.Held {
			row.Conversations = append(row.Conversations, r.ID)
			if files.Path(r.Harness, r.ID) != "" {
				row.Reason = ""
			}
		}
		if query != "" {
			if row.Match, ok = find(files, query, row.Title, c.Held, log); !ok {
				continue
			}
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b closedchat.Chat) int {
		return cmp.Or(b.ClosedAt.Compare(a.ClosedAt), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// Find returns the conversations of the closed chat id, in the order the chat
// last used them, and the id of its session, "" once it is removed. It reports
// false for a chat that List leaves out.
func Find(metas []sessmeta.Meta, conv *convrecord.Recorder, id string, log *slog.Logger) (held []conversations.Record, session string, ok bool) {
	c := chattext.Group(metas, chattext.ReadRecords(conv, log))[id]
	if c == nil {
		return nil, "", false
	}
	if !c.IsOld() {
		if _, ok := listRow(c); !ok {
			return nil, "", false
		}
	}
	c.SortHeld()
	if len(c.Sessions) > 0 {
		session = c.LatestSession().ID
	}
	return c.Held, session, true
}

// Restorable is what a Restore of a chat works on.
type Restorable struct {
	// Session is the one Restore opens; nil when the chat is removed and no
	// session holds Conversation.
	Session *sessmeta.Meta
	// Conversation is the one the chat used last that still has a file. It is
	// zero for a live session, and for a chat that never had a conversation.
	Conversation conversations.Record
	// Lost reports that none of the chat's conversations has a file.
	Lost bool
	// The rest is set only for a removed chat.
	Closed              conversations.Closed
	Initiative          string
	InitiativeStep      string
	InitiativeMilestone int
}

// FindRestorable returns what a Restore of the chat id works on. session is the
// chat's session that was asked for, "" when the caller named the chat itself.
// It reports false for an unknown chat, a removed one that List leaves out, and
// a chat named itself whose session is not a plain one. An old record says
// nothing of how the chat ran, so its title stands as a hand-given name.
func FindRestorable(metas []sessmeta.Meta, conv *convrecord.Recorder, folders map[string]string, id, session string, env []string, log *slog.Logger) (Restorable, bool, error) {
	c := chattext.Group(metas, chattext.ReadRecords(conv, log))[id]
	if c == nil {
		return Restorable{}, false, nil
	}
	var out Restorable
	// records reach a conversation that a session of another chat holds now.
	// A held entry wins: its session knows the harness the record may have left.
	candidates := slices.Clone(c.Held)
	for _, r := range c.Records {
		if !slices.ContainsFunc(c.Held, func(h conversations.Record) bool { return h.ID == r.ID }) {
			candidates = append(candidates, r)
		}
	}
	switch {
	case len(c.Sessions) > 0:
		own := c.OpenSession(session)
		if session == "" && !own.IsPlainChat() {
			return Restorable{}, false, nil
		}
		out.Session = &own
		if chattext.Live(own) {
			return out, true, nil
		}
	case c.IsOld():
	default:
		last := lastClosed(c)
		if last.Closed == nil || onWork(c) || len(candidates) == 0 {
			return Restorable{}, false, nil
		}
		out.Closed, out.Initiative, out.InitiativeStep = *last.Closed, last.Initiative, last.InitiativeStep
		out.InitiativeMilestone = last.InitiativeMilestone
	}
	if len(candidates) == 0 {
		return out, true, nil
	}
	files, err := chattext.ConversationFiles(conv, env, log)
	if err != nil {
		return Restorable{}, false, err
	}
	if c.IsOld() {
		row := oldRow(*c.Old, files.Path(c.Old.Harness, c.Old.ID), folders, log)
		out.Closed = conversations.Closed{Project: row.Project, Name: row.Title, HandNamed: true}
		out.Initiative, out.InitiativeStep = c.Old.Initiative, c.Old.InitiativeStep
		out.InitiativeMilestone = c.Old.InitiativeMilestone
	}
	slices.SortStableFunc(candidates, func(a, b conversations.Record) int { return b.LastUsedAt.Compare(a.LastUsedAt) })
	i := slices.IndexFunc(candidates, func(r conversations.Record) bool { return !files.Lost(r.Harness, r.ID) })
	if i < 0 {
		out.Lost = true
		return out, true, nil
	}
	out.Conversation = candidates[i]
	if out.Session == nil || out.Session.ConversationID != out.Conversation.ID {
		if holder, ok := holderOf(metas, out.Conversation); ok {
			out.Session = &holder
		}
	}
	return out, true, nil
}

func holderOf(metas []sessmeta.Meta, r conversations.Record) (holder sessmeta.Meta, ok bool) {
	for _, m := range metas {
		if m.ConversationID == r.ID && (!ok || chattext.HoldsOver(m, holder, r.ChatID)) {
			holder, ok = m, true
		}
	}
	return holder, ok
}

// onWork reports whether the chat was ever on a ticket or a flow.
func onWork(c *chattext.Chat) bool {
	return slices.ContainsFunc(c.Records, func(r conversations.Record) bool { return r.Ticket != "" || r.Flow != "" })
}

// listRow is the chat's list row, without its identity and conversations. It
// reports false for a chat that is not listed: live, ever on a ticket or a flow,
// or left with no conversation.
func listRow(c *chattext.Chat) (closedchat.Chat, bool) {
	if onWork(c) {
		return closedchat.Chat{}, false
	}
	for _, m := range c.Sessions {
		if chattext.Live(m) || !m.IsPlainChat() {
			return closedchat.Chat{}, false
		}
	}
	if len(c.Sessions) > 0 {
		return stoppedRow(c)
	}
	return removedRow(c)
}

func stoppedRow(c *chattext.Chat) (closedchat.Chat, bool) {
	m := c.LatestSession()
	// A session that had a conversation and holds none now lost it to another chat.
	if len(c.Held) == 0 && m.ConversationID != "" {
		return closedchat.Chat{}, false
	}
	return closedchat.Chat{
		Title: m.Name, Project: m.Project, Harness: m.Harness,
		State: closedchat.ChatStateStopped, ClosedAt: m.StatusChangedAt,
	}, true
}

// lastClosed is the newest record that closed the chat as a plain one; its
// Closed is nil when there is none.
func lastClosed(c *chattext.Chat) conversations.Record {
	var last conversations.Record
	for _, r := range c.Records {
		if r.Closed != nil && r.Closed.PlainChat && (last.Closed == nil || r.LastUsedAt.After(last.LastUsedAt)) {
			last = r
		}
	}
	return last
}

func removedRow(c *chattext.Chat) (closedchat.Chat, bool) {
	last := lastClosed(c)
	if last.Closed == nil || len(c.Held) == 0 {
		return closedchat.Chat{}, false
	}
	return closedchat.Chat{
		Title: last.Closed.Name, Project: last.Closed.Project, Harness: last.Harness,
		State: closedchat.ChatStateRemoved, ClosedAt: last.Closed.At,
	}, true
}
