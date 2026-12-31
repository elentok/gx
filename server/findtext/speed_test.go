package findtext_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/findtext"
	"github.com/elentok/gx/server/sessions/convrecord"
	"github.com/elentok/gx/server/sessions/sessmeta"
	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
)

type nothing struct{}

func (nothing) Open() (wirelist.FollowUpList, error) { return wirelist.FollowUpList{}, nil }

type noChatDrafts struct{}

func (noChatDrafts) List() ([]ops.ChatDraft, error) { return nil, nil }
func (noChatDrafts) File(string) string             { return "" }

type noDesignDrafts struct{}

func (noDesignDrafts) List() ([]ops.DesignDraftItem, error) { return nil, nil }
func (noDesignDrafts) File(string) string                   { return "" }

type codexHome string

func (h codexHome) CodexHome() (string, error) { return string(h), nil }
func (h codexHome) EnvHome() (string, error)   { return string(h), nil }
func (codexHome) OnMapEpic(string) bool        { return false }

// rig is a Searcher over one Claude folder, a list of sessions and a clock.
type rig struct {
	*findtext.Searcher
	t      *testing.T
	metas  []sessmeta.Meta
	claude string
	now    time.Time
	log    bytes.Buffer
}

func (r *rig) ListSessionMetas() ([]sessmeta.Meta, error) { return r.metas, nil }
func (r *rig) MetaFile(id string) string                  { return filepath.Join(r.claude, id) }

func newRig(t *testing.T) *rig {
	t.Helper()
	config := t.TempDir()
	r := &rig{t: t, claude: filepath.Join(config, "projects"), now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	log := slog.New(slog.NewTextHandler(&r.log, nil))
	r.Searcher = &findtext.Searcher{
		Loaded:      func() map[string][]tickets.Epic { return nil },
		ProjectName: filepath.Base,
		FollowUps:   nothing{}, ChatDrafts: noChatDrafts{}, DesignDrafts: noDesignDrafts{},
		Sessions: r,
		Place: func(all []wire.SessionInfo) (out []wire.SessionPlacement) {
			for _, s := range all {
				out = append(out, wire.SessionPlacement{Session: s.ID, Kind: wire.PlacementChat})
			}
			return out
		},
		Conv:  &convrecord.Recorder{Dir: t.TempDir(), Log: log, Host: codexHome(t.TempDir())},
		Env:   []string{"HOME=" + t.TempDir(), "CLAUDE_CONFIG_DIR=" + config},
		Cache: &findtext.Cache{Now: func() time.Time { return r.now }},
		Log:   log,
	}
	return r
}

// say writes the conversation n and returns its file.
func (r *rig) say(n int, text string) string {
	r.t.Helper()
	path := claudeFile(r.claude, conversationID(n))
	writeConversation(r.t, path, said("user", text))
	return path
}

func (r *rig) found(query string) []string {
	r.t.Helper()
	res, err := r.Search(context.Background(), query)
	if err != nil {
		r.t.Fatal(err)
	}
	return rows(res)
}

func (r *rig) expect(query string, want ...string) {
	r.t.Helper()
	if got := r.found(query); !slices.Equal(got, want) {
		r.t.Errorf("search %q = %q, want %q", query, got, want)
	}
}

func TestFindText_ReadsAChangedFileAgain(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.say(1, "about mango")
	r.metas = []sessmeta.Meta{session("s1", "claude", "One", conversationID(1), wire.SessionIdle)}
	r.expect("mango", "chat s1 One|about mango")

	r.say(1, "about tamarind now")
	r.expect("tamarind", "chat s1 One|about tamarind now")
}

func TestFindText_RebuildsTheLookupAfterTenSeconds(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.expect("mango")

	path := r.say(1, "about mango")
	r.metas = []sessmeta.Meta{session("s1", "claude", "Kumquat", conversationID(1), wire.SessionIdle)}
	r.now = r.now.Add(9 * time.Second)
	r.expect("kumquat", "chat s1 Kumquat|")
	r.expect("mango")
	r.now = r.now.Add(time.Second)
	r.expect("mango", "chat s1 Kumquat|about mango")

	// The text of a conversation no open item uses is dropped: once the file
	// cannot be read, a chat that comes back has nothing kept.
	held := r.metas
	r.metas = nil
	r.now = r.now.Add(10 * time.Second)
	r.expect("mango")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	r.metas = held
	r.expect("mango")
}

// cancelAfter is a context that reads as cancelled from its n-th check on.
type cancelAfter struct {
	context.Context
	n int
}

func (c *cancelAfter) Err() error {
	if c.n--; c.n < 0 {
		return context.Canceled
	}
	return nil
}

func TestFindText_CancelledSearchKeepsWhatItReadAndFailsNoOther(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	first := r.say(1, "about mango")
	r.say(2, "about guava")
	record := conversations.Record{ID: conversationID(1), ChatID: conversationID(2), Harness: "claude", Kind: conversations.KindSession}
	if err := conversations.Save(r.Conv.Dir, record); err != nil {
		t.Fatal(err)
	}
	r.metas = []sessmeta.Meta{session("s1", "claude", "One", conversationID(2), wire.SessionIdle)}

	// The held conversations are read oldest used first: the record's, then the
	// session's. The cancel lands between them.
	other := make(chan []string)
	go func() {
		res, err := r.Search(context.Background(), "guava")
		if err != nil {
			t.Error(err)
		}
		other <- rows(res)
	}()
	if _, err := r.Search(&cancelAfter{Context: context.Background(), n: 1}, "guava"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled search = %v, want context.Canceled", err)
	}
	if got, want := <-other, []string{"chat s1 One|about guava"}; !slices.Equal(got, want) {
		t.Errorf("concurrent search = %q, want %q", got, want)
	}

	if err := os.Chmod(first, 0); err != nil {
		t.Fatal(err)
	}
	r.expect("mango", "chat s1 One|about mango")
}

func TestFindText_SkipsAMissingAndAnUnreadableFile(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	gone := r.say(1, "about mango")
	locked := r.say(2, "about mango")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	r.metas = []sessmeta.Meta{
		session("s1", "claude", "Gone", conversationID(1), wire.SessionIdle),
		session("s2", "claude", "Locked", conversationID(2), wire.SessionIdle),
	}
	r.expect("locked", "chat s2 Locked|")
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	r.expect("mango")
	r.expect("mango")
	r.expect("gone", "chat s1 Gone|")
	if n := strings.Count(r.log.String(), "level=WARN"); n != 1 {
		t.Errorf("warnings = %d, want 1:\n%s", n, r.log.String())
	}
}
