package mockreview_test

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/servertest"
	wirereview "github.com/elentok/gx/server/wire/mockreview"
	"github.com/elentok/gx/tickets/mockresults"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
)

var (
	wideScreen   = reviewdata.Screen{File: "m.html", State: "open", Width: "1280"}
	phoneScreen  = reviewdata.Screen{File: "m.html", State: "open", Width: "390"}
	closedScreen = reviewdata.Screen{File: "m.html", State: "closed", Width: "390"}
)

// reviewEpic is a started server over proj:epic with its review ticket in the
// given state, and the pictures written that change may name.
func reviewEpic(t *testing.T, ticket servertest.TicketOpts, change func(*reviewdata.Data)) *servertest.Harness {
	t.Helper()
	h, _ := reviewEpicAt(t, ticket, change)
	return h
}

// reviewEpicAt is reviewEpic that also gives the epic folder.
func reviewEpicAt(t *testing.T, ticket servertest.TicketOpts, change func(*reviewdata.Data)) (*servertest.Harness, string) {
	t.Helper()
	store := t.TempDir()
	ticket.Type = "mock-review"
	servertest.WriteTicketWith(t, store, "proj", "epic", "01", "mock-review", ticket)
	epicDir := filepath.Join(store, "proj", "epic")
	writePicture(t, epicDir, "mock.png", 10, 20)
	writePicture(t, epicDir, "built.png", 30, 40)
	writePicture(t, epicDir, "before.png", 50, 60)
	writePicture(t, epicDir, "after.png", 70, 80)
	if err := reviewdata.Update(epicDir, func(d *reviewdata.Data) error { change(d); return nil }); err != nil {
		t.Fatal(err)
	}
	return servertest.StartWithStore(t, store), epicDir
}

func writePicture(t *testing.T, epicDir, name string, width, height int) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	dir := reviewdata.PicturesDir(epicDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

var waiting = servertest.TicketOpts{PauseReason: "mock-review"}

func differs(screen reviewdata.Screen) reviewdata.GroupScreen {
	return reviewdata.GroupScreen{Screen: screen, Differences: []reviewdata.Difference{{
		Part: "title", Property: "color", MockValue: "red", BuiltValue: "blue",
		MockBox: reviewdata.Box{X: 1, Y: 2, Width: 3, Height: 4}, BuiltBox: reviewdata.Box{X: 5, Y: 6, Width: 7, Height: 8},
		MockPicture: "mock.png", BuiltPicture: "built.png",
	}}}
}

func seedFullReview(d *reviewdata.Data) {
	d.Rounds = []reviewdata.Round{
		{Number: 1, Groups: []reviewdata.Group{{ID: "g9", Title: "old round"}}},
		{
			Number: 2,
			Groups: []reviewdata.Group{
				{ID: "g1", Title: "Title color", Reason: "a token", Recommendation: "fix", Screens: []reviewdata.GroupScreen{differs(wideScreen), differs(phoneScreen)}},
				{ID: "g2", Title: "Did not open", Screens: []reviewdata.GroupScreen{{Screen: closedScreen, NotOpened: true}}},
			},
			Answers: []reviewdata.Answer{
				{Group: "g1", Screen: &phoneScreen, Choice: reviewdata.FixBuild, Note: "phone"},
				{Group: "g2", Choice: reviewdata.KeepBuild, Note: "later"},
			},
			ShownRepairs: []string{"r1"},
		},
	}
	d.Measurements = []reviewdata.Measurement{
		{GroupScreen: differs(wideScreen), MockSize: reviewdata.Size{Width: 10, Height: 20}, BuiltSize: reviewdata.Size{Width: 30, Height: 40}},
	}
	d.Repairs = []reviewdata.Repair{
		{ID: "r0", Title: "not shown"},
		{ID: "r1", Title: "Wider box", Screen: wideScreen, Proofs: []reviewdata.Proof{{Part: "box", Property: "width", Proof: "spec"}}, BeforePicture: "before.png", AfterPicture: "after.png"},
	}
	d.Marks = []reviewdata.Mark{{Repair: "r1", Choice: reviewdata.UndoRepair}}
}

func read(t *testing.T, h *servertest.Harness) wirereview.Review {
	t.Helper()
	got, err := h.Client.Tickets.MockReview(t.Context(), "proj:epic")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestRead_ListsTheOpenDifferencesBeforeAnyGroup(t *testing.T) {
	t.Parallel()
	screen := reviewdata.Screen{File: "/mocks/m.html", State: "open", Width: "390"}
	title := reviewdata.Difference{Part: "title", Property: "color", MockValue: "red", BuiltValue: "blue"}
	approved := reviewdata.Difference{Part: "title", Property: "width", MockValue: "8px", BuiltValue: "9px"}
	measured := func(box float64) func(*reviewdata.Data) {
		return func(d *reviewdata.Data) {
			moved := title
			moved.MockBox, moved.BuiltPicture = reviewdata.Box{Width: box}, "built.png"
			d.SetMeasurement(reviewdata.Measurement{GroupScreen: reviewdata.GroupScreen{
				Screen: screen, Differences: []reviewdata.Difference{moved, approved},
			}})
			d.Approvals = []reviewdata.Approval{{
				Screen: screen, Part: approved.Part, Property: approved.Property,
				MockValue: approved.MockValue, BuiltValue: approved.BuiltValue,
			}}
		}
	}
	h, epicDir := reviewEpicAt(t, servertest.TicketOpts{
		Sections: "## Mock check\n\n- " + screen.File + ", open, 390px, parts: title\n",
	}, measured(1))
	want := []wirereview.OpenScreen{{
		File: screen.File, State: "open", Width: "390",
		Differences: []wirereview.OpenDifference{{
			ID: mockreview.DifferenceID(title), Part: "title", Property: "color", MockValue: "red", BuiltValue: "blue",
		}},
	}}

	first := read(t, h)
	if first.State != wirereview.StateNone || !reflect.DeepEqual(first.Open, want) || want[0].Differences[0].ID == "" {
		t.Errorf("state %q, open = %+v, want none, %+v", first.State, first.Open, want)
	}

	if err := reviewdata.Update(epicDir, func(d *reviewdata.Data) error { measured(2)(d); return nil }); err != nil {
		t.Fatal(err)
	}
	if got := read(t, h).Open; !reflect.DeepEqual(got, want) {
		t.Errorf("open after the second run = %+v, want %+v", got, want)
	}
}

func TestRead_ReturnsEveryPartOfTheLastRound(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, waiting, seedFullReview)

	got := read(t, h)

	screenURL := func(screen, side string) string {
		return "/v1/mock-review/picture?address=proj%3Aepic&group=g1&screen=" + screen + "&side=" + side
	}
	changes := []wirereview.Change{{
		Part: "title", Property: "color", MockValue: "red", BuiltValue: "blue",
		MockBox: wirereview.Box{X: 1, Y: 2, Width: 3, Height: 4}, BuiltBox: wirereview.Box{X: 5, Y: 6, Width: 7, Height: 8},
	}}
	want := wirereview.Review{
		State: wirereview.StateWaiting, LaterRound: true, Updates: 1, Answered: 1, Total: 2,
		FixTickets: []string{},
		Groups: []wirereview.Group{
			{ID: "g1", Title: "Title color", Reason: "a token", Recommendation: "fix", FixTickets: []string{}, Screens: []wirereview.Screen{
				{
					File: "m.html", State: "open", Width: "1280", Changes: changes,
					Mock:  &wirereview.Picture{URL: screenURL("0", "mock"), Width: 10, Height: 20},
					Built: &wirereview.Picture{URL: screenURL("0", "built"), Width: 30, Height: 40},
				},
				{
					File: "m.html", State: "open", Width: "390", Changes: changes,
					Answer: &wirereview.Answer{Choice: wirereview.ChoiceFix, Note: "phone"},
					Mock:   &wirereview.Picture{URL: screenURL("1", "mock")},
					Built:  &wirereview.Picture{URL: screenURL("1", "built")},
				},
			}},
			{
				ID: "g2", Title: "Did not open", Failed: true, Answered: true, FixTickets: []string{},
				Answer:  &wirereview.Answer{Choice: wirereview.ChoiceKeep, Note: "later"},
				Screens: []wirereview.Screen{{File: "m.html", State: "closed", Width: "390", Failed: true, Changes: []wirereview.Change{}}},
			},
		},
		Repairs: []wirereview.Repair{{
			ID: "r1", Title: "Wider box", File: "m.html", State: "open", Width: "1280", Undone: true,
			Proofs:      []wirereview.Proof{{Part: "box", Property: "width", Proof: "spec"}},
			Before:      wirereview.Picture{URL: "/v1/mock-review/picture?address=proj%3Aepic&repair=r1&side=before", Width: 50, Height: 60},
			After:       wirereview.Picture{URL: "/v1/mock-review/picture?address=proj%3Aepic&repair=r1&side=after", Width: 70, Height: 80},
			BeforeBoxes: []wirereview.Box{}, AfterBoxes: []wirereview.Box{},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("review =\n%+v\nwant\n%+v", got, want)
	}
}

func TestRead_PictureURLsServeTheStoredFiles(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, waiting, seedFullReview)
	base := "/v1/mock-review/picture?address=proj%3Aepic&"

	for query, width := range map[string]int{
		"group=g1&screen=0&side=mock":  10,
		"group=g1&screen=0&side=built": 30,
		"repair=r1&side=before":        50,
		"repair=r1&side=after":         70,
	} {
		data, err := h.Client.Tickets.MockReviewPicture(t.Context(), base+query)
		if err != nil {
			t.Errorf("%s: %v", query, err)
			continue
		}
		if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != width {
			t.Errorf("%s: width = %d, %v, want %d", query, cfg.Width, err, width)
		}
	}
}

func TestRead_ShowsTheMockOfAScreenThatDidNotOpen(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, seedFullReview)
	writePicture(t, epicDir, mockresults.MockPictureName(epicDir, closedScreen.File, closedScreen.State, closedScreen.Width), 90, 10)

	screen := read(t, h).Groups[1].Screens[0]

	if screen.Mock == nil || screen.Mock.Width != 90 || screen.Built != nil {
		t.Fatalf("mock = %+v, built = %+v, want only the mock", screen.Mock, screen.Built)
	}
	data, err := h.Client.Tickets.MockReviewPicture(t.Context(), screen.Mock.URL)
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != 90 {
		t.Errorf("width = %d, %v, want 90", cfg.Width, err)
	}
}

func TestRead_ReturnsBothPicturesOfAPartTheMockCannotShow(t *testing.T) {
	t.Parallel()
	unshown := reviewdata.GroupScreen{Screen: closedScreen, Unshown: []reviewdata.UnshownPart{{Part: "title", Why: "hidden"}}}
	h, epicDir := reviewEpicAt(t, waiting, func(d *reviewdata.Data) {
		seedFullReview(d)
		d.Rounds[1].Groups[1].Screens = []reviewdata.GroupScreen{unshown}
		d.Measurements = append(d.Measurements, reviewdata.Measurement{
			GroupScreen: unshown,
			MockSize:    reviewdata.Size{Width: 90, Height: 10}, BuiltSize: reviewdata.Size{Width: 80, Height: 11},
		})
	})
	mockName, buildName := mockresults.PictureUnit{
		TicketPath: filepath.Join(epicDir, "issues", "01-mock-review.md"),
		File:       closedScreen.File, State: closedScreen.State, Width: closedScreen.Width,
	}.Names()
	writePicture(t, epicDir, mockName, 90, 10)
	writePicture(t, epicDir, buildName, 80, 11)

	screen := read(t, h).Groups[1].Screens[0]

	if screen.Failed || screen.Mock == nil || screen.Built == nil {
		t.Fatalf("screen = %+v, want not failed, with both pictures", screen)
	}
	for url, width := range map[string]int{screen.Mock.URL: 90, screen.Built.URL: 80} {
		data, err := h.Client.Tickets.MockReviewPicture(t.Context(), url)
		if err != nil {
			t.Errorf("%s: %v", url, err)
			continue
		}
		if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != width {
			t.Errorf("%s: width = %d, %v, want %d", url, cfg.Width, err, width)
		}
	}
}

func TestRead_ReturnsTheBuildAgentsNote(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, waiting, func(d *reviewdata.Data) {
		seedFullReview(d)
		d.Rounds[1].Groups[1].Screens[0].Note = "open the panel first"
	})

	got := read(t, h).Groups

	if note := got[1].Screens[0].Note; note != "open the panel first" {
		t.Errorf("note = %q, want the stored one", note)
	}
	if note := got[0].Screens[0].Note; note != "" {
		t.Errorf("note = %q, want none", note)
	}
}

func TestRead_ServesOnlyAskPicturesByName(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, func(*reviewdata.Data) {})
	writePicture(t, epicDir, "ask-1.png", 90, 10)
	base := "/v1/mock-review/picture?address=proj%3Aepic&question="

	data, err := h.Client.Tickets.MockReviewPicture(t.Context(), base+"ask-1.png")
	if err != nil {
		t.Fatalf("ask picture: %v", err)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != 90 {
		t.Errorf("width = %d, %v, want 90", cfg.Width, err)
	}
	for _, name := range []string{"mock.png", "ask-none.png", "ask-/../mock.png", "..%2Fmock-pictures%2Fask-1.png"} {
		if _, err := h.Client.Tickets.MockReviewPicture(t.Context(), base+name); err == nil || !strings.Contains(err.Error(), "404") {
			t.Errorf("%s: err = %v, want a 404", name, err)
		}
	}
}

func TestRead_RefusesAnUnknownPicture(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, waiting, seedFullReview)
	base := "/v1/mock-review/picture?address=proj%3Aepic&"

	for _, query := range []string{
		"group=g1&screen=0&side=before",
		"group=g1&screen=2&side=mock",
		"group=g1&screen=-1&side=mock",
		"group=g2&screen=0&side=mock",
		"group=g9&screen=0&side=mock",
		"repair=r0&side=before",
		"repair=r1&side=mock",
		"repair=nope&side=after",
	} {
		_, err := h.Client.Tickets.MockReviewPicture(t.Context(), base+query)
		if err == nil || !strings.Contains(err.Error(), "404") {
			t.Errorf("%s: err = %v, want a 404", query, err)
		}
	}
}

func TestRead_CountsAGroupOnlyWhenEveryScreenIsAnswered(t *testing.T) {
	t.Parallel()
	screenAnswer := func(s reviewdata.Screen) reviewdata.Answer {
		return reviewdata.Answer{Group: "g1", Screen: &s, Choice: reviewdata.FixBuild}
	}
	for name, tc := range map[string]struct {
		answers []reviewdata.Answer
		want    int
	}{
		"no answer":       {nil, 0},
		"one screen":      {[]reviewdata.Answer{screenAnswer(wideScreen)}, 0},
		"both screens":    {[]reviewdata.Answer{screenAnswer(wideScreen), screenAnswer(phoneScreen)}, 1},
		"the whole group": {[]reviewdata.Answer{{Group: "g1", Choice: reviewdata.KeepBuild}}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := reviewEpic(t, waiting, func(d *reviewdata.Data) {
				seedFullReview(d)
				round := &d.Rounds[1]
				round.Groups, round.Answers = round.Groups[:1], tc.answers
			})

			got := read(t, h)

			if got.Answered != tc.want || got.Total != 1 || got.Groups[0].Answered != (tc.want == 1) {
				t.Errorf("answered = %d of %d, flag %v, want %d of 1", got.Answered, got.Total, got.Groups[0].Answered, tc.want)
			}
		})
	}
}

// The review ticket is reopened after a finish, stays paused when there was
// nothing to wait for, and is done after a clean check.
func TestRead_ServesAFinishedReview(t *testing.T) {
	t.Parallel()
	for name, ticket := range map[string]servertest.TicketOpts{
		"reopened": {}, "still paused": waiting, "done": {Status: "done"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := reviewEpic(t, ticket, func(d *reviewdata.Data) {
				seedFullReview(d)
				round := &d.Rounds[1]
				round.Finished, round.FixTickets = true, []string{"03", "04"}
				round.Groups[0].FixTickets = []string{"03"}
			})

			got := read(t, h)

			if got.State != wirereview.StateFinished || got.Total != 2 || got.Groups[0].Answer != nil {
				t.Fatalf("state = %q with %d groups, want finished with 2", got.State, got.Total)
			}
			if a := got.Groups[0].Screens[1].Answer; a == nil || a.Choice != wirereview.ChoiceFix {
				t.Errorf("phone answer = %+v, want fix", a)
			}
			if !slices.Equal(got.FixTickets, []string{"03", "04"}) || !slices.Equal(got.Groups[0].FixTickets, []string{"03"}) {
				t.Errorf("fix tickets = %v, group's = %v", got.FixTickets, got.Groups[0].FixTickets)
			}
		})
	}
}

func TestRead_KeepsTheFinishedRoundWhileTheNextIsChecked(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, servertest.TicketOpts{}, func(d *reviewdata.Data) {
		seedFullReview(d)
		d.Rounds[1].Finished = true
		d.Rounds = append(d.Rounds, reviewdata.Round{Number: 3})
	})

	got := read(t, h)

	if got.State != wirereview.StateFinished || got.Total != 2 || len(got.Repairs) != 1 || got.Pending != nil {
		t.Fatalf("state = %q with %d groups and %d updates, pending = %+v", got.State, got.Total, len(got.Repairs), got.Pending)
	}
	if picture, err := h.Client.Tickets.MockReviewPicture(t.Context(), got.Repairs[0].Before.URL); err != nil || len(picture) == 0 {
		t.Errorf("picture of the finished round's update: %v", err)
	}
}

func emptyReview() wirereview.Review {
	return wirereview.Review{State: wirereview.StateNone, FixTickets: []string{}, Groups: []wirereview.Group{}, Repairs: []wirereview.Repair{}}
}

func TestRead_IsEmptyWithoutAReview(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, servertest.TicketOpts{}, func(*reviewdata.Data) {})

	got := read(t, h)

	if want := emptyReview(); !reflect.DeepEqual(got, want) {
		t.Errorf("review = %+v, want %+v", got, want)
	}
}

func TestRead_ReportsARecordedRoundThatDoesNotWaitYet(t *testing.T) {
	t.Parallel()
	// The review ticket is still open, so no review waits for the Person.
	h := reviewEpic(t, servertest.TicketOpts{}, seedFullReview)

	got := read(t, h)

	want := emptyReview()
	want.Pending = &wirereview.PendingRound{Updates: 1, Groups: []wirereview.PendingGroup{
		{ID: "g1", Title: "Title color", Screens: 2},
		{ID: "g2", Title: "Did not open", Screens: 1},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("review = %+v with pending %+v, want pending %+v", got, got.Pending, want.Pending)
	}
}

func TestRead_ReportsARecordedRoundOfOnlyUpdates(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, servertest.TicketOpts{}, func(d *reviewdata.Data) {
		seedFullReview(d)
		d.Rounds[1].Groups = nil
	})

	got := read(t, h).Pending

	want := &wirereview.PendingRound{Updates: 1, Groups: []wirereview.PendingGroup{}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pending = %+v, want %+v", got, want)
	}
}

func TestRead_ReportsARecordedRoundBesideTheFinishedOne(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, servertest.TicketOpts{}, func(d *reviewdata.Data) {
		seedFullReview(d)
		d.Rounds[1].Finished = true
		d.Rounds = append(d.Rounds, reviewdata.Round{Number: 3, Groups: []reviewdata.Group{{ID: "g3", Title: "Next"}}})
	})

	got := read(t, h)

	want := &wirereview.PendingRound{Groups: []wirereview.PendingGroup{{ID: "g3", Title: "Next"}}}
	if got.State != wirereview.StateFinished || got.Total != 2 || !reflect.DeepEqual(got.Pending, want) {
		t.Errorf("state = %q with %d groups and pending %+v, want %+v", got.State, got.Total, got.Pending, want)
	}
}

func TestRead_RefusesABadEpicAddress(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, waiting, seedFullReview)

	for address, code := range map[string]string{
		"proj:nope": "404",
		"proj:..":   "400",
		"..:epic":   "400",
		"epic":      "400",
	} {
		_, err := h.Client.Tickets.MockReview(t.Context(), address)
		if err == nil || !strings.Contains(err.Error(), code) {
			t.Errorf("%s: err = %v, want a %s", address, err, code)
		}
	}
}
