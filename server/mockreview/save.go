package mockreview

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/elentok/gx/server/wire"
	wirereview "github.com/elentok/gx/server/wire/mockreview"
	"github.com/elentok/gx/tickets"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
)

// refusal is a save the Person's request cannot make, as opposed to a failure.
type refusal string

func (r refusal) Error() string { return string(r) }

func refusef(format string, args ...any) error { return refusal(fmt.Sprintf(format, args...)) }

// save decodes a request and applies change to the data of the epic at its
// address, which must have a waiting review. A save is published as a change of
// the review ticket, so the other open pages read the review again.
func save[Req any](store string, publish func(event, address string), address func(Req) string, change func(*reviewdata.Data, *reviewdata.Round, Req) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req Req
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request body", http.StatusBadRequest)
			return
		}
		e, ok := loadEpic(w, address(req), store)
		if !ok {
			return
		}
		var saved wirereview.Saved
		err := func() error {
			if !isWaiting(e) {
				return refusef("no mock review is waiting in %s", address(req))
			}
			return reviewdata.Update(e.Path, func(d *reviewdata.Data) error {
				var round reviewdata.Round
				last := &round
				if n := len(d.Rounds); n > 0 {
					last = &d.Rounds[n-1]
				}
				if last.Finished {
					return alreadyFinished(address(req))
				}
				if err := change(d, last, req); err != nil {
					return err
				}
				saved.Answered, saved.Total = Answered(*last)
				return nil
			})
		}()
		if err == nil {
			// A waiting review has its ticket, so the index is never -1 here.
			ticket := e.Tickets[slices.IndexFunc(e.Tickets, tickets.Ticket.IsMockReview)]
			publish(wire.EventTicketChanged, address(req)+"/"+ticket.Identifier)
		}
		reply(w, saved, err)
	}
}

// reply writes res, or the refusal or failure that err is.
func reply(w http.ResponseWriter, res any, err error) {
	var refused refusal
	switch {
	case errors.As(err, &refused):
		http.Error(w, err.Error(), http.StatusConflict)
	case err != nil:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	default:
		wire.WriteJSON(w, res)
	}
}

func saveAnswer(store string, publish func(event, address string)) http.HandlerFunc {
	return save(store, publish, func(r wirereview.AnswerRequest) string { return r.Address }, applyAnswer)
}

func saveMark(store string, publish func(event, address string)) http.HandlerFunc {
	return save(store, publish, func(r wirereview.MarkRequest) string { return r.Address }, applyMark)
}

// applyAnswer saves or clears the answer of a group or one of its screens. A
// group save replaces all the group's answers.
func applyAnswer(_ *reviewdata.Data, round *reviewdata.Round, req wirereview.AnswerRequest) error {
	choice := reviewdata.Choice(req.Choice)
	if choice != "" && choice != reviewdata.FixBuild && choice != reviewdata.KeepBuild {
		return refusef("choice must be fix or keep, or empty to clear")
	}
	i := slices.IndexFunc(round.Groups, func(g reviewdata.Group) bool { return g.ID == req.Group })
	if i < 0 {
		return refusef("unknown group %s", req.Group)
	}
	group := round.Groups[i]
	if req.Each != nil {
		applyEach(round, group, *req.Each)
		return nil
	}
	targets := group.Screens
	var screen *reviewdata.Screen
	if req.Screen != nil {
		s := reviewdata.Screen(*req.Screen)
		j := slices.IndexFunc(group.Screens, func(g reviewdata.GroupScreen) bool { return g.Screen == s })
		if j < 0 {
			return refusef("unknown screen %s %s %s in group %s", s.File, s.State, s.Width, group.ID)
		}
		screen, targets = &s, group.Screens[j:j+1]
	}
	if choice == reviewdata.KeepBuild {
		for _, t := range targets {
			if t.FixOnly() {
				why := "did not open"
				if len(t.Unshown) > 0 {
					why = "has a part the mock cannot show"
				}
				return refusef("screen %s %s %s %s, so its build cannot be kept", t.Screen.File, t.Screen.State, t.Screen.Width, why)
			}
		}
	}

	if screen != nil {
		splitGroupAnswer(round, group)
	}
	round.Answers = slices.DeleteFunc(round.Answers, func(a reviewdata.Answer) bool {
		return a.Group == group.ID && (screen == nil || (a.Screen != nil && *a.Screen == *screen))
	})
	if choice != "" {
		round.Answers = append(round.Answers, reviewdata.Answer{Group: group.ID, Screen: screen, Choice: choice, Note: req.Note})
		// The note is the group's, so every screen carries the latest one.
		for j := range round.Answers {
			if round.Answers[j].Group == group.ID {
				round.Answers[j].Note = req.Note
			}
		}
	}
	return nil
}

// applyEach turns the group's "Answer each screen" switch. On, each screen starts
// with the group's answer. Off, one answer shared by all screens becomes the
// group's, and differing answers are cleared.
func applyEach(round *reviewdata.Round, group reviewdata.Group, on bool) {
	round.Each = slices.DeleteFunc(round.Each, func(id string) bool { return id == group.ID })
	if on {
		round.Each = append(round.Each, group.ID)
		splitGroupAnswer(round, group)
		return
	}
	if answerOf(*round, group.ID, nil) != nil || len(group.Screens) == 0 {
		return
	}
	var shared *reviewdata.Answer
	for _, s := range group.Screens {
		a := answerOf(*round, group.ID, &s.Screen)
		if a == nil || (shared != nil && a.Choice != shared.Choice) {
			shared = nil
			break
		}
		shared = a
	}
	var whole reviewdata.Answer
	if shared != nil {
		whole = *shared
		whole.Screen = nil
	}
	round.Answers = slices.DeleteFunc(round.Answers, func(a reviewdata.Answer) bool { return a.Group == group.ID })
	if shared != nil {
		round.Answers = append(round.Answers, whole)
	}
}

// splitGroupAnswer turns a group answer into one answer per screen, so one
// screen can change while the others keep theirs.
func splitGroupAnswer(round *reviewdata.Round, group reviewdata.Group) {
	whole := answerOf(*round, group.ID, nil)
	if whole == nil {
		return
	}
	answer := *whole
	round.Answers = slices.DeleteFunc(round.Answers, func(a reviewdata.Answer) bool { return a.Group == group.ID })
	for _, s := range group.Screens {
		each := answer
		each.Screen = &s.Screen
		round.Answers = append(round.Answers, each)
	}
}

// applyMark saves the one mark of a repair the round shows.
func applyMark(d *reviewdata.Data, round *reviewdata.Round, req wirereview.MarkRequest) error {
	choice := reviewdata.MarkChoice(req.Choice)
	if choice != reviewdata.UndoRepair && choice != reviewdata.KeepRepair {
		return refusef("choice must be undo or keep")
	}
	if !slices.ContainsFunc(shownRepairs(*d, *round), func(r reviewdata.Repair) bool { return r.ID == req.Repair }) {
		return refusef("unknown repair %s", req.Repair)
	}
	d.Marks = slices.DeleteFunc(d.Marks, func(m reviewdata.Mark) bool { return m.Repair == req.Repair })
	d.Marks = append(d.Marks, reviewdata.Mark{Repair: req.Repair, Choice: choice})
	return nil
}
