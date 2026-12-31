// Package findtext searches the text of every open item for one phrase.
package findtext

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/elentok/gx/server/sessions/chattext"
	"github.com/elentok/gx/server/sessions/convrecord"
	"github.com/elentok/gx/server/sessions/sessmeta"
	"github.com/elentok/gx/server/wire"
	wirefind "github.com/elentok/gx/server/wire/findtext"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
)

const (
	rowLimit = 50
	// minQuery is in runes: one letter matches nearly everything.
	minQuery = 2
)

// FollowUps is the part of the Follow-ups page the search reads.
type FollowUps interface {
	Open() (wirelist.FollowUpList, error)
}

// ChatDrafts is the part of the chat draft store the search reads.
type ChatDrafts interface {
	List() ([]ops.ChatDraft, error)
	File(id string) string
}

// DesignDrafts is the part of the Design draft store the search reads.
type DesignDrafts interface {
	List() ([]ops.DesignDraftItem, error)
	File(id string) string
}

// Searcher searches the loaded ticket index and the drafts. A nil Log drops the
// warnings.
type Searcher struct {
	// Loaded is each project's epics by project dir.
	Loaded      func() map[string][]tickets.Epic
	ProjectName func(dir string) string
	// FollowUps decides which follow-ups are open, so that the rule has one home.
	FollowUps    FollowUps
	ChatDrafts   ChatDrafts
	DesignDrafts DesignDrafts
	Sessions     Sessions
	// Place is the sidebar's rule for which sessions it shows as chats.
	Place func([]wire.SessionInfo) []wire.SessionPlacement
	Conv  *convrecord.Recorder
	Env   []string
	// Cache is shared by every search.
	Cache *Cache
	Log   *slog.Logger
}

// Sessions is the part of the session manager the search reads.
type Sessions interface {
	ListSessionMetas() ([]sessmeta.Meta, error)
	MetaFile(id string) string
}

// Search returns the items that contain query, ignoring case: name matches
// first, and the most recently changed first within each group. It stops between
// two conversation files once ctx is cancelled.
func (s *Searcher) Search(ctx context.Context, query string) (wirefind.Result, error) {
	log := cmp.Or(s.Log, slog.New(slog.DiscardHandler))
	f := finder{ctx: ctx, log: log, cache: s.Cache, used: map[string]bool{}, phrase: strings.ToLower(strings.TrimSpace(query))}
	if utf8.RuneCountInString(f.phrase) < minQuery {
		return f.result(), nil
	}
	open, err := s.FollowUps.Open()
	if err != nil {
		return wirefind.Result{}, err
	}
	metas, err := s.Sessions.ListSessionMetas()
	if err != nil {
		return wirefind.Result{}, err
	}
	if f.look, err = s.Cache.lookup(s.Conv, s.Env, log); err != nil {
		return wirefind.Result{}, err
	}
	// The page's rows carry no body, so it comes from the loaded ticket.
	followUps := map[string]tickets.Ticket{}
	for dir, epics := range s.Loaded() {
		project := s.ProjectName(dir)
		for _, e := range epics {
			if e.Name == tickets.ArchivedFollowUpsEpic || oneoff.IsOneOffEpic(e) {
				continue
			}
			epicAddress := project + ":" + e.Name
			for _, t := range e.Tickets {
				address := epicAddress + "/" + t.DisplayNumber()
				switch {
				case t.ReadErr != "":
					f.warn(t.FilePath(), t.ReadErr)
				case e.Name == tickets.FollowUpsEpic:
					followUps[address] = t
				default:
					f.ticket(wirefind.ItemKindTicket, project, address, t)
				}
			}
			if e.Name != tickets.FollowUpsEpic {
				f.epic(project, epicAddress, e)
			}
		}
	}
	for _, row := range slices.Concat(open.Asking, open.Failed, open.Judging, open.Waiting) {
		if t, ok := followUps[row.Address]; ok {
			f.ticket(wirefind.ItemKindFollowUp, row.Project, row.Address, t)
		}
	}
	f.chatDrafts(s.ChatDrafts)
	f.designDrafts(s.DesignDrafts)
	f.chats(metas, s.Place, s.Sessions.MetaFile)
	if f.err != nil {
		return wirefind.Result{}, f.err
	}
	s.Cache.prune(f.look, f.used)
	return f.result(), nil
}

type match struct {
	row     wirefind.Row
	changed time.Time
}

// finder collects the matches of one search.
type finder struct {
	ctx     context.Context
	log     *slog.Logger
	cache   *Cache
	look    *lookup
	phrase  string // lower case
	matches []match
	// used are the conversation files of every item seen, matching or not.
	used map[string]bool
	// err is ctx's, once it stopped the reading.
	err error
}

func (f *finder) ticket(kind wirefind.ItemKind, project, address string, t tickets.Ticket) {
	row := wirefind.Row{Kind: kind, Name: t.Title, Project: project, Address: address}
	f.add(row, t.Body, t.FilePath())
}

func (f *finder) epic(project, address string, e tickets.Epic) {
	path := filepath.Join(e.Path, "ticket.md")
	if !e.HasTicketMD {
		// Unreadable is not the same as absent: without the file, the folder
		// name is still the epic's.
		if _, err := tickets.ReadEpicTicketMD(e.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			f.warn(path, err.Error())
			return
		}
	}
	kind := wirefind.ItemKindEpic
	switch {
	case e.IsInitiative:
		kind = wirefind.ItemKindInitiative
	case e.IsMap:
		kind = wirefind.ItemKindDesign
	}
	row := wirefind.Row{Kind: kind, Name: e.Name, Project: project, Address: address}
	var files []conversationFile
	if kind == wirefind.ItemKindDesign {
		files = f.designFiles(address)
	}
	f.addWith(row, e.Body, []string{path}, files)
}

func (f *finder) chatDrafts(store ChatDrafts) {
	drafts, err := store.List()
	if err != nil {
		f.warn("chat drafts", err.Error())
		return
	}
	for _, d := range drafts {
		row := wirefind.Row{Kind: wirefind.ItemKindChatDraft, Name: d.Label, Project: d.Project, Address: d.ID}
		f.add(row, d.Name+"\n"+d.Brief, store.File(d.ID))
	}
}

func (f *finder) designDrafts(store DesignDrafts) {
	drafts, err := store.List()
	if err != nil {
		f.warn("design drafts", err.Error())
		return
	}
	for _, d := range drafts {
		row := wirefind.Row{Kind: wirefind.ItemKindDesignDraft, Name: d.Label, Project: d.Project, Address: d.ID}
		f.add(row, d.Slug+"\n"+d.Idea, store.File(d.ID))
	}
}

// add keeps row when its name or one line of its text holds the phrase. path is
// the file the text comes from.
func (f *finder) add(row wirefind.Row, text, path string) {
	f.addWith(row, text, []string{path}, nil)
}

// addWith is add for an item that also has conversations. paths are the files of
// its name and text; the newest of all its files dates the item.
func (f *finder) addWith(row wirefind.Row, text string, paths []string, conversations []conversationFile) {
	conversations = slices.DeleteFunc(conversations, func(c conversationFile) bool { return c.path == "" })
	for _, c := range conversations {
		f.used[c.path] = true
	}
	if !f.contains(row.Name) {
		line, ok := chattext.MatchingLine([]string{text}, f.phrase)
		for _, c := range conversations {
			if ok || f.cancelled() {
				break
			}
			line, ok = chattext.MatchingLine(f.cache.text(c, f.log), f.phrase)
		}
		if !ok {
			return
		}
		row.Line = line
	}
	var changed time.Time
	newest := func(path string) error {
		info, err := os.Stat(path)
		if err == nil && info.ModTime().After(changed) {
			changed = info.ModTime()
		}
		return err
	}
	for _, path := range paths {
		if err := newest(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			f.warn(path, err.Error())
			return
		}
	}
	for _, c := range conversations {
		// Reading it warned already, and the item is still found by its other text.
		_ = newest(c.path)
	}
	f.matches = append(f.matches, match{row: row, changed: changed})
}

func (f *finder) cancelled() bool {
	if f.err == nil {
		f.err = f.ctx.Err()
	}
	return f.err != nil
}

func (f *finder) contains(s string) bool { return strings.Contains(strings.ToLower(s), f.phrase) }

func (f *finder) warn(path, reason string) {
	f.log.Warn("find text: skip", "path", path, "err", reason)
}

func (f *finder) result() wirefind.Result {
	slices.SortFunc(f.matches, func(a, b match) int {
		return cmp.Or(
			// A name match has no line, and "" sorts before every line.
			cmp.Compare(min(len(a.row.Line), 1), min(len(b.row.Line), 1)),
			b.changed.Compare(a.changed),
			cmp.Compare(a.row.Address, b.row.Address),
		)
	})
	rows := []wirefind.Row{}
	for _, m := range f.matches[:min(len(f.matches), rowLimit)] {
		rows = append(rows, m.row)
	}
	return wirefind.Result{Rows: rows, Total: len(f.matches)}
}
