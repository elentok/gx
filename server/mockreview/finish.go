package mockreview

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/mockcapture"
	wirereview "github.com/elentok/gx/server/wire/mockreview"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockmisses"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
)

const (
	statesPerFixTicket = 4
	fixContextWindow   = 60000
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
				return alreadyFinished(req.Address)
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
			// Restored first: a retry after a later failure restores the same text.
			undone := undoneRepairs(*d, *round)
			for _, r := range undone {
				if err := mockcapture.RestoreState(r.Screen.File, r.Screen.State, r.OldSection); err != nil {
					return fmt.Errorf("undoing %s: %w", r.Title, err)
				}
			}
			ids, err := addFixTickets(e, *round, undone)
			if err != nil {
				return err
			}
			// The review ticket's check updates the mock with what was kept.
			approveKept(d, *round)
			if err := waitOn(e, ids); err != nil {
				return err
			}
			if len(ids) > 0 {
				res.FixTickets, round.FixTickets = ids, ids
				d.FixTickets = append(d.FixTickets, ids...)
			}
			round.Finished = true
			return nil
		})
		reply(w, res, err)
	}
}

func alreadyFinished(address string) error {
	return refusef("the mock review of %s is already finished", address)
}

// waitOn reopens the paused review ticket, blocked by the fix tickets, so that
// its check decides whether the epic needs a next review.
func waitOn(e tickets.Epic, ids []string) error {
	i := slices.IndexFunc(e.Tickets, tickets.Ticket.IsMockReview)
	// The inner form: the epic lock already holds the project's lock.
	return schema.UpdateTicketWithBodyInner(e.Tickets[i].FilePath(), func(t *schema.Ticket, body *string) {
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
// Tickets that share a state are chained.
func addFixTickets(e tickets.Epic, round reviewdata.Round, undone []reviewdata.Repair) ([]string, error) {
	listed := withoutUnshown(Union(e), round)
	last := map[fixState]string{}
	var ids []string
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
			// Loaded again, so the next ID counts the ticket just written.
			id, err := addFixTicket(tickets.LoadEpicAt(e.Path), slices.Compact(blockers), func(id string) string {
				return fixBody(id, group, mine, notes, listed)
			})
			if err != nil {
				return nil, err
			}
			ids = append(ids, id)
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
		id, err := addFixTicket(tickets.LoadEpicAt(e.Path), blockers, func(id string) string {
			return undoBody(id, r)
		})
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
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

// undoBody is fixBody for an undone repair, which has no measured values.
func undoBody(id string, r reviewdata.Repair) string {
	var diffs strings.Builder
	var parts []string
	for _, p := range r.Proofs {
		fmt.Fprintf(&diffs, "- %s at %spx: `%s` %s\n", r.Screen.State, r.Screen.Width, p.Part, p.Property)
		parts = append(parts, "`"+p.Part+"`")
	}
	slices.Sort(parts)
	return fmt.Sprintf("\n# %s — Fix the build: %s\n\n## What to build\n\nThe Person undid a mock update, so the mock holds its old picture again. Make the built screen match it.\n\n%s\n\nDifferences to fix:\n\n%s\n## Test seams\n\nnone — a look fix, proven by the Mock check.\n\n## Mock check\n\n- %s, %s, %s, parts: %s\n\n## Acceptance criteria\n\n- [ ] Every listed difference is gone\n- [ ] `gx check` passes\n",
		id, oneLine(r.Title), behaviourReport, diffs.String(), r.Screen.File, r.Screen.State, r.Screen.Width, strings.Join(slices.Compact(parts), ", "))
}

// addFixTicket writes a ticket with no parent: a child would wait for the paused
// review ticket, which waits for it.
func addFixTicket(e tickets.Epic, blockers []string, body func(id string) string) (string, error) {
	id, err := ticketmove.NextTicketID(e, "")
	if err != nil {
		return "", err
	}
	path := filepath.Join(e.Path, "issues", id+"-fix-mock.md")
	ticket := schema.Ticket{
		ID:                    schema.TicketID(id),
		Status:                schema.StatusOpen,
		Type:                  schema.TypeImplement,
		ExpectedContextWindow: fixContextWindow,
	}
	for _, b := range blockers {
		ticket.BlockedBy = append(ticket.BlockedBy, schema.TicketID(b))
	}
	address, ok := tickets.AddressOfPath(path, id)
	if !ok {
		return "", fmt.Errorf("no address for new ticket %s", path)
	}
	ticket.StampCreated(time.Now().UTC(), address.String())
	out, err := schema.MarshalTicket(ticket, body(id))
	if err != nil {
		return "", fmt.Errorf("marshaling fix ticket: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := fsutil.WriteFileAtomic(path, out); err != nil {
		return "", err
	}
	if _, err := schema.ParseTicket(path); err != nil {
		return "", fmt.Errorf("fix ticket %s failed validation: %w", path, err)
	}
	return id, nil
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
	var measured, noted bool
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
		if len(s.Unshown) > 0 {
			noted = true
			if len(parts) == 0 {
				continue
			}
		} else {
			measured = true
		}
		slices.Sort(parts)
		parts = slices.Compact(parts)
		for i := range parts {
			parts[i] = "`" + parts[i] + "`"
		}
		fmt.Fprintf(&check, "- %s, %s, %s, parts: %s\n", s.Screen.File, s.Screen.State, s.Screen.Width, strings.Join(parts, ", "))
	}
	note := quotedNotes("The Person's note", persons) + quotedNotes("The build Agent's note", builds)
	ask, heading, seams := "Make the built screens match the mock, as the Person asked in the mock review.",
		"Differences to fix", "none — a look fix, proven by the Mock check."
	var criteria string
	if measured {
		criteria = "- [ ] Every listed difference is gone\n"
	}
	if noted {
		ask, heading, seams = "Do what the Person's note from the mock review says.",
			"Parts the mock cannot show", "none — the Person's note says what to change."
		criteria += "- [ ] The Person's note is done\n"
	}
	section := ""
	if check.Len() > 0 {
		section = "## Mock check\n\n" + check.String() + "\n"
	}
	return fmt.Sprintf("\n# %s — Fix the build: %s\n\n## What to build\n\n%s\n\n%s\n\n%s\n\n%s:\n\n%s%s\n## Test seams\n\n%s\n\n%s## Acceptance criteria\n\n%s- [ ] `gx check` passes\n",
		id, oneLine(group.Title), ask, oneLine(group.Reason), behaviourReport, heading, diffs.String(), note, seams, section, criteria)
}
