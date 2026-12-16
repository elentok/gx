package readyepic

import (
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

const (
	olderHeading = "Older fix"
	// maxFixRunes keeps the description of an older fix short.
	maxFixRunes = 400
)

// Newer is a ready ticket that may have to wait for older ones.
type Newer struct {
	Address, Epic, ID string
	Created           time.Time
	// Origins are the follow-ups it was made from.
	Origins []string
	Files   []string
	// Named are the addresses of older tickets it already waits for: the one
	// the Judge named as the same cause, or those its body lists.
	Named []string
}

// Older is an unbuilt ticket a newer one waits for.
type Older struct {
	Address tickets.Address
	Epic    tickets.Epic
	Ticket  tickets.Ticket
}

// filesOf are the files t names: the saved cited files and those its body names.
func filesOf(t tickets.Ticket) []string {
	files := ticketspec.TouchedFiles(t.Body)
	if st, err := schema.ParseTicket(t.FilePath()); err == nil {
		files = append(files, st.Files...)
	}
	return files
}

func isJudged(t tickets.Ticket) bool {
	return t.Type == string(schema.TypeImplement) && len(t.OriginalAddress) > 0
}

func addressOf(project string, e tickets.Epic, t tickets.Ticket) tickets.Address {
	return tickets.Address{Project: project, Epic: e.Name, ID: t.Identifier}
}

func newerOf(project string, e tickets.Epic, t tickets.Ticket) Newer {
	return Newer{
		Address: addressOf(project, e, t).String(), Epic: e.Name, ID: t.Identifier, Created: t.CreatedAt,
		Origins: t.OriginalAddress, Files: filesOf(t), Named: namedOlder(t.Body),
	}
}

// Olders are the unbuilt tickets, made by gx from judged follow-ups in a Ready
// epic of all, that n waits for: strictly older, and sharing a cause or a file.
// A shared folder alone is no reason to wait. A code review ticket and a ticket
// a person added never count.
func Olders(project string, all []tickets.Epic, noGit bool, n Newer) []Older {
	var out []Older
	for _, e := range all {
		if !e.ReadyFollowUps {
			continue
		}
		for _, t := range e.Tickets {
			// The id breaks a tie in one epic, as the stamp has a coarse clock.
			older := t.CreatedAt.Before(n.Created) ||
				(t.CreatedAt.Equal(n.Created) && e.Name == n.Epic && t.Identifier < n.ID)
			if !isJudged(t) || !candidates.Unbuilt(e, t, noGit) || !older {
				continue
			}
			addr := addressOf(project, e, t)
			if slices.Equal(t.OriginalAddress, n.Origins) {
				continue
			}
			names := append(slices.Clone(t.OriginalAddress), addr.String())
			related := slices.ContainsFunc(n.Named, func(a string) bool { return slices.Contains(names, a) })
			if !related {
				theirs := filesOf(t)
				related = slices.ContainsFunc(n.Files, func(f string) bool { return slices.Contains(theirs, f) })
			}
			if related {
				out = append(out, Older{Address: addr, Epic: e, Ticket: t})
			}
		}
	}
	return out
}

// NeededEpics are the other Ready epics whose unbuilt tickets a ticket of open
// still waits for, in order of first need.
func NeededEpics(project string, all []tickets.Epic, noGit bool, open tickets.Epic) []string {
	var needed []string
	for _, t := range open.Tickets {
		if !isJudged(t) || !candidates.Unbuilt(open, t, noGit) {
			continue
		}
		n := newerOf(project, open, t)
		for _, o := range Olders(project, all, noGit, n) {
			if o.Epic.Name != open.Name && !slices.Contains(needed, o.Epic.Name) {
				needed = append(needed, o.Epic.Name)
			}
		}
	}
	return needed
}

// namedOlder are the addresses the "Older fix" section of body lists, each at
// the start of a bullet inside backticks.
func namedOlder(body string) []string {
	var out []string
	for line := range strings.SplitSeq(schema.Section(body, olderHeading), "\n") {
		if rest, ok := strings.CutPrefix(line, "- `"); ok {
			if addr, _, ok := strings.Cut(rest, "`"); ok {
				out = append(out, addr)
			}
		}
	}
	return out
}

// describe is one bullet of the "Older fix" section: where the older ticket is
// and what it builds.
func describe(o Older) string {
	title := o.Address.String()
	for line := range strings.SplitSeq(o.Ticket.Body, "\n") {
		if t, ok := strings.CutPrefix(line, "# "); ok {
			title = t
			break
		}
	}
	var fix []string
	for line := range strings.SplitSeq(schema.Section(o.Ticket.Body, "What to build"), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			fix = append(fix, line)
		}
	}
	text := []rune(strings.Join(fix, " "))
	if len(text) > maxFixRunes {
		text = append(text[:maxFixRunes], '…')
	}
	return "- `" + o.Address.String() + "` " + title + ". Fix: " + string(text)
}

// BlockerFunc adds or removes one gx epic blocker: epic is the Ready epic's
// name and blocker the earlier epic's name.
type BlockerFunc func(epic, blocker string, remove bool) error

// Recompute makes the epic blockers of every Ready epic match what its tickets
// need: a gx-added blocker that no ticket needs any more is removed. With add
// set, a needed blocker the open epic lacks is added too. It never touches a
// blocker a person added.
func Recompute(project, projectDir string, noGit, add bool, apply BlockerFunc) error {
	all, err := tickets.LoadResolved(project, projectDir)
	if err != nil {
		return err
	}
	for _, e := range all {
		if !e.ReadyFollowUps {
			continue
		}
		needed := NeededEpics(project, all, noGit, e)
		if add && e.QueuedAt.IsZero() {
			for _, b := range needed {
				if !slices.Contains(e.BlockedBy, b) {
					if err := apply(e.Name, b, false); err != nil {
						return err
					}
				}
			}
		}
		for _, b := range e.RemovableBlockers {
			if !slices.Contains(needed, b) {
				if err := apply(e.Name, b, true); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// wait makes each of the focus tickets of the epic at epicPath wait for the
// older tickets it relates to: a blocked_by on a ticket of the same epic, and
// in every case a line in its "Older fix" section. cause is the address the
// Judge named. The caller holds the epic's lock.
func wait(project, projectDir, epicPath string, noGit bool, focus []string, cause string) error {
	all, err := tickets.LoadResolved(project, projectDir)
	if err != nil {
		return err
	}
	var open tickets.Epic
	for _, e := range all {
		if e.Path == epicPath {
			open = e
		}
	}
	var edited []string
	for _, id := range focus {
		i := slices.IndexFunc(open.Tickets, func(t tickets.Ticket) bool { return t.Identifier == id })
		if i < 0 {
			continue
		}
		t := open.Tickets[i]
		n := newerOf(project, open, t)
		if cause != "" {
			n.Named = append(n.Named, cause)
		}
		olders := Olders(project, all, noGit, n)
		if len(olders) == 0 {
			continue
		}
		err := schema.UpdateTicketWithBody(t.FilePath(), func(st *schema.Ticket, body *string) {
			section := schema.Section(*body, olderHeading)
			for _, o := range olders {
				if o.Epic.Name == open.Name && !slices.Contains(st.BlockedBy, schema.TicketID(o.Ticket.Identifier)) {
					st.BlockedBy = append(st.BlockedBy, schema.TicketID(o.Ticket.Identifier))
				}
				if !slices.Contains(namedOlder(*body), o.Address.String()) {
					section = strings.TrimSpace(section + "\n" + describe(o))
					*body = schema.SetSection(*body, olderHeading, section)
				}
			}
		})
		if err != nil {
			return err
		}
		edited = append(edited, t.FilePath())
	}
	if len(edited) == 0 {
		return nil
	}
	return tickets.ValidateTickets(projectDir, edited)
}
