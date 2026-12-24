package mockanswer_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/mockapprove"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/ticketlog"
)

const removalKey = "unit: \"default | badge\"\n"

// badgeUnit is the stored picture pair of the fixture's default state.
func badgeUnit(path string) mockresults.PictureUnit {
	return mockresults.PictureUnit{TicketPath: path, File: "/m/a.html", State: "default", Width: "390"}
}

func savePictures(t *testing.T, path, mock, build string) {
	t.Helper()
	err := mockresults.SavePictures(badgeUnit(path), mockresults.Pictures{Mock: []byte(mock), Build: []byte(build)})
	if err != nil {
		t.Fatal(err)
	}
}

func ask(t *testing.T, ask func(context.Context, string, string) (wire.QueueResult, error), keys string) wire.QueueResult {
	t.Helper()
	res, err := ask(context.Background(), addr, keyedAsk(keys))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func storedCopy(t *testing.T, path, name string) string {
	t.Helper()
	epic := filepath.Dir(filepath.Dir(path))
	raw, err := os.ReadFile(filepath.Join(mockreview.PicturesDir(epic), name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestAskPictures_RemovalStoresBothPicturesAndALaterCheckKeepsThem(t *testing.T) {
	t.Parallel()
	h, path := fixture(t)
	savePictures(t, path, "mock v1", "build v1")
	screen := mockreview.Screen{File: "/m/a.html", State: "default", Width: "390"}
	err := mockreview.Update(filepath.Dir(filepath.Dir(path)), func(d *mockreview.Data) error {
		d.SetMeasurement(mockreview.Measurement{
			GroupScreen: mockreview.GroupScreen{Screen: screen, Differences: []mockreview.Difference{
				{Part: "badge", MockBox: mockreview.Box{X: 1, Y: 2, Width: 3, Height: 4}},
				{Part: "card", MockBox: mockreview.Box{Width: 9, Height: 9}, BuiltBox: mockreview.Box{Width: 9, Height: 9}},
			}},
			MockSize:  mockreview.Size{Width: 390, Height: 800},
			BuiltSize: mockreview.Size{Width: 390, Height: 700},
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if res := ask(t, h.Client.Tickets.Ask, removalKey); res.Refused {
		t.Fatalf("ask = %+v", res)
	}
	savePictures(t, path, "mock v2", "build v2")

	got := ticketlog.QuestionOfEvent(logOf(t, path)[0]).Pictures
	if got == nil {
		t.Fatal("question has no pictures")
	}
	want := ticketlog.QuestionPictures{
		Mock:  ticketlog.QuestionPicture{File: got.Mock.File, Width: 390, Height: 800, Marks: [][4]float64{{1, 2, 3, 4}}},
		Build: ticketlog.QuestionPicture{File: got.Build.File, Width: 390, Height: 700},
	}
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("pictures = %+v, want %+v", *got, want)
	}
	if m, b := storedCopy(t, path, got.Mock.File), storedCopy(t, path, got.Build.File); m != "mock v1" || b != "build v1" {
		t.Errorf("copies = %q, %q; want the pictures of the time of the ask", m, b)
	}
}

func TestAskPictures_RemovalWithoutStoredPicturesIsRefused(t *testing.T) {
	t.Parallel()
	h, path := fixture(t)
	res := ask(t, h.Client.Tickets.Ask, removalKey)
	if !res.Refused || res.Reason != mockapprove.ReasonAskKey || !strings.Contains(res.Message, "gx tickets mock check") {
		t.Fatalf("ask = %+v; want refused %s naming the check", res, mockapprove.ReasonAskKey)
	}
	if n := len(logOf(t, path)); n != 0 {
		t.Errorf("log has %d events, want 0", n)
	}
}

func TestAskPictures_TerminalMockAsksWithoutPictures(t *testing.T) {
	t.Parallel()
	h, path := fixtureWith(t, mockCheckAndResults+"- /m/a.html | default | 390 | badge | pass | tree:t | h | \n")
	if res := ask(t, h.Client.Tickets.Ask, removalKey); res.Refused {
		t.Fatalf("ask = %+v", res)
	}
	if got := logOf(t, path)[0].Pictures; got != nil {
		t.Errorf("pictures = %+v, want none", got)
	}
}

// badgeCheck is a ## Mock check that lists the badge of one mock file.
func badgeCheck(mock string) string {
	return "\n## Mock check\n\n- " + mock + ", default, 390px, parts: badge\n"
}

func writeMock(t *testing.T, stateAttrs string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.html")
	if err := os.WriteFile(path, []byte(`<div data-mock-state="default" `+stateAttrs+`></div>`), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertAskedWithoutPictures(t *testing.T, section string) {
	t.Helper()
	h, path := fixtureWith(t, section)
	if res := ask(t, h.Client.Tickets.Ask, removalKey); res.Refused {
		t.Fatalf("ask = %+v", res)
	}
	if got := logOf(t, path)[0].Pictures; got != nil {
		t.Errorf("pictures = %+v, want none", got)
	}
}

func TestAskPictures_RemovalOfAPartACheckCannotPictureAsksWithoutPictures(t *testing.T) {
	t.Parallel()
	for name, result := range map[string]string{
		"state did not open":  "unchecked | web:t | h | the state did not open",
		"mock part not shown": "unchecked | web:t | h | the mock part is hidden",
		"nothing differs":     "pass | web:t | h | ",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assertAskedWithoutPictures(t, badgeCheck("/m/a.html")+"\n## Mock results\n\n- /m/a.html | default | 390 | badge | "+result+"\n")
		})
	}
}

func TestAskPictures_TerminalMockWithNoResultAsksWithoutPictures(t *testing.T) {
	t.Parallel()
	assertAskedWithoutPictures(t, badgeCheck(writeMock(t, "")))
}

func TestAskPictures_RemovalOfAWebPartNeverCheckedIsRefused(t *testing.T) {
	t.Parallel()
	h, _ := fixtureWith(t, badgeCheck(writeMock(t, `data-mock-scenario="s"`)))
	res := ask(t, h.Client.Tickets.Ask, removalKey)
	if !res.Refused || res.Reason != mockapprove.ReasonAskKey || !strings.Contains(res.Message, "gx tickets mock check") {
		t.Fatalf("ask = %+v; want refused %s naming the check", res, mockapprove.ReasonAskKey)
	}
}

func TestAskPictures_OrdinaryQuestionStoresNone(t *testing.T) {
	t.Parallel()
	h, path := fixture(t)
	savePictures(t, path, "mock", "build")
	if res := ask(t, h.Client.Tickets.Ask, ""); res.Refused {
		t.Fatalf("ask = %+v", res)
	}
	if got := logOf(t, path)[0].Pictures; got != nil {
		t.Errorf("pictures = %+v, want none", got)
	}
}
