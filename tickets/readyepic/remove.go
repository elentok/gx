package readyepic

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketmove"
)

// ErrNotOpen is the refusal for an epic that is not an open Ready epic, or that
// was queued once: it is closed to changes for good.
var ErrNotOpen = errors.New("not an open ready epic that was never queued")

// ErrNoFollowUp is the refusal for a follow-up that no ready ticket holds.
var ErrNoFollowUp = errors.New("no ready ticket holds this follow-up")

// RemoveRequest takes one follow-up out of the project's open Ready epic.
type RemoveRequest struct {
	Project, ProjectDir string
	// Origins are the addresses the follow-up has had; a ticket whose
	// original_address names one of them holds it.
	Origins []string
	NoGit   bool
	// EpicBlocker drops the gx epic blockers nothing needs any more; nil leaves them.
	EpicBlocker BlockerFunc
	// Finish runs under the epics' locks once they are rewritten. When it fails,
	// the epics are put back as they were.
	Finish func() error
}

// Remove removes the follow-up's section from every ready ticket of the waiting
// Ready epics that hold it, and updates what the section fed: the ticket's
// title, original_address, size and files, and the blockers and "Older fix"
// lines that named a removed ticket, in every waiting Ready epic. A ticket left
// with no follow-up goes, and its epic goes when only the code review ticket is
// left. Whether an epic was queued is checked under the locks, so a queue action
// cannot slip between.
func Remove(req RemoveRequest) (err error) {
	all, unlock, err := lockWaiting(req.Project, req.ProjectDir, ticketmove.LockEpics)
	if err != nil {
		return err
	}
	epics := slices.DeleteFunc(all, func(e tickets.Epic) bool { return !waiting(e) })
	locked := false
	defer func() {
		if !locked {
			unlock()
		}
	}()
	// Look again under the locks: a queue action may have won the race.
	if err := holder(req); err != nil {
		return err
	}
	for _, e := range epics {
		restore, err2 := snapshot(e.Path)
		if err2 != nil {
			return err2
		}
		defer func() {
			if err != nil {
				err = errors.Join(err, restore())
			}
		}()
	}

	if err := removeFrom(req, epics); err != nil {
		return err
	}
	if req.Finish != nil {
		if err = req.Finish(); err != nil {
			return err
		}
	}
	unlock()
	locked = true
	if req.EpicBlocker == nil {
		return nil
	}
	return Recompute(req.Project, req.ProjectDir, req.NoGit, NewWaits{}, req.EpicBlocker)
}

// removeFrom takes the follow-up out of epics, whose locks the caller holds.
func removeFrom(req RemoveRequest, epics []tickets.Epic) error {
	gone := make([][]string, len(epics))
	var goneAddrs, edited []string
	changed := make([]bool, len(epics))
	for i, e := range epics {
		ids, paths, err := strip(e, req.Origins)
		if err != nil {
			return err
		}
		gone[i], changed[i] = ids, len(ids)+len(paths) > 0
		edited = append(edited, paths...)
		for _, id := range ids {
			goneAddrs = append(goneAddrs, e.Name+"/"+id)
		}
	}
	if !slices.Contains(changed, true) {
		return ErrNoFollowUp
	}
	for i, e := range epics {
		var err error
		if edited, err = release(e, gone[i], goneAddrs, edited); err != nil {
			return err
		}
	}
	for i, e := range epics {
		if !changed[i] {
			continue
		}
		left := tickets.LoadEpicAt(e.Path)
		empty := !slices.ContainsFunc(left.Tickets, func(t tickets.Ticket) bool { return t.Type != string(schema.TypeCodeReview) })
		var err error
		if empty {
			err = os.RemoveAll(e.Path)
		} else {
			err = syncReviewWindow(e.Path)
		}
		if err != nil {
			return err
		}
	}
	return tickets.ValidateTickets(req.ProjectDir, edited)
}

// holder checks that a waiting Ready epic holds one of the origins and that no
// queued one does.
func holder(req RemoveRequest) error {
	epics, err := tickets.Load(req.ProjectDir)
	if err != nil {
		return err
	}
	held := false
	for _, e := range epics {
		if !e.ReadyFollowUps || !slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool { return holds(t, req.Origins) }) {
			continue
		}
		// An epic that was ever queued, newer or older, never changes.
		if !e.QueuedAt.IsZero() {
			return ErrNotOpen
		}
		held = true
	}
	if !held {
		return ErrNoFollowUp
	}
	return nil
}

func holds(t tickets.Ticket, origins []string) bool {
	return slices.ContainsFunc(origins, func(o string) bool { return t.OriginalAddress.Has(o) })
}

// strip takes the follow-up out of each ticket that holds it. It returns the
// ids of the removed tickets and the paths of the edited ones.
func strip(epic tickets.Epic, origins []string) (gone, edited []string, err error) {
	for _, t := range epic.Tickets {
		if !holds(t, origins) {
			continue
		}
		path := t.FilePath()
		if len(t.OriginalAddress) == 1 {
			if err := errors.Join(os.Remove(path), removeIfThere(ticketlog.LogPath(path))); err != nil {
				return nil, nil, err
			}
			gone = append(gone, t.Identifier)
			continue
		}
		err := schema.UpdateTicketWithBody(path, func(st *schema.Ticket, body *string) {
			for _, o := range origins {
				if st.OriginalAddress.Has(o) {
					dropMember(st, body, o)
				}
			}
		})
		if err != nil {
			return nil, nil, err
		}
		edited = append(edited, path)
	}
	return gone, edited, nil
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// dropMember removes follow-up addr from one ticket: its blocks in the body, its
// share of the size and files, and its place in the title and original_address.
func dropMember(st *schema.Ticket, body *string, addr string) {
	var size, files []string // size: the removed member's lines
	for _, name := range append(slices.Clone(PartSections), followUpsHeading) {
		blocks := splitBlocks(schema.Section(*body, name))
		var kept []memberBlock
		for _, b := range blocks {
			if b.addr != addr {
				kept = append(kept, b)
				continue
			}
			if name == followUpsHeading {
				size = append(size, b.lines...)
			}
		}
		if len(kept) == len(blocks) {
			continue
		}
		*body = schema.SetSection(*body, name, joinBlocks(kept))
	}
	var plain, window int
	for _, l := range size {
		if n, _ := fmt.Sscanf(l, "- Size: %d plain, %d work", &plain, &window); n == 2 {
			st.PlainEstimate = max(0, st.PlainEstimate-plain)
			st.ExpectedContextWindow = max(0, st.ExpectedContextWindow-window)
		}
	}
	st.OriginalAddress = slices.DeleteFunc(slices.Clone(st.OriginalAddress), func(a string) bool { return a == addr })
	var title string
	for i, b := range splitBlocks(schema.Section(*body, followUpsHeading)) {
		for _, l := range b.lines {
			if f, ok := strings.CutPrefix(l, "- Files: "); ok {
				for _, name := range strings.Split(f, ", ") {
					if !slices.Contains(files, name) {
						files = append(files, name)
					}
				}
			}
			if t, ok := strings.CutPrefix(l, titlePrefix); ok && i == 0 {
				title = t
			}
		}
	}
	st.Files = files
	*body = setTitle(*body, title, len(st.OriginalAddress)-1)
}

// memberBlock is one "### From <address>" block of a section.
type memberBlock struct {
	addr  string
	lines []string
}

// splitBlocks cuts a section into its follow-up blocks, outside code fences.
func splitBlocks(text string) []memberBlock {
	var out []memberBlock
	fenced := false
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		}
		if rest, ok := strings.CutPrefix(line, fromPrefix); ok && !fenced {
			out = append(out, memberBlock{addr: strings.TrimSpace(rest)})
		}
		if len(out) > 0 {
			out[len(out)-1].lines = append(out[len(out)-1].lines, line)
		}
	}
	return out
}

func joinBlocks(blocks []memberBlock) string {
	parts := make([]string, len(blocks))
	for i, b := range blocks {
		parts[i] = strings.TrimSpace(strings.Join(b.lines, "\n"))
	}
	return strings.Join(parts, "\n\n")
}

// setTitle rewrites the H1 to title, with "and N more" for N further follow-ups.
// Without a saved title the H1 keeps its own text and only the suffix changes.
func setTitle(body, title string, others int) string {
	if title != "" {
		lines := strings.Split(body, "\n")
		for i, l := range lines {
			if strings.HasPrefix(l, "# ") {
				lines[i] = "# " + title
				break
			}
		}
		body = strings.Join(lines, "\n")
	}
	return retitle(body, others)
}

// release drops, from every ticket left in epic, the blockers on the ids removed
// from it and the "Older fix" lines that name a ticket removed from any epic.
func release(epic tickets.Epic, gone, goneAddrs, edited []string) ([]string, error) {
	if len(goneAddrs) == 0 {
		return edited, nil
	}
	for _, t := range epic.Tickets {
		if slices.Contains(gone, t.Identifier) {
			continue
		}
		path := t.FilePath()
		changed := false
		err := schema.UpdateTicketWithBody(path, func(st *schema.Ticket, body *string) {
			before := len(st.BlockedBy)
			st.BlockedBy = slices.DeleteFunc(st.BlockedBy, func(b schema.TicketID) bool { return slices.Contains(gone, string(b)) })
			changed = len(st.BlockedBy) != before
			if next := dropOlder(*body, goneAddrs); next != *body {
				*body, changed = next, true
			}
		})
		if err != nil {
			return nil, err
		}
		if changed && !slices.Contains(edited, path) {
			edited = append(edited, path)
		}
	}
	return edited, nil
}

// dropOlder removes the "Older fix" lines that name one of addrs, and the whole
// section when none is left. An address names a ticket as epic/id, after the project.
func dropOlder(body string, addrs []string) string {
	section := schema.Section(body, olderHeading)
	if section == "" {
		return body
	}
	var kept []string
	for line := range strings.SplitSeq(section, "\n") {
		if a, ok := strings.CutPrefix(line, "- `"); ok {
			a, _, _ = strings.Cut(a, "`")
			if slices.ContainsFunc(addrs, func(g string) bool { return strings.HasSuffix(a, ":"+g) || a == g }) {
				continue
			}
		}
		kept = append(kept, line)
	}
	text := strings.TrimSpace(strings.Join(kept, "\n"))
	if text == strings.TrimSpace(section) {
		return body
	}
	if text == "" {
		return dropSection(body, olderHeading)
	}
	return schema.SetSection(body, olderHeading, text)
}

// dropSection deletes the "## heading" section, outside code fences.
func dropSection(body, heading string) string {
	var out []string
	skip, fenced := false, false
	for _, line := range strings.SplitAfter(body, "\n") {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		if !fenced && strings.HasPrefix(line, "## ") {
			skip = strings.TrimSpace(line[3:]) == heading
		}
		if !skip {
			out = append(out, line)
		}
	}
	return strings.TrimRight(strings.Join(out, ""), "\n") + "\n"
}

// snapshot reads every file of the epic and returns what writes them back.
func snapshot(epicPath string) (restore func() error, err error) {
	files := map[string][]byte{}
	err = filepath.WalkDir(epicPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".alloc.lock" {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = data
		return err
	})
	if err != nil {
		return nil, err
	}
	return func() error {
		var errs []error
		for path, data := range files {
			errs = append(errs, os.MkdirAll(filepath.Dir(path), 0o755), fsutil.WriteFileAtomic(path, data))
		}
		return errors.Join(errs...)
	}, nil
}
