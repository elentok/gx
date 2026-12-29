package mockreview

import (
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	wirereview "github.com/elentok/gx/server/wire/mockreview"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockresults"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

const (
	sideMock   = "mock"
	sideBuilt  = "built"
	sideBefore = "before"
	sideAfter  = "after"
)

// isWaiting says whether the review ticket is paused for the Person.
func isWaiting(e tickets.Epic) bool {
	i := slices.IndexFunc(e.Tickets, tickets.Ticket.IsMockReview)
	if i < 0 {
		return false
	}
	t := e.Tickets[i]
	return t.PauseReason == schema.PauseMockReview && e.HoldsLoopWork() && e.IsPaused(t)
}

// shownRound is the round the Person sees: the one waiting for them, else the
// last finished one. The ticket alone cannot tell the two apart: a finish may
// leave it paused. A finish that stopped before it reopened the ticket still
// waits, so that the Person can repeat it. The round is empty for a waiting
// review of only updates.
func shownRound(e tickets.Epic, data reviewdata.Data) (reviewdata.Round, wirereview.State) {
	n := len(data.Rounds)
	if isWaiting(e) && (n == 0 || !data.Rounds[n-1].Finished || data.Rounds[n-1].Reopening) {
		if n == 0 {
			return reviewdata.Round{}, wirereview.StateWaiting
		}
		return data.Rounds[n-1], wirereview.StateWaiting
	}
	for _, round := range slices.Backward(data.Rounds) {
		if round.Finished {
			return round, wirereview.StateFinished
		}
	}
	return reviewdata.Round{}, wirereview.StateNone
}

func shownRepairs(data reviewdata.Data, round reviewdata.Round) []reviewdata.Repair {
	var out []reviewdata.Repair
	for _, r := range data.Repairs {
		if slices.Contains(round.ShownRepairs, r.ID) {
			out = append(out, r)
		}
	}
	return out
}

// pendingRound is the last round when it is recorded but not yet shown: gx
// pauses the review ticket only after the Agent reports finished, and the Agent
// reads its group ids before that.
func pendingRound(data reviewdata.Data, state wirereview.State) *wirereview.PendingRound {
	n := len(data.Rounds)
	if state == wirereview.StateWaiting || n == 0 || data.Rounds[n-1].Finished {
		return nil
	}
	round := data.Rounds[n-1]
	updates := len(shownRepairs(data, round))
	if len(round.Groups) == 0 && updates == 0 {
		return nil
	}
	pending := &wirereview.PendingRound{Groups: []wirereview.PendingGroup{}, Updates: updates}
	for _, g := range round.Groups {
		pending.Groups = append(pending.Groups, wirereview.PendingGroup{ID: g.ID, Title: g.Title, Screens: len(g.Screens)})
	}
	return pending
}

func readReview(e tickets.Epic, address string) (wirereview.Review, error) {
	review := wirereview.Review{State: wirereview.StateNone, FixTickets: []string{}, Groups: []wirereview.Group{}, Repairs: []wirereview.Repair{}}
	data, err := reviewdata.Load(e.Path)
	if err != nil {
		return review, err
	}
	round, state := shownRound(e, data)
	review.State = state
	review.Pending = pendingRound(data, state)
	for _, s := range openScreens(e, data) {
		open := wirereview.OpenScreen{File: s.Screen.File, State: s.Screen.State, Width: s.Screen.Width}
		for _, d := range s.Differences {
			open.Differences = append(open.Differences, wirereview.OpenDifference{
				ID: DifferenceID(d), Part: d.Part, Property: d.Property, MockValue: d.MockValue, BuiltValue: d.BuiltValue,
			})
		}
		review.Open = append(review.Open, open)
	}
	if round.Number == 0 {
		return review, nil
	}
	review.FixTickets = append(review.FixTickets, round.FixTickets...)
	review.LaterRound = round.Number > 1
	review.Answered, review.Total = Answered(round)
	for _, g := range round.Groups {
		review.Groups = append(review.Groups, wireGroup(data, round, g, e.Path, address))
	}
	for _, r := range shownRepairs(data, round) {
		repair, err := wireRepair(data, r, e.Path, address)
		if err != nil {
			return review, err
		}
		review.Repairs = append(review.Repairs, repair)
	}
	review.Updates = len(review.Repairs)
	return review, nil
}

func mockPictureName(epicDir string, s reviewdata.Screen) string {
	return mockresults.MockPictureName(epicDir, s.File, s.State, s.Width)
}

func wireGroup(data reviewdata.Data, round reviewdata.Round, g reviewdata.Group, epicDir, address string) wirereview.Group {
	out := wirereview.Group{
		ID: g.ID, Title: g.Title, Reason: g.Reason, Recommendation: g.Recommendation,
		Answer: wireAnswer(answerOf(round, g.ID, nil)), Screens: []wirereview.Screen{},
		Each: slices.Contains(round.Each, g.ID), FixTickets: append([]string{}, g.FixTickets...),
		Answered: isAnswered(round, g),
	}
	for i, s := range g.Screens {
		screen := wirereview.Screen{
			File: s.Screen.File, State: s.Screen.State, Width: s.Screen.Width,
			Failed: s.FixOnly(), Note: s.Note, Answer: wireAnswer(answerOf(round, g.ID, &s.Screen)),
			Changes: []wirereview.Change{},
		}
		for _, p := range s.Unshown {
			screen.Unshown = append(screen.Unshown, wirereview.UnshownPart(p))
		}
		for _, d := range s.Differences {
			screen.Changes = append(screen.Changes, wirereview.Change{
				Part: d.Part, Property: d.Property, MockValue: d.MockValue, BuiltValue: d.BuiltValue,
				MockBox: wirereview.Box(d.MockBox), BuiltBox: wirereview.Box(d.BuiltBox),
			})
		}
		query := url.Values{"address": {address}, "group": {g.ID}, "screen": {strconv.Itoa(i)}}
		if screen.Failed {
			// No measurement holds its size, and an older record has no picture.
			if size, err := pictureSize(epicDir, mockPictureName(epicDir, s.Screen)); err == nil {
				screen.Mock = wirePicture(query, sideMock, size)
			}
		} else {
			var measured reviewdata.Measurement
			if j := slices.IndexFunc(data.Measurements, func(m reviewdata.Measurement) bool { return m.Screen == s.Screen }); j >= 0 {
				measured = data.Measurements[j]
			}
			screen.Mock = wirePicture(query, sideMock, measured.MockSize)
			screen.Built = wirePicture(query, sideBuilt, measured.BuiltSize)
		}
		out.Failed = out.Failed || screen.Failed
		out.Screens = append(out.Screens, screen)
	}
	return out
}

func wireAnswer(a *reviewdata.Answer) *wirereview.Answer {
	if a == nil {
		return nil
	}
	return &wirereview.Answer{Choice: wirereview.Choice(a.Choice), Note: a.Note}
}

func wirePicture(query url.Values, side string, size reviewdata.Size) *wirereview.Picture {
	query.Set("side", side)
	return &wirereview.Picture{URL: wirereview.PicturePath + "?" + query.Encode(), Width: size.Width, Height: size.Height}
}

func wireRepair(data reviewdata.Data, r reviewdata.Repair, epicDir, address string) (wirereview.Repair, error) {
	out := wirereview.Repair{
		ID: r.ID, Title: r.Title, File: r.Screen.File, State: r.Screen.State, Width: r.Screen.Width,
		Proofs:      []wirereview.Proof{},
		BeforeBoxes: wireBoxes(r.BeforeBoxes), AfterBoxes: wireBoxes(r.AfterBoxes),
		Undone: slices.Contains(data.Marks, reviewdata.Mark{Repair: r.ID, Choice: reviewdata.UndoRepair}),
	}
	for _, p := range r.Proofs {
		out.Proofs = append(out.Proofs, wirereview.Proof(p))
	}
	query := url.Values{"address": {address}, "repair": {r.ID}}
	for side, into := range map[string]*wirereview.Picture{sideBefore: &out.Before, sideAfter: &out.After} {
		size, err := pictureSize(epicDir, repairFile(r, side))
		if err != nil {
			return out, err
		}
		*into = *wirePicture(query, side, size)
	}
	return out, nil
}

func wireBoxes(boxes []reviewdata.Box) []wirereview.Box {
	out := []wirereview.Box{}
	for _, b := range boxes {
		out = append(out, wirereview.Box(b))
	}
	return out
}

// pictureSize reads a repair picture's size, which its record does not store.
func pictureSize(epicDir, name string) (reviewdata.Size, error) {
	f, err := os.Open(filepath.Join(reviewdata.PicturesDir(epicDir), name))
	if err != nil {
		return reviewdata.Size{}, err
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	return reviewdata.Size{Width: cfg.Width, Height: cfg.Height}, err
}

func repairFile(r reviewdata.Repair, side string) string {
	switch side {
	case sideBefore:
		return r.BeforePicture
	case sideAfter:
		return r.AfterPicture
	}
	return ""
}

// unshownPictureFile names a picture of a screen that has no difference to carry
// the name: the check stored the pair under the review ticket.
func unshownPictureFile(e tickets.Epic, s reviewdata.Screen, side string) string {
	i := slices.IndexFunc(e.Tickets, tickets.Ticket.IsMockReview)
	if i < 0 {
		return ""
	}
	mock, build := mockresults.PictureUnit{
		TicketPath: e.Tickets[i].FilePath(), File: s.File, State: s.State, Width: s.Width,
	}.Names()
	switch side {
	case sideMock:
		return mock
	case sideBuilt:
		return build
	}
	return ""
}

// pictureFile is the stored file name the picture query asks for, "" when it
// names none.
func pictureFile(e tickets.Epic, data reviewdata.Data, query url.Values) string {
	if len(data.Rounds) == 0 {
		return ""
	}
	// Group pictures are the last round's, also before its ticket pauses. The
	// updates of a finished round stay shown while a newer round is checked.
	round := data.Rounds[len(data.Rounds)-1]
	if shown, state := shownRound(e, data); state != wirereview.StateNone && query.Get("repair") != "" {
		round = shown
	}
	side := query.Get("side")
	if id := query.Get("repair"); id != "" {
		for _, r := range shownRepairs(data, round) {
			if r.ID == id {
				return repairFile(r, side)
			}
		}
		return ""
	}
	i := slices.IndexFunc(round.Groups, func(g reviewdata.Group) bool { return g.ID == query.Get("group") })
	n, err := strconv.Atoi(query.Get("screen"))
	if i < 0 || err != nil || n < 0 || n >= len(round.Groups[i].Screens) {
		return ""
	}
	differences := round.Groups[i].Screens[n].Differences
	switch {
	case round.Groups[i].Screens[n].FixOnly():
		if side == sideMock {
			return mockPictureName(e.Path, round.Groups[i].Screens[n].Screen)
		}
		return ""
	case len(differences) == 0:
		return unshownPictureFile(e, round.Groups[i].Screens[n].Screen, side)
	case side == sideMock:
		return differences[0].MockPicture
	case side == sideBuilt:
		return differences[0].BuiltPicture
	}
	return ""
}
