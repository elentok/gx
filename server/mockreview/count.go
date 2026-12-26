package mockreview

import (
	"slices"

	reviewdata "github.com/elentok/gx/tickets/mockreview"
)

// Answered counts the groups of round. A group is answered when an answer, its
// own or the group's, settles each of its screens. Repairs never count.
func Answered(round reviewdata.Round) (answered, total int) {
	for _, g := range round.Groups {
		open := slices.ContainsFunc(g.Screens, func(s reviewdata.GroupScreen) bool {
			return !s.Settles(round.AnswerFor(g.ID, s.Screen))
		})
		if !open && (len(g.Screens) > 0 || answerOf(round, g.ID, nil) != nil) {
			answered++
		}
	}
	return answered, len(round.Groups)
}

// answerOf is the answer for the group's screen, or for the whole group when
// screen is nil.
func answerOf(round reviewdata.Round, group string, screen *reviewdata.Screen) *reviewdata.Answer {
	i := slices.IndexFunc(round.Answers, func(a reviewdata.Answer) bool {
		if a.Group != group {
			return false
		}
		if a.Screen == nil || screen == nil {
			return a.Screen == screen
		}
		return *a.Screen == *screen
	})
	if i < 0 {
		return nil
	}
	return &round.Answers[i]
}
