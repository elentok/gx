package catalog

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/questionseed"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

//go:embed mockreviewpics
var mockReviewPics embed.FS

const (
	mockPickerPic  = "mock-298x474-e7aef0d2.png"
	buildPickerPic = "build-298x329-5ce1a434.png"
	mockCardPic    = "mock-274x52-185818e4.png"
	buildCardPic   = "build-274x116-2066a94b.png"
	beforeBoxPic   = "before-760x165-65e559bc.png"
	afterBoxPic    = "after-968x165-60bdafad.png"
	// The open question's own copies, as an ask stores them.
	askMockPic  = "ask-mock-picker.png"
	askBuildPic = "ask-build-picker.png"

	mockReviewFile = "model-select.html"
	mockOpenEpic   = "mock-open"
	phoneWidth     = "390"
	desktopWidth   = "1280"
)

func init() {
	Scenarios["mock-review"] = mockReviewScenario()
}

// mockReviewScenario is review-bundle, whose bundle-epic waits for a mock
// review, with one more epic per other review state and a One-off with an open
// "remove a part" question.
func mockReviewScenario() scenario {
	sc := reviewBundleScenario()
	review := func(id string) ticket {
		return ticket{ID: id, Slug: "mock-review", Opts: servertest.TicketOpts{
			Type: string(schema.TypeMockReview), PauseReason: string(schema.PauseMockReview),
		}}
	}
	// The base epics share one ticket slice.
	sc.Epics[0].Tickets = append(slices.Clone(sc.Epics[0].Tickets), review("17"))
	for _, name := range []string{"mock-screen-group", "mock-failed", "mock-second", "mock-updates", "mock-finished", "mock-save-fails", "mock-unshown"} {
		built := ticket{ID: "01", Slug: "model-picker", Opts: servertest.TicketOpts{Status: "done", DoneAt: "2026-02-10T11:00:00Z"}}
		sc.Epics = append(sc.Epics, epic{Project: project, Name: name, Tickets: []ticket{built, review("02")}})
	}
	// Measured and not grouped yet: its ticket names the mock states, so gx
	// lists their open differences.
	line := fmt.Sprintf("- %s/mocks/%s, is-out-card, %%spx, parts: out-card\n", mockOpenEpic, mockReviewFile)
	sc.Epics = append(sc.Epics, epic{Project: project, Name: mockOpenEpic, Tickets: []ticket{
		{ID: "01", Slug: "model-picker", Opts: servertest.TicketOpts{
			Status: "done", DoneAt: "2026-02-10T11:00:00Z",
			Sections: "## Mock check\n\n" + fmt.Sprintf(line, phoneWidth) + fmt.Sprintf(line, desktopWidth),
		}},
		{ID: "02", Slug: "mock-review", Opts: servertest.TicketOpts{Type: string(schema.TypeMockReview)}},
	}})
	sc.Epics = append(sc.Epics, epic{Project: project, Name: "one-offs", Tickets: []ticket{
		{ID: "01", Slug: "remove-footer", Opts: servertest.TicketOpts{PauseReason: string(schema.PauseSelfReported)}},
	}})
	sc.Questions = map[string]questionseed.Question{
		project + ":one-offs/01": {
			Summary: "Remove the Cancel and Switch buttons from the approved model picker?",
			Text:    "The build has no footer. The approved mock does. Removing an approved part needs your answer.",
			Block:   "type: options\nunit: model-picker | picker-footer\nrecommended: b\noptions:\n  - id: " + mockapprovals.ApproveOption + "\n    label: Remove the part\n    consequence: The mock is repaired without the buttons\n  - id: b\n    label: Keep the part\n    consequence: The buttons are added to the build\n",
			Handoff: "I stopped before the repair, because it removes an approved part.",
			Pictures: &ticketlog.QuestionPictures{
				Mock: ticketlog.QuestionPicture{
					File: askMockPic, Width: mockPictureSizes[mockPickerPic].Width, Height: mockPictureSizes[mockPickerPic].Height,
					Marks: [][4]float64{{0, 388, 298, 86}},
				},
				Build: ticketlog.QuestionPicture{
					File: askBuildPic, Width: mockPictureSizes[buildPickerPic].Width, Height: mockPictureSizes[buildPickerPic].Height,
				},
			},
		},
	}
	sc.StoreSeed = seedMockReviews
	return sc
}

// mockReviews is each epic's review data, by epic name.
func mockReviews() map[string]mockreview.Data {
	screens := func(state, mockPic, builtPic string, widths []string, differences ...mockreview.Difference) []mockreview.GroupScreen {
		for i := range differences {
			differences[i].MockPicture, differences[i].BuiltPicture = mockPic, builtPic
		}
		var out []mockreview.GroupScreen
		for _, w := range widths {
			out = append(out, mockreview.GroupScreen{
				Screen:      mockreview.Screen{File: mockReviewFile, State: state, Width: w},
				Differences: differences,
			})
		}
		return out
	}
	both := []string{phoneWidth, desktopWidth}
	gone := func(part string, at mockreview.Box) mockreview.Difference {
		return mockreview.Difference{Part: part, Property: "part", MockValue: "present", BuiltValue: "absent", MockBox: at}
	}
	buttons := mockreview.Group{
		ID:             "g1",
		Title:          "The model picker lost its Cancel and Switch buttons",
		Reason:         `The mock shows both buttons and an "is out" card. The build shows neither. No commit or decision removed them.`,
		Recommendation: string(mockreview.FixBuild),
		Screens: screens("model-picker", mockPickerPic, buildPickerPic, both,
			gone("out-card", mockreview.Box{X: 10, Y: 60, Width: 278, Height: 56}),
			gone("picker-footer", mockreview.Box{Y: 388, Width: 298, Height: 86}),
			mockreview.Difference{
				Part: "model-list", Property: "button[1] element", MockValue: "absent", BuiltValue: "Archive all",
				BuiltBox: mockreview.Box{X: 10, Y: 280, Width: 120, Height: 32},
			}),
	}
	card := mockreview.Group{
		ID:             "g2",
		Title:          `The "is out" card has an extra line about Settings`,
		Reason:         "The build adds three lines about the worker tier. The mock does not have them. No written decision covers this text.",
		Recommendation: string(mockreview.KeepBuild),
		Screens: screens("is-out-card", mockCardPic, buildCardPic, both, mockreview.Difference{
			Part: "out-card", Property: "height", MockValue: "52px", BuiltValue: "116px",
			MockBox:  mockreview.Box{Width: 274, Height: 52},
			BuiltBox: mockreview.Box{X: 2, Y: 55, Width: 270, Height: 59},
		}),
	}
	switcher := mockreview.Group{
		ID:             "g3",
		Title:          "The session model switcher has a different layout",
		Reason:         "The mock is a small sheet with three models and effort buttons. The build is a dialog with a filter and grouped models.",
		Recommendation: string(mockreview.FixBuild),
		Screens: screens("session-switcher", mockPickerPic, buildPickerPic, both, mockreview.Difference{
			Part: "model-switcher", Property: "height", MockValue: "474px", BuiltValue: "329px",
			MockBox:  mockreview.Box{Width: 298, Height: 474},
			BuiltBox: mockreview.Box{Width: 298, Height: 329},
		}),
	}
	// gx's own leftover and unopened groups carry no recommendation.
	screenGroup := card
	screenGroup.ID, screenGroup.Recommendation = "g1", ""
	screenGroup.Title = `Changes on the "is out" card that share no cause`
	screenGroup.Reason = "gx added these differences, which no group covered. There is no recommendation."
	screenGroup.Screens = card.Screens[:1]
	failed := mockreview.Group{
		ID:      "g1",
		Title:   "The model switcher screen did not open",
		Reason:  "The click on the model button found nothing, so gx could not picture the screen.",
		Screens: screens("session-switcher", "", "", []string{desktopWidth}),
	}
	failed.Screens[0].NotOpened = true
	failed.Screens[0].Note = "Open a session first: the model button is only in an open session."

	unshown := mockreview.Group{
		ID:             "g1",
		Title:          "The mock cannot show the model picker's footer",
		Reason:         "The footer is hidden in the mock, so gx has no difference to show.",
		Recommendation: string(mockreview.KeepBuild),
		Screens:        screens("model-picker", "", "", both),
	}
	for i := range unshown.Screens {
		unshown.Screens[i].Unshown = []mockreview.UnshownPart{{Part: "picker-footer", Why: "hidden"}}
	}

	const repairID = "repair-20260210T120000.000000000"
	wider := func(epicName, ticketID string) mockreview.Repair {
		return mockreview.Repair{
			ID:         repairID,
			Title:      "Message box is wider on desktop (760px to 968px)",
			Screen:     mockreview.Screen{File: mockReviewFile, State: "composer", Width: desktopWidth},
			OldSection: `<section data-mock-state="composer" style="width: 760px"></section>`,
			Proofs: []mockreview.Proof{{Part: "message-box", Property: "width",
				Proof: "commit d9994aca8 on main changed the width after the mock was saved."}},
			Ticket: project + ":" + epicName + "/" + ticketID,
			Time:   time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC), Commit: "d9994aca8",
			BeforePicture: repairID + "-before.png", AfterPicture: repairID + "-after.png",
			BeforeBoxes: []mockreview.Box{{Width: 760, Height: 165}},
			AfterBoxes:  []mockreview.Box{{Width: 968, Height: 165}},
		}
	}
	round := func(groups ...mockreview.Group) mockreview.Data {
		return mockreview.Data{Rounds: []mockreview.Round{{Number: 1, Groups: groups}}}
	}
	withRepair := func(d mockreview.Data, r mockreview.Repair) mockreview.Data {
		d.Repairs = []mockreview.Repair{r}
		d.Rounds[0].ShownRepairs = []string{r.ID}
		return d
	}
	later := switcher
	later.ID = "g1"
	finished := func(d mockreview.Data) mockreview.Data {
		r := &d.Rounds[0]
		r.Finished, r.FixTickets = true, []string{"03", "04"}
		r.Groups = slices.Clone(r.Groups)
		r.Groups[0].FixTickets, r.Groups[2].FixTickets = r.FixTickets[:1], r.FixTickets[1:]
		for i, choice := range []mockreview.Choice{mockreview.FixBuild, mockreview.KeepBuild, mockreview.FixBuild} {
			r.Answers = append(r.Answers, mockreview.Answer{Group: r.Groups[i].ID, Choice: choice})
		}
		return d
	}
	measured := func(g mockreview.Group) []mockreview.Measurement {
		var d mockreview.Data
		measure(&d, g)
		return d.Measurements
	}
	return map[string]mockreview.Data{
		"bundle-epic":       withRepair(round(buttons, card, switcher), wider("bundle-epic", "01")),
		"mock-screen-group": round(screenGroup),
		"mock-failed":       round(failed),
		"mock-second": {Rounds: []mockreview.Round{
			{Number: 1}, {Number: 2, Groups: []mockreview.Group{later}},
		}},
		"mock-updates":    withRepair(round(), wider("mock-updates", "01")),
		"mock-finished":   finished(withRepair(round(buttons, card, switcher), wider("mock-finished", "01"))),
		"mock-save-fails": round(buttons, card, switcher),
		"mock-unshown":    round(unshown),
		mockOpenEpic:      {Measurements: measured(card)},
	}
}

func seedMockReviews(storeDir, _ string) error {
	for name, review := range mockReviews() {
		dir := filepath.Join(storeDir, project, name)
		// A "## Mock check" line names a mock by its path, so the screens must too.
		if name == mockOpenEpic {
			for i := range review.Measurements {
				review.Measurements[i].Screen.File = filepath.Join(dir, "mocks", mockReviewFile)
			}
		}
		if err := seedMockPictures(dir, review); err != nil {
			return err
		}
		if err := seedRepairedMocks(dir, review.Repairs); err != nil {
			return err
		}
		err := mockreview.Update(dir, func(d *mockreview.Data) error {
			*d = review
			for _, r := range review.Rounds {
				for _, g := range r.Groups {
					measure(d, g)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if name == "mock-save-fails" {
			if err := breakSaves(dir); err != nil {
				return err
			}
		}
	}
	return writePictures(filepath.Join(storeDir, project, "one-offs"),
		map[string]string{askMockPic: mockPickerPic, askBuildPic: buildPickerPic})
}

// seedRepairedMocks writes each repair's mock as the repair left it, and points
// the repair at it: an undo rewrites that file, which gx names by its full path.
func seedRepairedMocks(epicDir string, repairs []mockreview.Repair) error {
	for i, r := range repairs {
		path := filepath.Join(epicDir, "mocks", r.Screen.File)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		page := fmt.Sprintf("<html><body><section data-mock-state=%q></section></body></html>\n", r.Screen.State)
		if err := os.WriteFile(path, []byte(page), 0o644); err != nil {
			return err
		}
		repairs[i].Screen.File = path
	}
	return nil
}

// breakSaves puts a directory in place of the epic's lock file, so every save
// fails and every read still works.
func breakSaves(epicDir string) error {
	lock := filepath.Join(epicDir, ".alloc.lock")
	if err := os.Remove(lock); err != nil {
		return err
	}
	return os.Mkdir(lock, 0o755)
}

// measure stores what the screen check would have found for the group.
func measure(d *mockreview.Data, g mockreview.Group) {
	for _, s := range g.Screens {
		var mock, built string
		switch {
		case len(s.Differences) > 0:
			mock, built = s.Differences[0].MockPicture, s.Differences[0].BuiltPicture
		case len(s.Unshown) > 0:
			mock, built = mockPickerPic, buildPickerPic
		default:
			continue
		}
		d.SetMeasurement(mockreview.Measurement{
			GroupScreen: s,
			MockSize:    mockPictureSizes[mock],
			BuiltSize:   mockPictureSizes[built],
		})
	}
}

// unshownPictures names the pair of a screen that has no difference to carry the
// names, as the screen check stores it.
func unshownPictures(epicDir string, s mockreview.Screen) (mock, built string) {
	return mockresults.PictureUnit{
		// Only the epic folder of the ticket path goes into the names.
		TicketPath: filepath.Join(epicDir, "issues", "review.md"),
		File:       s.File, State: s.State, Width: s.Width,
	}.Names()
}

var mockPictureSizes = map[string]mockreview.Size{
	mockPickerPic:  {Width: 298, Height: 474},
	buildPickerPic: {Width: 298, Height: 329},
	mockCardPic:    {Width: 274, Height: 52},
	buildCardPic:   {Width: 274, Height: 116},
}

// seedMockPictures writes the pictures the review's records name.
func seedMockPictures(epicDir string, review mockreview.Data) error {
	pictures := map[string]string{}
	for _, r := range review.Rounds {
		for _, g := range r.Groups {
			for _, s := range g.Screens {
				// A screen with no build to keep has only a mock picture.
				if s.FixOnly() {
					name := mockresults.MockPictureName(epicDir, s.Screen.File, s.Screen.State, s.Screen.Width)
					pictures[name] = mockPickerPic
				}
				if len(s.Unshown) > 0 {
					mock, built := unshownPictures(epicDir, s.Screen)
					pictures[mock], pictures[built] = mockPickerPic, buildPickerPic
				}
				for _, d := range s.Differences {
					pictures[d.MockPicture], pictures[d.BuiltPicture] = d.MockPicture, d.BuiltPicture
				}
			}
		}
	}
	for _, m := range review.Measurements {
		for _, d := range m.Differences {
			pictures[d.MockPicture], pictures[d.BuiltPicture] = d.MockPicture, d.BuiltPicture
		}
	}
	for _, r := range review.Repairs {
		pictures[r.BeforePicture], pictures[r.AfterPicture] = beforeBoxPic, afterBoxPic
	}
	return writePictures(epicDir, pictures)
}

// writePictures writes into the epic's picture folder; each value is the embedded
// picture to store under that file name.
func writePictures(epicDir string, pictures map[string]string) error {
	dir := mockreview.PicturesDir(epicDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, from := range pictures {
		data, err := mockReviewPics.ReadFile("mockreviewpics/" + from)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
