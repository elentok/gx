// Package conversations keeps gx's record of every conversation a linked
// interactive session reported. It lives outside the session's state dir, so
// it outlives removing the session, and it needs no server to read.
package conversations

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/config"
)

const startedFile = "started"

// Record is one conversation, counted toward the latest Session ticket its
// session had while it ran.
type Record struct {
	ID      string `json:"id"`
	Dir     string `json:"dir"`
	Harness string `json:"harness"`
	Ticket  string `json:"ticket"`
	// RecordedAt is when the conversation was first recorded.
	RecordedAt time.Time `json:"recorded_at"`
	// Totals is set once the conversation ends; nil while it runs or when its
	// transcript could not be read.
	Totals *Totals `json:"totals,omitempty"`
	// Design notes that the session was a Design session. Records written
	// before the flag existed lack it; callers derive it from the ticket.
	Design bool `json:"design,omitempty"`
	// Grilling holds the counted Grilling rounds and summaries. nil means not
	// counted; an empty list means counted, no rounds. No omitempty: it would
	// turn the empty list back into absent.
	Grilling []GrillingItem `json:"grilling"`
	// Huh lists the questions of a Design round the person sent as Huh?. Records
	// written before it existed lack it.
	Huh []HuhItem `json:"huh,omitempty"`
	// Name, Flow and the Initiative fields are the session's, kept so they
	// survive removing the session. Records written before lack them.
	Name                string `json:"name,omitempty"`
	Flow                string `json:"flow,omitempty"`
	Initiative          string `json:"initiative,omitempty"`
	InitiativeStep      string `json:"initiative_step,omitempty"`
	InitiativeMilestone int    `json:"initiative_milestone,omitempty"`
	// Kind is KindSession on a record written for a session with no ticket, and
	// empty on every other record, including one that later got a ticket.
	Kind string `json:"kind,omitempty"`
	// ChatID is the id of the first conversation of the chat that used this one
	// last, so a chat that moved between conversations stays one chat.
	ChatID string `json:"chat_id,omitempty"`
	// LastUsedAt is when that chat last moved here or closed here; it orders the
	// records of one chat.
	LastUsedAt time.Time `json:"last_used_at,omitzero"`
	// Closed is what a plain chat was when it closed on this conversation.
	Closed *Closed `json:"closed,omitempty"`
}

// Closed is what a plain chat was when it stopped, exited or was removed.
type Closed struct {
	// PlainChat marks a chat tied to no flow, ticket or fix.
	PlainChat      bool      `json:"plain_chat"`
	At             time.Time `json:"at"`
	Project        string    `json:"project"`
	Name           string    `json:"name,omitempty"`
	HandNamed      bool      `json:"hand_named,omitempty"`
	Model          string    `json:"model,omitempty"`
	Effort         string    `json:"effort,omitempty"`
	Tier           string    `json:"tier,omitempty"`
	SwitchedByHand bool      `json:"switched_by_hand,omitempty"`
	LinkedWorktree string    `json:"linked_worktree,omitempty"`
	MadeWorktree   bool      `json:"made_worktree,omitempty"`
}

// KindSession marks the record of a session that has no ticket.
const KindSession = "session"

// IsSession reports whether r is the record of a session with no ticket.
// Readers of ticket conversations skip such a record.
func (r Record) IsSession() bool { return r.Kind == KindSession }

// HuhItem is one Design-round question the person answered with Huh?.
type HuhItem struct {
	Question  string `json:"question"`
	Title     string `json:"title"`
	MessageID string `json:"message_id"`
	// Harness and Session name the session that sent it, so an item reads on its
	// own. Items written before they existed lack them.
	Harness string    `json:"harness,omitempty"`
	Session string    `json:"session,omitempty"`
	At      time.Time `json:"at"`
}

// GrillingItem is one counted Grilling round or closing summary.
type GrillingItem struct {
	MessageID string    `json:"message_id"`
	At        time.Time `json:"at"`
	Questions int       `json:"questions"`
	Words     int       `json:"words"`
	// Shared marks the one-card "Shared understanding" round that closes a
	// grilling. Items counted before the field existed have no mark.
	Shared bool `json:"shared,omitempty"`
}

// GrillingDedupe holds the message ids already counted. Its zero value is ready
// to use.
type GrillingDedupe struct{ seen map[string]bool }

// Take returns the record's items whose message id no earlier record had, and
// marks their ids. One record can hold several items under one message id (a
// closing summary and a round), so all of them count; a forked record repeats
// them, so they count nothing there.
func (d *GrillingDedupe) Take(r Record) []GrillingItem {
	var items []GrillingItem
	for _, it := range r.Grilling {
		if !d.seen[it.MessageID] {
			items = append(items, it)
		}
	}
	if d.seen == nil {
		d.seen = map[string]bool{}
	}
	for _, it := range items {
		d.seen[it.MessageID] = true
	}
	return items
}

// Totals are a finished conversation's tokens and cost, subagents included.
type Totals struct {
	TotalTokens int     `json:"total_tokens"`
	Cost        float64 `json:"cost"`
}

// DefaultDir is DirIn the process env: for callers with no env of their own.
func DefaultDir() (string, error) { return DirIn(config.DirsFrom(os.Environ())) }

// DirIn is where the server keeps the records: <data>/conversations.
func DirIn(dirs config.Dirs) (string, error) {
	data, err := dirs.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(data, "conversations"), nil
}

// MarkStarted notes when recording began, once: later calls keep the first
// time.
func MarkStarted(root string, now time.Time) error {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	path := filepath.Join(root, startedFile)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(now.UTC().Format(time.RFC3339Nano))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// Started is when recording began; false when it never did.
func Started(root string) (time.Time, bool, error) {
	data, err := os.ReadFile(filepath.Join(root, startedFile))
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(data)))
	if err != nil {
		return time.Time{}, false, fmt.Errorf("parse %s: %w", startedFile, err)
	}
	return t, true, nil
}

// Save writes r, keeping the RecordedAt and Totals of an earlier save of the
// same conversation, so a re-link moves it to the new ticket. It writes nothing
// when another chat used the conversation after r.LastUsedAt: a late Remove must
// not take it back. When r takes a conversation with close details from another
// chat, they first move to that chat's newest other record; a failure there is
// returned, but r is still written.
func Save(root string, r Record) error {
	path, err := recordPath(root, r.ID)
	if err != nil {
		return err
	}
	var keepErr error
	if prev, err := read(path); err == nil {
		sameChat := r.ChatID == "" || prev.ChatID == "" || r.ChatID == prev.ChatID
		if !sameChat && prev.LastUsedAt.After(r.LastUsedAt) {
			return nil
		}
		if !sameChat && prev.Closed != nil {
			keepErr = keepClosed(root, prev)
		}
		r.ChatID = cmp.Or(r.ChatID, prev.ChatID)
		if r.LastUsedAt.IsZero() {
			r.LastUsedAt = prev.LastUsedAt
		}
		// A ticketed record is no plain chat's any more.
		if r.Closed == nil && sameChat && r.Ticket == "" {
			r.Closed = prev.Closed
		}
		r.RecordedAt = prev.RecordedAt
		if r.Totals == nil {
			r.Totals = prev.Totals
		}
		if r.Grilling == nil {
			r.Grilling = prev.Grilling
		}
		if r.Huh == nil {
			r.Huh = prev.Huh
		}
		r.Design = r.Design || prev.Design
	}
	return errors.Join(keepErr, write(path, r))
}

// keepClosed copies the close details of taken, a record another chat is taking,
// to the newest other record of its chat. Without them that chat would drop out
// of the closed chats while it still has a conversation.
func keepClosed(root string, taken Record) error {
	records, listErr := ListReadable(root)
	var newest Record
	for _, r := range records {
		if r.ChatID == taken.ChatID && r.ID != taken.ID && (newest.ID == "" || r.LastUsedAt.After(newest.LastUsedAt)) {
			newest = r
		}
	}
	if newest.ID == "" || newest.Closed != nil && !newest.Closed.At.Before(taken.Closed.At) {
		return listErr
	}
	newest.Closed = taken.Closed
	path, err := recordPath(root, newest.ID)
	if err == nil {
		err = write(path, newest)
	}
	return errors.Join(listErr, err)
}

// AppendHuh adds items to the Huh list of conversation id. A conversation with
// no record is skipped.
func AppendHuh(root, id string, items []HuhItem) error {
	path, err := recordPath(root, id)
	if err != nil {
		return err
	}
	r, err := read(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	r.Huh = append(r.Huh, items...)
	return write(path, r)
}

// SaveGrilling replaces the counted Grilling items of conversation id, keeping
// its Totals. A conversation with no record is skipped. A nil items counts as
// an empty list.
func SaveGrilling(root, id string, items []GrillingItem) error {
	path, err := recordPath(root, id)
	if err != nil {
		return err
	}
	r, err := read(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if items == nil {
		items = []GrillingItem{}
	}
	r.Grilling = items
	return write(path, r)
}

// Read returns the saved record of conversation id; fs.ErrNotExist when none.
func Read(root, id string) (Record, error) {
	path, err := recordPath(root, id)
	if err != nil {
		return Record{}, err
	}
	return read(path)
}

// SaveTotals adds totals to the saved record of conversation id. A
// conversation with no record (an unlinked session) is skipped.
func SaveTotals(root, id string, t Totals) error {
	path, err := recordPath(root, id)
	if err != nil {
		return err
	}
	r, err := read(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	r.Totals = &t
	return write(path, r)
}

// SumTotals adds up the saved totals of the conversations recorded against
// ticket. It reports false when the sum would undercount: recording began after
// the ticket was created (or never began), or a conversation has no totals.
// A ticket with no conversations sums to zero.
func SumTotals(root, ticket string, createdAt time.Time) (Totals, bool, error) {
	return sumTotals(root, createdAt, func(addr string) bool { return addr == ticket })
}

// SumEpicTotals is SumTotals for an epic: it adds up the conversations
// recorded against the epic (label "project:epic") or any of its tickets
// (label "project:epic/id").
func SumEpicTotals(root, epic string, createdAt time.Time) (Totals, bool, error) {
	return sumTotals(root, createdAt, func(addr string) bool {
		return addr == epic || strings.HasPrefix(addr, epic+"/")
	})
}

// SumRecordedTotals adds up the saved totals of the conversations recorded
// against ticket, without SumTotals' check that recording covered the ticket's
// whole life. It reports false when a conversation has no totals.
func SumRecordedTotals(root, ticket string) (Totals, bool, error) {
	return sumRecords(root, func(addr string) bool { return addr == ticket })
}

func sumTotals(root string, createdAt time.Time, match func(addr string) bool) (Totals, bool, error) {
	started, ok, err := Started(root)
	if err != nil || !ok || createdAt.IsZero() || createdAt.Before(started) {
		return Totals{}, false, err
	}
	return sumRecords(root, match)
}

func sumRecords(root string, match func(addr string) bool) (Totals, bool, error) {
	records, err := List(root)
	if err != nil {
		return Totals{}, false, err
	}
	var sum Totals
	for _, r := range records {
		if !match(r.Ticket) {
			continue
		}
		if r.Totals == nil {
			return Totals{}, false, nil
		}
		sum.TotalTokens += r.Totals.TotalTokens
		sum.Cost += r.Totals.Cost
	}
	return sum, true, nil
}

func recordPath(root, id string) (string, error) {
	if id == "" || !filepath.IsLocal(id) || strings.ContainsRune(id, filepath.Separator) {
		return "", fmt.Errorf("bad conversation id %q", id)
	}
	return filepath.Join(root, id+".json"), nil
}

func write(path string, r Record) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// List returns every record, oldest first. A missing root has none.
func List(root string) ([]Record, error) {
	out, err := ListReadable(root)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ErrFolderUnreadable marks a failure to read the folder of the records, as
// opposed to one broken record.
var ErrFolderUnreadable = errors.New("conversations folder unreadable")

// ListReadable is List for a reader that can do without a broken record: it
// returns every record it could read, with the errors of the others joined.
func ListReadable(root string) ([]Record, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFolderUnreadable, err)
	}
	var out []Record
	var bad []error
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		r, err := read(filepath.Join(root, e.Name()))
		if err != nil {
			bad = append(bad, err)
			continue
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b Record) int { return a.RecordedAt.Compare(b.RecordedAt) })
	return out, errors.Join(bad...)
}

func read(path string) (Record, error) {
	var r Record
	data, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, fmt.Errorf("parse %s: %w", path, err)
	}
	return r, nil
}
