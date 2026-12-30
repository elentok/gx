// Package closedchats lists the plain chats that are stopped or removed.
package closedchats

import (
	"cmp"
	"log/slog"
	"slices"
	"strings"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions/convrecord"
	"github.com/elentok/gx/server/sessions/sessmeta"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/closedchat"
)

// chat is everything known about one chat identity.
type chat struct {
	// sessions are the sessions of the chat; none once it is removed.
	sessions []sessmeta.Meta
	// held are the conversations that belong to the chat.
	held []conversations.Record
	// records are those that name the chat as their last user, held or not.
	records []conversations.Record
	// old is the chat's record from before records had a chat identity.
	old *conversations.Record
}

// List returns the closed chats, newest closed first. folders maps each
// registered project's folders to its name. A non-blank search keeps the chats
// whose title or messages hold it, ignoring case.
func List(metas []sessmeta.Meta, conv *convrecord.Recorder, folders map[string]string, search string, env []string, log *slog.Logger) ([]closedchat.Chat, error) {
	query := strings.ToLower(strings.TrimSpace(search))
	records := readRecords(conv, log)
	files, err := conversationFiles(conv, env, log)
	if err != nil {
		return nil, err
	}

	out := []closedchat.Chat{}
	for id, c := range group(metas, records) {
		row, ok := c.row()
		if c.isOld() {
			row, ok = oldRow(*c.old, files.path(c.old.Harness, c.old.ID), folders, log), true
		}
		if !ok {
			continue
		}
		row.ID = id
		c.sortHeld()
		row.Reason = closedchat.NoConversationReason
		for _, r := range c.held {
			row.Conversations = append(row.Conversations, r.ID)
			if files.path(r.Harness, r.ID) != "" {
				row.Reason = ""
			}
		}
		if query != "" {
			if row.Match, ok = files.find(query, row.Title, c.held, log); !ok {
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
	c := group(metas, readRecords(conv, log))[id]
	if c == nil {
		return nil, "", false
	}
	if !c.isOld() {
		if _, ok := c.row(); !ok {
			return nil, "", false
		}
	}
	c.sortHeld()
	if len(c.sessions) > 0 {
		session = c.latestSession().ID
	}
	return c.held, session, true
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
	c := group(metas, readRecords(conv, log))[id]
	if c == nil {
		return Restorable{}, false, nil
	}
	var out Restorable
	// records reach a conversation that a session of another chat holds now.
	// A held entry wins: its session knows the harness the record may have left.
	candidates := slices.Clone(c.held)
	for _, r := range c.records {
		if !slices.ContainsFunc(c.held, func(h conversations.Record) bool { return h.ID == r.ID }) {
			candidates = append(candidates, r)
		}
	}
	switch {
	case len(c.sessions) > 0:
		own := c.openSession(session)
		if session == "" && !own.IsPlainChat() {
			return Restorable{}, false, nil
		}
		out.Session = &own
		if live(own) {
			return out, true, nil
		}
	case c.isOld():
	default:
		last := c.lastClosed()
		if last.Closed == nil || c.onWork() || len(candidates) == 0 {
			return Restorable{}, false, nil
		}
		out.Closed, out.Initiative, out.InitiativeStep = *last.Closed, last.Initiative, last.InitiativeStep
		out.InitiativeMilestone = last.InitiativeMilestone
	}
	if len(candidates) == 0 {
		return out, true, nil
	}
	files, err := conversationFiles(conv, env, log)
	if err != nil {
		return Restorable{}, false, err
	}
	if c.isOld() {
		row := oldRow(*c.old, files.path(c.old.Harness, c.old.ID), folders, log)
		out.Closed = conversations.Closed{Project: row.Project, Name: row.Title, HandNamed: true}
		out.Initiative, out.InitiativeStep = c.old.Initiative, c.old.InitiativeStep
		out.InitiativeMilestone = c.old.InitiativeMilestone
	}
	slices.SortStableFunc(candidates, func(a, b conversations.Record) int { return b.LastUsedAt.Compare(a.LastUsedAt) })
	i := slices.IndexFunc(candidates, func(r conversations.Record) bool { return !files.lost(r.Harness, r.ID) })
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

// openSession is the chat's session named id, else its live one, else the
// latest to change.
func (c *chat) openSession(id string) sessmeta.Meta {
	if i := slices.IndexFunc(c.sessions, func(m sessmeta.Meta) bool { return m.ID == id }); i >= 0 {
		return c.sessions[i]
	}
	if i := slices.IndexFunc(c.sessions, live); i >= 0 {
		return c.sessions[i]
	}
	return c.latestSession()
}

func holderOf(metas []sessmeta.Meta, r conversations.Record) (holder sessmeta.Meta, ok bool) {
	for _, m := range metas {
		if m.ConversationID == r.ID && (!ok || holdsOver(m, holder, r.ChatID)) {
			holder, ok = m, true
		}
	}
	return holder, ok
}

// onWork reports whether the chat was ever on a ticket or a flow.
func (c *chat) onWork() bool {
	return slices.ContainsFunc(c.records, func(r conversations.Record) bool { return r.Ticket != "" || r.Flow != "" })
}

func conversationFiles(conv *convrecord.Recorder, env []string, log *slog.Logger) (fileIndex, error) {
	projects, err := harness.ClaudeProjectsDirIn(env)
	if err != nil {
		return fileIndex{}, err
	}
	codexHome, err := conv.Host.CodexHome()
	if err != nil {
		return fileIndex{}, err
	}
	return indexFiles(projects, codexHome, log), nil
}

func readRecords(conv *convrecord.Recorder, log *slog.Logger) []conversations.Record {
	records, err := conversations.ListReadable(conv.Dir)
	if err != nil {
		log.Warn("list closed chats", "err", err)
	}
	return records
}

func (c *chat) sortHeld() {
	slices.SortStableFunc(c.held, func(a, b conversations.Record) int { return a.LastUsedAt.Compare(b.LastUsedAt) })
}

func (c *chat) latestSession() sessmeta.Meta {
	return slices.MaxFunc(c.sessions, func(a, b sessmeta.Meta) int { return a.StatusChangedAt.Compare(b.StatusChangedAt) })
}

// group sorts the sessions and records into chats. A conversation belongs to the
// chat whose session holds it, else to the chat that used it last.
func group(metas []sessmeta.Meta, records []conversations.Record) map[string]*chat {
	chats := map[string]*chat{}
	of := func(id string) *chat {
		if chats[id] == nil {
			chats[id] = &chat{}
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
		c.sessions = append(c.sessions, m)
		if m.ConversationID == "" {
			continue
		}
		prev, ok := holders[m.ConversationID]
		if !ok || holdsOver(m, prev, lastUser[m.ConversationID]) {
			holders[m.ConversationID] = m
		}
	}
	recorded := map[string]bool{}
	for _, r := range records {
		recorded[r.ID] = true
		if r.ChatID != "" {
			of(r.ChatID).records = append(of(r.ChatID).records, r)
		}
		owner := r.ChatID
		if m, ok := holders[r.ID]; ok {
			owner = identity(m)
			// The session may have switched harness since the record was written.
			r.Harness = m.Harness
		} else if countsAsChat(r) {
			owner = r.ID
			of(owner).old = &r
		}
		if owner != "" {
			of(owner).held = append(of(owner).held, r)
		}
	}
	for id, m := range holders {
		if !recorded[id] {
			c := of(identity(m))
			c.held = append(c.held, conversations.Record{ID: id, Harness: m.Harness, LastUsedAt: m.StatusChangedAt})
		}
	}
	return chats
}

// identity is the chat identity of a session. One that never reported a
// conversation goes by its own id.
func identity(m sessmeta.Meta) string { return cmp.Or(m.ChatIdentity(), m.ID) }

// holdsOver reports whether session a, not b, holds their shared conversation: a
// live one does, then the chat that used it last, then the latest to change.
func holdsOver(a, b sessmeta.Meta, lastUser string) bool {
	if live(a) != live(b) {
		return live(a)
	}
	if (identity(a) == lastUser) != (identity(b) == lastUser) {
		return identity(a) == lastUser
	}
	return a.StatusChangedAt.After(b.StatusChangedAt)
}

func live(m sessmeta.Meta) bool { return m.Status.State != wire.SessionExited }

// isOld reports whether the chat is known only from its old record. A session or
// a record naming the chat says more about it.
func (c *chat) isOld() bool { return c.old != nil && len(c.sessions) == 0 && len(c.records) == 0 }

// row is the chat's list row, without its identity and conversations. It reports
// false for a chat that is not listed: live, ever on a ticket or a flow, or left
// with no conversation.
func (c *chat) row() (closedchat.Chat, bool) {
	if c.onWork() {
		return closedchat.Chat{}, false
	}
	for _, m := range c.sessions {
		if live(m) || !m.IsPlainChat() {
			return closedchat.Chat{}, false
		}
	}
	if len(c.sessions) > 0 {
		return c.stoppedRow()
	}
	return c.removedRow()
}

func (c *chat) stoppedRow() (closedchat.Chat, bool) {
	m := c.latestSession()
	// A session that had a conversation and holds none now lost it to another chat.
	if len(c.held) == 0 && m.ConversationID != "" {
		return closedchat.Chat{}, false
	}
	return closedchat.Chat{
		Title: m.Name, Project: m.Project, Harness: m.Harness,
		State: closedchat.ChatStateStopped, ClosedAt: m.StatusChangedAt,
	}, true
}

// lastClosed is the newest record that closed the chat as a plain one; its
// Closed is nil when there is none.
func (c *chat) lastClosed() conversations.Record {
	var last conversations.Record
	for _, r := range c.records {
		if r.Closed != nil && r.Closed.PlainChat && (last.Closed == nil || r.LastUsedAt.After(last.LastUsedAt)) {
			last = r
		}
	}
	return last
}

func (c *chat) removedRow() (closedchat.Chat, bool) {
	last := c.lastClosed()
	if last.Closed == nil || len(c.held) == 0 {
		return closedchat.Chat{}, false
	}
	return closedchat.Chat{
		Title: last.Closed.Name, Project: last.Closed.Project, Harness: last.Harness,
		State: closedchat.ChatStateRemoved, ClosedAt: last.Closed.At,
	}, true
}
