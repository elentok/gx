package mockreview

import (
	"slices"

	reviewdata "github.com/elentok/gx/tickets/mockreview"
)

// Answered counts the groups of round. Repairs never count.
func Answered(round reviewdata.Round) (answered, total int) {
	return len(answeredGroups(round)), len(round.Groups)
}

// answeredGroups are the IDs of the groups Answered counts, never nil.
func answeredGroups(round reviewdata.Round) []string {
	ids := []string{}
	for _, g := range round.Groups {
		if isAnswered(round, g) {
			ids = append(ids, g.ID)
		}
	}
	return ids
}

// isAnswered is true when an answer, its own or the group's, settles each of
// the group's screens.
func isAnswered(round reviewdata.Round, g reviewdata.Group) bool {
	open := slices.ContainsFunc(g.Screens, func(s reviewdata.GroupScreen) bool {
		return !s.Settles(round.AnswerFor(g.ID, s.Screen))
	})
	return !open && (len(g.Screens) > 0 || answerOf(round, g.ID, nil) != nil)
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
