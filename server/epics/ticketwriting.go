package epics

import (
	"errors"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/designs/ticketwriting"
	"github.com/elentok/gx/server/wire"
	wiretw "github.com/elentok/gx/server/wire/ticketwriting"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/ticketspec"
)

// publishedSlugs maps the slug of each ticket of impl to its ID.
func publishedSlugs(impl tickets.Epic) map[string]string {
	published := map[string]string{}
	for _, t := range impl.Tickets {
		_, slug, _ := strings.Cut(strings.TrimSuffix(filepath.Base(t.FilePath()), ".md"), "-")
		published[slug] = t.DisplayNumber()
	}
	return published
}

// writtenCounts counts m's drafted tickets and those written, by the rules of
// the detail's progress. It reads no transcript, so the list can call it. total
// is zero without drafts, and for a progress file that does not parse, which the
// detail logs.
func writtenCounts(m tickets.Epic, impls ...tickets.Epic) (written, total int) {
	progress, err := ticketspec.ReadProgress(ticketspec.DraftManifestPath(m.Path))
	if err != nil {
		return 0, 0
	}
	published := map[string]string{}
	for _, impl := range impls {
		maps.Copy(published, publishedSlugs(impl))
	}
	built := ticketwriting.Build(ticketwriting.Input{Rows: progress.Tickets, Published: published})
	return built.Written, built.Total
}

// ticketWriting is the ticket-writing progress of the map at address, nil while
// its drafts folder holds no manifest. impl is the zero Epic before publish.
func (s *Epics) ticketWriting(address string, m, impl tickets.Epic) *wiretw.TicketWriting {
	path := ticketspec.DraftManifestPath(m.Path)
	published := publishedSlugs(impl)
	var implIDs []string
	for _, t := range impl.Tickets {
		implIDs = append(implIDs, t.Identifier)
	}

	manifest, err := ticketspec.ParseManifest(path, implIDs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var order []string
	if err != nil {
		// A manifest being edited still has progress to show, without numbers.
		s.Log.Warn("epics: draft manifest", "epic", address, "err", err)
	} else {
		for _, e := range manifest.Entries {
			order = append(order, e.Slug)
		}
	}
	progress, err := ticketspec.ReadProgress(path)
	if err != nil {
		s.Log.Warn("epics: draft progress", "epic", address, "err", err)
		return nil
	}

	runs, main := s.designRuns(address)
	out := ticketwriting.Build(ticketwriting.Input{
		Rows: progress.Tickets, Order: order, Published: published,
		Runs: runs, Main: main, StartedAt: progress.StartedAt,
	})
	return &out
}

// designRuns reads the subagent runs of every Design session of the map, and
// the main session: the one the Design page shows.
func (s *Epics) designRuns(address string) ([]ticketwriting.Run, ticketwriting.Main) {
	sessions := slices.DeleteFunc(s.listSessions(), func(i wire.SessionInfo) bool {
		return !i.Design || oneoff.EpicAddress(i.Ticket) != address
	})
	// Live sessions first, latest run start first; then the latest exited one.
	slices.SortStableFunc(sessions, func(a, b wire.SessionInfo) int {
		aExited, bExited := a.Status.State == wire.SessionExited, b.Status.State == wire.SessionExited
		switch {
		case aExited != bExited && aExited:
			return 1
		case aExited != bExited:
			return -1
		case aExited:
			return b.StatusChangedAt.Compare(a.StatusChangedAt)
		}
		return b.RunStartedAt.Compare(a.RunStartedAt)
	})

	var runs []ticketwriting.Run
	var main ticketwriting.Main
	for n, info := range sessions {
		own, current, err := s.SubagentRuns(info.ID)
		if err != nil {
			s.Log.Warn("epics: subagent runs", "session", info.ID, "err", err)
		}
		for _, r := range own {
			runs = append(runs, ticketwriting.Run{SessionID: info.ID, SubagentRun: r})
		}
		if n == 0 {
			state := info.Status.State
			main = ticketwriting.Main{
				SessionID:   info.ID,
				Codex:       info.Harness == string(harness.Codex),
				Working:     state == wire.SessionStarting || state == wire.SessionWorking,
				CurrentCall: current,
			}
		}
	}
	return runs, main
}
