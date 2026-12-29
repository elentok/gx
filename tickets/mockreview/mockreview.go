// Package mockreview owns the mock review data of an epic: typed records in one
// JSON file in the epic folder, so the data moves with the epic when it is
// archived. A screen is named as tickets/mockresults names it.
package mockreview

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets/ticketmove"
)

const fileName = "mock-review.json"

// BehaviourRule tells a fix ticket's agent which `--behaviour-changed` value to
// report: only behaviour starts a verify ticket.
const BehaviourRule = "Look (`no`): a change in how the screen looks. A change of words only is look, also when the text follows the state of a step. Behaviour (`yes`): a change in what a button does, when something appears, or what gx saves."

// Data is everything stored for one epic. The zero value is an epic with no
// review.
type Data struct {
	Rounds     []Round    `json:"rounds,omitempty"`
	Marks      []Mark     `json:"marks,omitempty"`
	Repairs    []Repair   `json:"repairs,omitempty"`
	FixTickets []string   `json:"fix_tickets,omitempty"`
	Approvals  []Approval `json:"approvals,omitempty"`
	// FixVerifies maps a fix ticket to the verify ticket added for it.
	FixVerifies map[string]string `json:"fix_verifies,omitempty"`
	// Measurements are what the screen check last found, one per screen that
	// differs or has a part the mock cannot show.
	Measurements []Measurement `json:"measurements,omitempty"`
}

// Measurement is one screen's measured differences and its picture sizes.
type Measurement struct {
	GroupScreen
	MockSize  Size `json:"mock_size"`
	BuiltSize Size `json:"built_size"`
}

// Size is the pixel size of a picture.
type Size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// SetMeasurement replaces the record of m's screen. A screen with no difference
// and no unshown part has none.
func (d *Data) SetMeasurement(m Measurement) {
	i := slices.IndexFunc(d.Measurements, func(old Measurement) bool { return old.Screen == m.Screen })
	switch {
	case len(m.Differences) == 0 && len(m.Unshown) == 0:
		if i >= 0 {
			d.Measurements = slices.Delete(d.Measurements, i, i+1)
		}
	case i >= 0:
		d.Measurements[i] = m
	default:
		d.Measurements = append(d.Measurements, m)
	}
}

// DropState removes the records of a mock state at every width.
func (d *Data) DropState(file, state string) {
	d.Measurements = slices.DeleteFunc(d.Measurements, func(m Measurement) bool {
		return m.Screen.File == file && m.Screen.State == state
	})
}

// Round is one pass of the review. Its groups and answers are its own, so a
// later round never rewrites an earlier one.
type Round struct {
	Number  int      `json:"number"`
	Groups  []Group  `json:"groups,omitempty"`
	Answers []Answer `json:"answers,omitempty"`
	// Each are the IDs of the groups the Person answers screen by screen.
	Each []string `json:"each,omitempty"`
	// ShownRepairs are the IDs of the repairs this round shows.
	ShownRepairs []string `json:"shown_repairs,omitempty"`
	// Told and ToldRepairs are what the Person was last notified of.
	Told        []Group  `json:"told,omitempty"`
	ToldRepairs []string `json:"told_repairs,omitempty"`
	// Finished rounds take no more answers; the next check starts a new one.
	Finished bool `json:"finished,omitempty"`
	// Reopening marks a finish that is saved but may not yet have reopened the
	// review ticket. It has no effect once the ticket no longer waits.
	Reopening bool `json:"reopening,omitempty"`
	// FixTickets are the IDs of every fix ticket the finish made.
	FixTickets []string `json:"fix_tickets,omitempty"`
}

// Group is the differences the Person answers together.
type Group struct {
	ID             string        `json:"id"`
	Title          string        `json:"title"`
	Reason         string        `json:"reason"`
	Recommendation string        `json:"recommendation"`
	Screens        []GroupScreen `json:"screens,omitempty"`
	// FixTickets are set by the finish of the group's round.
	FixTickets []string `json:"fix_tickets,omitempty"`
}

// GroupScreen is one screen of a group with what differs on it.
type GroupScreen struct {
	Screen      Screen       `json:"screen"`
	Differences []Difference `json:"differences,omitempty"`
	// NotOpened and Unshown say why the screen has no differences. Only gx sets
	// them, from the recorded results.
	NotOpened bool          `json:"not_opened,omitempty"`
	Unshown   []UnshownPart `json:"unshown,omitempty"`
	// Note is what the build Agent said when it handed over a screen that then
	// did not open.
	Note string `json:"note,omitempty"`
}

// UnshownPart is a part the mock cannot show. Why is "missing", "hidden" or
// "duplicated".
type UnshownPart struct {
	Part string `json:"part"`
	Why  string `json:"why"`
}

// FixOnly says whether there is no build picture of the screen to keep.
func (s GroupScreen) FixOnly() bool { return s.NotOpened }

// Settles reports whether a answers s; a is nil with no answer. A fix of a part
// the mock cannot show has no difference to go by, so it needs a note.
func (s GroupScreen) Settles(a *Answer) bool {
	return a != nil && (a.Choice != FixBuild || len(s.Unshown) == 0 || strings.TrimSpace(a.Note) != "")
}

// AnswerFor is the answer that holds for one screen of a group: its own, else
// the group's. It is nil when there is neither.
func (r Round) AnswerFor(group string, screen Screen) *Answer {
	var whole *Answer
	for i, a := range r.Answers {
		switch {
		case a.Group != group:
		case a.Screen == nil:
			whole = &r.Answers[i]
		case *a.Screen == screen:
			return &r.Answers[i]
		}
	}
	return whole
}

// Screen is a mock file, state and width.
type Screen struct {
	File  string `json:"file"`
	State string `json:"state"`
	Width string `json:"width"`
}

// Difference is one property of one part that is not as the mock has it.
type Difference struct {
	Part       string `json:"part"`
	Property   string `json:"property"`
	MockValue  string `json:"mock_value"`
	BuiltValue string `json:"built_value"`
	MockBox    Box    `json:"mock_box"`
	BuiltBox   Box    `json:"built_box"`
	// The pictures are file names in PicturesDir.
	MockPicture  string `json:"mock_picture"`
	BuiltPicture string `json:"built_picture"`
}

// Box is where a part sits on one side's picture.
type Box struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Choice is the Person's answer about a group or one of its screens.
type Choice string

const (
	FixBuild  Choice = "fix"
	KeepBuild Choice = "keep"
)

// Answer is for the whole group when Screen is nil. Clearing it removes it.
type Answer struct {
	Group  string  `json:"group"`
	Screen *Screen `json:"screen,omitempty"`
	Choice Choice  `json:"choice"`
	Note   string  `json:"note,omitempty"`
}

// MarkChoice is what the Person wants done with a repair.
type MarkChoice string

const (
	UndoRepair MarkChoice = "undo"
	KeepRepair MarkChoice = "keep"
)

// Mark is the Person's Undo or Keep on one repair.
type Mark struct {
	Repair string     `json:"repair"`
	Choice MarkChoice `json:"choice"`
}

// Repair is a change made without asking the Person.
type Repair struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Screen Screen `json:"screen"`
	// OldSection is the state's element as the mock had it, to put back.
	OldSection string  `json:"old_section"`
	Proofs     []Proof `json:"proofs"`
	// Ticket is the address of the repairing ticket, Commit that of the build.
	Ticket string    `json:"ticket"`
	Time   time.Time `json:"time"`
	Commit string    `json:"commit"`
	// The pictures are file names in PicturesDir.
	BeforePicture string `json:"before_picture"`
	AfterPicture  string `json:"after_picture"`
	// The boxes are where the proven parts sit on each picture.
	BeforeBoxes []Box `json:"before_boxes,omitempty"`
	AfterBoxes  []Box `json:"after_boxes,omitempty"`
}

// Proof is why one difference of a repair was allowed to be fixed.
type Proof struct {
	Part     string `json:"part"`
	Property string `json:"property"`
	Proof    string `json:"proof"`
}

// Unfinished are the groups of the current round, none once it is finished.
func (d Data) Unfinished() []Group {
	n := len(d.Rounds)
	if n == 0 || d.Rounds[n-1].Finished {
		return nil
	}
	return d.Rounds[n-1].Groups
}

// Holds says whether the unfinished round has differences or unshown parts of
// screen.
func (d Data) Holds(screen Screen) bool {
	return slices.ContainsFunc(d.Unfinished(), func(g Group) bool {
		return slices.ContainsFunc(g.Screens, func(s GroupScreen) bool {
			return s.Screen == screen && (len(s.Differences) > 0 || len(s.Unshown) > 0)
		})
	})
}

// Settled says whether a finished round showed the repair, so no review owes the
// Person a look at it.
func (d Data) Settled(repair string) bool {
	return slices.ContainsFunc(d.Rounds, func(r Round) bool {
		return r.Finished && slices.Contains(r.ShownRepairs, repair)
	})
}

// Undone says whether the Person marked the repair to be undone.
func (d Data) Undone(repair string) bool {
	return slices.Contains(d.Marks, Mark{Repair: repair, Choice: UndoRepair})
}

// Approval is a difference the Person kept. The values tell whether a later
// difference is still the approved one.
type Approval struct {
	Screen     Screen `json:"screen"`
	Part       string `json:"part"`
	Property   string `json:"property"`
	MockValue  string `json:"mock_value"`
	BuiltValue string `json:"built_value"`
}

// Approve keeps a once. A changed value is a new difference, with its own record.
func (d *Data) Approve(a Approval) {
	if !slices.Contains(d.Approvals, a) {
		d.Approvals = append(d.Approvals, a)
	}
}

// PicturesDir is where the pictures that records name are kept.
func PicturesDir(epicDir string) string { return filepath.Join(epicDir, "mock-pictures") }

// Load reads an epic's review data. A missing file is empty data. It takes no
// lock: a write replaces the file whole.
func Load(epicDir string) (Data, error) {
	raw, err := os.ReadFile(filepath.Join(epicDir, fileName))
	if errors.Is(err, fs.ErrNotExist) {
		return Data{}, nil
	}
	if err != nil {
		return Data{}, err
	}
	var d Data
	if err := json.Unmarshal(raw, &d); err != nil {
		return Data{}, fmt.Errorf("reading %s in %s: %w", fileName, epicDir, err)
	}
	return d, nil
}

// Update reads, changes and writes an epic's review data under the epic lock, so
// the server and a command do not lose each other's changes. An error from
// change writes nothing. The epic folder must exist.
func Update(epicDir string, change func(*Data) error) error {
	unlock, err := ticketmove.LockEpic(epicDir)
	if err != nil {
		return err
	}
	defer unlock()
	d, err := Load(epicDir)
	if err != nil {
		return err
	}
	if err := change(&d); err != nil {
		return err
	}
	return Save(epicDir, d)
}

// Save writes the data for a caller that holds the epic lock through Update and
// needs it stored before its change function returns.
func Save(epicDir string, d Data) error {
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(filepath.Join(epicDir, fileName), raw)
}
