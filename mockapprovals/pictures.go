package mockapprovals

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// ErrNoPictures refuses a removal question for a state with no stored pictures.
var ErrNoPictures = errors.New("no pictures are stored for this state: run `gx tickets mock check` first, then ask again")

// RemovalPictures finds the stored pictures of the state q asks to remove a part
// from. They are nil when q removes no part, or the mock can have none. save
// writes the copies they name, so call it once the question is accepted.
func RemovalPictures(projectDir, ticketPath string, q ticketlog.Question) (pictures *ticketlog.QuestionPictures, save func() error, err error) {
	save = func() error { return nil }
	state, part, ok := RemovesPart(q)
	if !ok || q.Fork {
		return nil, save, nil
	}
	if none, err := mockresults.NoFixture(projectDir); err != nil || none {
		return nil, save, err
	}
	body, err := os.ReadFile(ticketPath)
	if err != nil {
		return nil, save, err
	}
	units := unitsWithPart(mockmisses.Units(projectDir, string(body)), state, part)
	for _, u := range units {
		stored, err := mockresults.ReadPictures(mockresults.PictureUnit{
			TicketPath: ticketPath, File: u.File, State: u.State, Width: u.Width,
		})
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, save, err
		}
		return copyPictures(filepath.Dir(filepath.Dir(ticketPath)), u, part, stored)
	}
	// A refusal would leave the part for good when no check can make its pictures.
	if recordedNoPair(string(body), units, part) || slices.ContainsFunc(units, terminalMock) {
		return nil, save, nil
	}
	return nil, save, ErrNoPictures
}

func unitsWithPart(units []mockmisses.Unit, state, part string) []mockmisses.Unit {
	return slices.DeleteFunc(units, func(u mockmisses.Unit) bool {
		return u.State != state || !slices.Contains(u.Parts, part) && !storedPart([]mockmisses.Unit{u}, state, part)
	})
}

// recordedNoPair reports whether a recorded result says a check of the part ran
// and left no pictures to wait for. A terminal mock is never shot, so any of its
// results says that; a web fail always has pictures, so it never does.
func recordedNoPair(body string, units []mockmisses.Unit, part string) bool {
	for line := range strings.Lines(schema.Section(body, mockresults.Heading)) {
		r, ok := mockresults.ParseLine(line)
		if !ok || !slices.ContainsFunc(units, func(u mockmisses.Unit) bool {
			return u.File == r.File && u.State == r.State
		}) {
			continue
		}
		if r.Terminal() || r.Part == part && (r.Verdict == "unchecked" || r.Verdict == "pass") {
			return true
		}
	}
	return false
}

// terminalMock reports whether u's mock can be read and holds no web state.
func terminalMock(u mockmisses.Unit) bool {
	_, err := os.ReadFile(u.File)
	return err == nil && !mockmisses.HoldsWebStates(u.File)
}

// copyPictures names the question's own copies of stored by their content, so
// that a later screen check never changes them.
func copyPictures(epicDir string, u mockmisses.Unit, part string, stored mockresults.Pictures) (*ticketlog.QuestionPictures, func() error, error) {
	data, err := mockreview.Load(epicDir)
	if err != nil {
		return nil, nil, err
	}
	var m mockreview.Measurement
	screen := mockreview.Screen{File: u.File, State: u.State, Width: u.Width}
	if i := slices.IndexFunc(data.Measurements, func(m mockreview.Measurement) bool { return m.Screen == screen }); i >= 0 {
		m = data.Measurements[i]
	}
	pictures := &ticketlog.QuestionPictures{
		Mock:  ticketlog.QuestionPicture{File: copyName(stored.Mock), Width: m.MockSize.Width, Height: m.MockSize.Height},
		Build: ticketlog.QuestionPicture{File: copyName(stored.Build), Width: m.BuiltSize.Width, Height: m.BuiltSize.Height},
	}
	for _, d := range m.Differences {
		if d.Part != part {
			continue
		}
		pictures.Mock.Marks = appendMark(pictures.Mock.Marks, d.MockBox)
		pictures.Build.Marks = appendMark(pictures.Build.Marks, d.BuiltBox)
	}
	save := func() error {
		dir := mockreview.PicturesDir(epicDir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		return errors.Join(
			os.WriteFile(filepath.Join(dir, pictures.Mock.File), stored.Mock, 0o644),
			os.WriteFile(filepath.Join(dir, pictures.Build.File), stored.Build, 0o644),
		)
	}
	return pictures, save, nil
}

func copyName(png []byte) string {
	return fmt.Sprintf("ask-%x.png", sha256.Sum256(png))
}

// appendMark skips a box with no area: the part is missing on that side.
func appendMark(marks [][4]float64, b mockreview.Box) [][4]float64 {
	mark := [4]float64{b.X, b.Y, b.Width, b.Height}
	if b.Width <= 0 || b.Height <= 0 || slices.Contains(marks, mark) {
		return marks
	}
	return append(marks, mark)
}
