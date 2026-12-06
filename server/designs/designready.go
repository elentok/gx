package designs

import (
	"path/filepath"

	"github.com/elentok/gx/tickets"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// readySeedMark is taken once, by the first scan of a server that has never
// run this code. That scan marks the Designs already at Branch or Done as
// sent, so installing the version does not announce old Designs.
const readySeedMark = "design-ready:seeded"

func readyMark(project, implEpic string) string { return "design-ready:" + project + "/" + implEpic }

// ticketCounts maps each epic's directory name to its ticket count.
func ticketCounts(epics []tickets.Epic) map[string]int {
	counts := map[string]int{}
	for _, e := range epics {
		counts[filepath.Base(e.Path)] = len(e.Tickets)
	}
	return counts
}

// sliceEpics is the epic name of each Slice of the Design. An empty list is
// the single first Slice, as for a Design that stores none.
func sliceEpics(design string, list []sliceslist.Entry) []string {
	if len(list) == 0 {
		return []string{sliceslist.FirstEpic(design)}
	}
	out := make([]string, len(list))
	for i, e := range list {
		out[i] = e.Epic
	}
	return out
}

// sendReady sends the one Ready message for a map that just moved to Branch,
// when its first Slice's epic exists and has no mark yet. The count sums every
// Slice in the store; the link and subject are the first Slice's. A mark that
// cannot be taken sends nothing: a message may be lost, never doubled. The
// mark keeps it once across restarts, as the first scan of a run treats every
// Design as moved.
func (s *Designs) sendReady(project, epic string, list []sliceslist.Entry, counts map[string]int) {
	epics := sliceEpics(epic, list)
	first := epics[0]
	if _, ok := counts[first]; !ok {
		return
	}
	n := 0
	for _, name := range epics {
		n += counts[name]
	}
	isNew, err := s.chat.MarkOnce(readyMark(project, first))
	if err != nil {
		s.log.Warn("design ready mark", "map", project+":"+epic, "err", err)
		return
	}
	if isNew {
		s.chat.DesignReady(project, s.projects.ChatOverride(project), epic, first, n, epicLink(s.webURL(), project, first))
	}
}

// readySeeded reports whether this scan may send. The first scan ever (the
// seed mark is new) marks every Design at Branch or Done and sends nothing, so
// it reports false. An unreadable mark store also reports false.
func (s *Designs) readySeeded() bool {
	if s.seeded.Load() {
		return true
	}
	isNew, err := s.chat.MarkOnce(readySeedMark)
	if err != nil {
		s.log.Warn("design ready seed mark", "err", err)
		return false
	}
	if !isNew {
		s.seeded.Store(true)
		return true
	}
	s.seedReady()
	s.seeded.Store(true)
	return false
}

// seedReady marks every existing Design at Branch or Done as sent.
func (s *Designs) seedReady() {
	dirs, err := tickets.ProjectDirs(s.ticketStore)
	if err != nil {
		return
	}
	for _, dir := range dirs {
		epics, _ := s.idx.EpicsOf(dir)
		for _, e := range epics {
			if e.IsMap && pastBranchStep(tickets.DesignStep(tickets.LoadEpicTicketMD(e.Path).DesignStep)) {
				first := sliceEpics(filepath.Base(e.Path), e.Slices)[0]
				if _, err := s.chat.MarkOnce(readyMark(tickets.ProjectName(dir), first)); err != nil {
					s.log.Warn("design ready seed", "err", err)
				}
			}
		}
	}
}

// epicLink is the epic's page under base; empty when the web listener is off.
func epicLink(base, project, epic string) string {
	if base == "" {
		return ""
	}
	return base + "/#/e/" + project + ":" + epic
}
