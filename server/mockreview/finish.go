package mockreview

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/mockcapture"
	wirereview "github.com/elentok/gx/server/wire/mockreview"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockmisses"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/typedticket"
)

const (
	statesPerFixTicket = 4
	fixContextWindow   = 60000
	fixName            = "fix-mock"
)

// behaviourReport goes into every fix ticket: gx refuses its finished report
// without it.
const behaviourReport = "When you report this ticket finished, add `--behaviour-changed yes|no` to `gx tickets set`. " + reviewdata.BehaviourRule

// finishReview does not share save: after a finish the review no longer waits,
// which would hide that it is already finished.
func finishReview(store string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req wirereview.FinishRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request body", http.StatusBadRequest)
			return
		}
		e, ok := loadEpic(w, req.Address, store)
		if !ok {
			return
		}
		res := wirereview.Finished{FixTickets: []string{}}
		err := reviewdata.Update(e.Path, func(d *reviewdata.Data) error {
			// Loaded again under the lock, so a second finish sees the first.
			e := tickets.LoadEpicAt(e.Path)
			if n := len(d.Rounds); n > 0 && d.Rounds[n-1].Finished {
				round := &d.Rounds[n-1]
				if !round.Reopening || !isWaiting(e) {
					return alreadyFinished(req.Address)
				}
				res.FixTickets = append(res.FixTickets, round.FixTickets...)
				return reopen(e, round)
			}
			if !isWaiting(e) {
				return refusef("no mock review is waiting in %s", req.Address)
			}
			// A review of only mock updates has no round yet.
			if len(d.Rounds) == 0 {
				d.Rounds = []reviewdata.Round{{Number: 1}}
			}
			round := &d.Rounds[len(d.Rounds)-1]
			if answered, total := Answered(*round); answered < total {
				return refusef("%d of %d groups are not answered", total-answered, total)
			}
			reviewID := reviewTicket(e).Identifier
			// Only a finish that stopped before its save leaves such a ticket.
			err := removeFixTickets(e, func(t tickets.Ticket) bool {
				return slices.Contains(t.BlockedBy, reviewID) && !slices.Contains(d.FixTickets, t.Identifier)
			})
			if err != nil {
				return err
			}
			e = tickets.LoadEpicAt(e.Path)
			// Restored first: a retry after a later failure restores the same text.
			undone := undoneRepairs(*d, *round)
			for _, r := range undone {
				if err := mockcapture.RestoreState(r.Screen.File, r.Screen.State, r.OldSection); err != nil {
					return fmt.Errorf("undoing %s: %w", r.Title, err)
				}
			}
			ids, err := addFixTickets(e, *round, undone)
			if err == nil {
				// The review ticket's check updates the mock with what was kept.
				approveKept(d, *round)
				if len(ids) > 0 {
					res.FixTickets, round.FixTickets = ids, ids
					d.FixTickets = append(d.FixTickets, ids...)
				}
				round.Finished, round.Reopening = true, true
				// Saved before the reopen: from here a repeat completes this finish
				// instead of writing the tickets again.
				err = reviewdata.Save(e.Path, *d)
			}
			if err != nil {
				return errors.Join(err, removeFixTickets(tickets.LoadEpicAt(e.Path), func(t tickets.Ticket) bool {
					return slices.Contains(ids, t.Identifier)
				}))
			}
			return reopen(tickets.LoadEpicAt(e.Path), round)
		})
		reply(w, res, err)
	}
}

func alreadyFinished(address string) error {
	return refusef("the mock review of %s is already finished", address)
}

func reviewTicket(e tickets.Epic) tickets.Ticket {
	return e.Tickets[slices.IndexFunc(e.Tickets, tickets.Ticket.IsMockReview)]
}

// removeFixTickets deletes the fix tickets that match picks.
func removeFixTickets(e tickets.Epic, match func(tickets.Ticket) bool) error {
	for _, t := range e.Tickets {
		if filepath.Base(t.FilePath()) != t.Identifier+"-"+fixName+".md" || !match(t) {
			continue
		}
		if err := os.Remove(t.FilePath()); err != nil {
			return fmt.Errorf("removing fix ticket %s: %w", t.Identifier, err)
		}
	}
	return nil
}

// reopen releases the round's fix tickets and then reopens the review ticket.
// The reopen is the last ticket write, so while the ticket waits, all of it is
// safe to repeat.
func reopen(e tickets.Epic, round *reviewdata.Round) error {
	review := reviewTicket(e)
	held := schema.TicketID(review.Identifier)
	for _, t := range e.Tickets {
		if !slices.Contains(round.FixTickets, t.Identifier) || !slices.Contains(t.BlockedBy, review.Identifier) {
			continue
		}
		// The inner form: the epic lock already holds the project's lock.
		err := schema.UpdateTicketWithBodyInner(t.FilePath(), func(t *schema.Ticket, _ *string) {
			t.BlockedBy = slices.DeleteFunc(t.BlockedBy, func(id schema.TicketID) bool { return id == held })
		})
		if err != nil {
			return err
		}
	}
	if err := waitOn(review, round.FixTickets); err != nil {
		return err
	}
	round.Reopening = false
	return nil
}

// waitOn reopens the paused review ticket, blocked by the fix tickets, so that
// its check decides whether the epic needs a next review.
func waitOn(review tickets.Ticket, ids []string) error {
	return schema.UpdateTicketWithBodyInner(review.FilePath(), func(t *schema.Ticket, body *string) {
		t.Status = schema.StatusOpen
		t.PauseKind, t.PauseReason = "", ""
		t.IterationStatus, t.IterationFinishedAt = "", time.Time{}
		for _, id := range ids {
			t.BlockedBy = append(t.BlockedBy, schema.TicketID(id))
		}
		*body = schema.DemotePauseSections(*body, time.Now().UTC())
	})
}

// approveKept stores every difference of a "Keep the build" answer as the
// Person's approval.
func approveKept(d *reviewdata.Data, round reviewdata.Round) {
	for _, group := range round.Groups {
		for _, s := range group.Screens {
			if a := round.AnswerFor(group.ID, s.Screen); a == nil || a.Choice != reviewdata.KeepBuild {
				continue
			}
			for _, diff := range s.Differences {
				d.Approve(reviewdata.Approval{
					Screen: s.Screen, Part: diff.Part, Property: diff.Property,
					MockValue: diff.MockValue, BuiltValue: diff.BuiltValue,
				})
			}
		}
	}
}

// undoneRepairs are the round's repairs marked to be undone, newest first, so
// that the oldest of one state is restored last.
func undoneRepairs(d reviewdata.Data, round reviewdata.Round) []reviewdata.Repair {
	out := slices.DeleteFunc(shownRepairs(d, round), func(r reviewdata.Repair) bool { return !d.Undone(r.ID) })
	slices.SortStableFunc(out, func(a, b reviewdata.Repair) int { return b.Time.Compare(a.Time) })
	return out
}

// fixState is one state of one group's screens that the Person wants fixed.
type fixState struct {
	file, state string
}

// addFixTickets writes the tickets of every group with a screen to fix and of
// every undone repair, gives their IDs and sets each group's own on round.
// Tickets that share a state are chained. With an error it still gives the IDs
// of the tickets it wrote.
func addFixTickets(e tickets.Epic, round reviewdata.Round, undone []reviewdata.Repair) ([]string, error) {
	listed := withoutUnshown(Union(e), round)
	last := map[fixState]string{}
	var ids []string
	// The paused review ticket also blocks each ticket until the finish is saved,
	// so that no ticket of an unfinished finish is claimed.
	held := reviewTicket(e).Identifier
	add := func(blockers []string, body func(id string) string) (string, error) {
		// Loaded again, so the next ID counts the ticket just written.
		id, err := addFixTicket(tickets.LoadEpicAt(e.Path), append(blockers, held), body)
		// A ticket that fails validation is written and has an ID.
		if id != "" {
			ids = append(ids, id)
		}
		return id, err
	}
	for g, group := range round.Groups {
		var states []fixState
		screens := map[fixState][]reviewdata.GroupScreen{}
		notes := map[reviewdata.Screen]string{}
		for _, s := range group.Screens {
			answer := round.AnswerFor(group.ID, s.Screen)
			if answer == nil || answer.Choice != reviewdata.FixBuild {
				continue
			}
			key := fixState{s.Screen.File, s.Screen.State}
			if len(screens[key]) == 0 {
				states = append(states, key)
			}
			screens[key] = append(screens[key], s)
			notes[s.Screen] = answer.Note
		}
		previous := ""
		for chunk := range slices.Chunk(states, statesPerFixTicket) {
			var blockers []string
			if previous != "" {
				blockers = append(blockers, previous)
			}
			var mine []reviewdata.GroupScreen
			for _, key := range chunk {
				if id := last[key]; id != "" {
					blockers = append(blockers, id)
				}
				mine = append(mine, screens[key]...)
			}
			slices.Sort(blockers)
			id, err := add(slices.Compact(blockers), func(id string) string {
				return fixBody(id, group, mine, notes, listed)
			})
			if err != nil {
				return ids, err
			}
			round.Groups[g].FixTickets = append(round.Groups[g].FixTickets, id)
			previous = id
			for _, key := range chunk {
				last[key] = id
			}
		}
	}
	for _, r := range undone {
		key := fixState{r.Screen.File, r.Screen.State}
		var blockers []string
		if previous := last[key]; previous != "" {
			blockers = []string{previous}
		}
		id, err := add(blockers, func(id string) string {
			return undoBody(id, r)
		})
		if err != nil {
			return ids, err
		}
		last[key] = id
	}
	return ids, nil
}

// withoutUnshown drops from units each part the round says the mock cannot show
// there, so no fix ticket is checked against it.
func withoutUnshown(units []mockmisses.Unit, round reviewdata.Round) []mockmisses.Unit {
	for i, u := range units {
		for _, group := range round.Groups {
			for _, s := range group.Screens {
				if s.Screen != screenOf(u) {
					continue
				}
				units[i].Parts = slices.DeleteFunc(units[i].Parts, func(part string) bool {
					return slices.ContainsFunc(s.Unshown, func(p reviewdata.UnshownPart) bool { return p.Part == part })
				})
			}
		}
	}
	return units
}

// fixKind is the text that depends on what a fix ticket asks for.
type fixKind struct {
	ask, heading, seams, criterion string
}

var (
	measuredFix = fixKind{
		ask:       "Make the built screens match the mock, as the Person asked in the mock review.",
		heading:   "Differences to fix",
		seams:     "none — a look fix, proven by the Mock check.",
		criterion: "- [ ] Every listed difference is gone\n",
	}
	noteFix = fixKind{
		ask:       "Do what the Person's note from the mock review says.",
		heading:   "Parts the mock cannot show",
		seams:     "none — the Person's note says what to change.",
		criterion: "- [ ] The Person's note is done\n",
	}
	// An undone repair is a measured fix that the Person asked for another way.
	repairFix = fixKind{
		ask:       "The Person undid a mock update, so the mock holds its old picture again. Make the built screen match it.",
		heading:   measuredFix.heading,
		seams:     measuredFix.seams,
		criterion: measuredFix.criterion,
	}
)

// groupKind is the kind of a group's ticket and its criteria lines. One part the
// mock cannot show makes the note lead, and measured screens keep their line.
func groupKind(screens []reviewdata.GroupScreen) (fixKind, string) {
	unshown := func(s reviewdata.GroupScreen) bool { return len(s.Unshown) > 0 }
	if !slices.ContainsFunc(screens, unshown) {
		return measuredFix, measuredFix.criterion
	}
	if slices.ContainsFunc(screens, func(s reviewdata.GroupScreen) bool { return !unshown(s) }) {
		return noteFix, measuredFix.criterion + noteFix.criterion
	}
	return noteFix, noteFix.criterion
}

// fixTicket is what differs between two fix ticket bodies.
type fixTicket struct {
	id, title string
	kind      fixKind
	// reason is a whole paragraph with its blank line, or "" with no group.
	reason       string
	diffs, notes string
	// check is the Mock check lines, "" to leave the section out.
	check    string
	criteria string
}

func (t fixTicket) body() string {
	section := ""
	if t.check != "" {
		section = "## Mock check\n\n" + t.check + "\n"
	}
	return "\n# " + t.id + " — Fix the build: " + t.title + "\n\n" +
		"## What to build\n\n" + t.kind.ask + "\n\n" + t.reason + behaviourReport + "\n\n" +
		t.kind.heading + ":\n\n" + t.diffs + t.notes + "\n" +
		"## Test seams\n\n" + t.kind.seams + "\n\n" +
		section +
		"## Acceptance criteria\n\n" + t.criteria + "- [ ] `gx check` passes\n"
}

// undoBody is fixBody for an undone repair, which has no measured values.
func undoBody(id string, r reviewdata.Repair) string {
	var diffs strings.Builder
	var parts []string
	for _, p := range r.Proofs {
		fmt.Fprintf(&diffs, "- %s at %spx: `%s` %s\n", r.Screen.State, r.Screen.Width, p.Part, p.Property)
		parts = append(parts, "`"+p.Part+"`")
	}
	slices.Sort(parts)
	return fixTicket{
		id:       id,
		title:    oneLine(r.Title),
		kind:     repairFix,
		diffs:    diffs.String(),
		check:    fmt.Sprintf("- %s, %s, %s, parts: %s\n", r.Screen.File, r.Screen.State, r.Screen.Width, strings.Join(slices.Compact(parts), ", ")),
		criteria: repairFix.criterion,
	}.body()
}

// addFixTicket writes a ticket with no parent: a child would wait for the paused
// review ticket, which waits for it.
func addFixTicket(e tickets.Epic, blockers []string, body func(id string) string) (string, error) {
	spec := typedticket.Spec{
		Type:          schema.TypeImplement,
		Name:          fixName,
		ContextWindow: func(tickets.Epic) int { return fixContextWindow },
		Body:          func(id, _ string) string { return body(id) },
	}
	for _, b := range blockers {
		spec.BlockedBy = append(spec.BlockedBy, schema.TicketID(b))
	}
	return typedticket.AddLocked(e, e.Path, io.Discard, spec)
}

// oneLine keeps a stored value from starting a heading in the ticket body.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// quotedNotes is a block of each distinct note, quoted line by line so that no
// line of it reads as a heading, or "" with no note.
func quotedNotes(label string, notes []string) string {
	var quoted strings.Builder
	var seen []string
	for _, note := range notes {
		if note = strings.TrimSpace(note); note != "" && !slices.Contains(seen, note) {
			seen = append(seen, note)
			fmt.Fprintf(&quoted, "\n  > %s\n", strings.ReplaceAll(note, "\n", "\n  > "))
		}
	}
	if len(seen) == 0 {
		return ""
	}
	return "\n" + label + ":\n" + quoted.String()
}

// fixBody lists the Mock check in the form mockmisses.Units reads. A screen that
// did not open, or has a part the mock cannot show, has no difference there, so
// its parts are those listed tickets name. A part the mock cannot show has
// nothing to measure: the Person's note is what the ticket asks for.
func fixBody(id string, group reviewdata.Group, screens []reviewdata.GroupScreen, notes map[reviewdata.Screen]string, listed []mockmisses.Unit) string {
	var diffs, check strings.Builder
	var persons, builds []string
	for _, s := range screens {
		at := fmt.Sprintf("%s at %spx", s.Screen.State, s.Screen.Width)
		var parts []string
		for _, d := range s.Differences {
			fmt.Fprintf(&diffs, "- %s: `%s` %s: mock `%s`, built `%s`\n", at, d.Part, d.Property, oneLine(d.MockValue), oneLine(d.BuiltValue))
			parts = append(parts, d.Part)
		}
		for _, p := range s.Unshown {
			fmt.Fprintf(&diffs, "- `%s`, %s: the mock cannot show `%s` (%s). Do what the Person's note says about it.\n", s.Screen.File, at, p.Part, p.Why)
		}
		if s.NotOpened {
			fmt.Fprintf(&diffs, "- %s: the built screen did not open. Make the screen reachable first (fixture, then clicks), then check it.\n", at)
			builds = append(builds, s.Note)
		}
		if s.NotOpened || len(s.Unshown) > 0 {
			if i := slices.IndexFunc(listed, func(u mockmisses.Unit) bool { return screenOf(u) == s.Screen }); i >= 0 {
				parts = append(parts, listed[i].Parts...)
			}
		}
		persons = append(persons, notes[s.Screen])
		if len(s.Unshown) > 0 && len(parts) == 0 {
			continue
		}
		slices.Sort(parts)
		parts = slices.Compact(parts)
		for i := range parts {
			parts[i] = "`" + parts[i] + "`"
		}
		fmt.Fprintf(&check, "- %s, %s, %s, parts: %s\n", s.Screen.File, s.Screen.State, s.Screen.Width, strings.Join(parts, ", "))
	}
	kind, criteria := groupKind(screens)
	return fixTicket{
		id:       id,
		title:    oneLine(group.Title),
		kind:     kind,
		reason:   oneLine(group.Reason) + "\n\n",
		diffs:    diffs.String(),
		notes:    quotedNotes("The Person's note", persons) + quotedNotes("The build Agent's note", builds),
		check:    check.String(),
		criteria: criteria,
	}.body()
}
