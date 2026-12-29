// Package mockreview holds the wire types of the mock review routes. It is its
// own package so server/wire stays under its size limit.
package mockreview

// State is where the epic's mock review stands.
type State string

const (
	StateNone     State = "none"
	StateWaiting  State = "waiting"
	StateFinished State = "finished"
)

// Choice is the Person's answer about a group or one of its screens.
type Choice string

const (
	ChoiceFix  Choice = "fix"
	ChoiceKeep Choice = "keep"
)

// MarkChoice is what the Person wants done with a repair.
type MarkChoice string

const (
	MarkChoiceUndo MarkChoice = "undo"
	MarkChoiceKeep MarkChoice = "keep"
)

// PicturePath is the route that serves one stored review picture.
const PicturePath = "/v1/mock-review/picture"

// ComparePicture is one side of the pictures a question card shows: the shape the
// web's compare view takes, with the boxes (x, y, width, height) to mark.
type ComparePicture struct {
	Label string       `json:"label"`
	Src   string       `json:"src"`
	W     int          `json:"w"`
	H     int          `json:"h"`
	Marks [][4]float64 `json:"marks" tstype:"Mark[]"`
}

// ScreenRef names one screen of a group.
type ScreenRef struct {
	File  string `json:"file"`
	State string `json:"state"`
	Width string `json:"width"`
}

// AnswerRequest saves or clears an answer. A nil Screen is the whole group, and
// an empty Choice clears. A set Each only turns the group's "Answer each screen"
// switch, and ignores the rest.
type AnswerRequest struct {
	Each    *bool      `json:"each,omitempty"`
	Address string     `json:"address"`
	Group   string     `json:"group"`
	Screen  *ScreenRef `json:"screen,omitempty"`
	Choice  Choice     `json:"choice,omitempty"`
	Note    string     `json:"note,omitempty"`
}

// MarkRequest saves Undo or Keep on one repair.
type MarkRequest struct {
	Address string     `json:"address"`
	Repair  string     `json:"repair"`
	Choice  MarkChoice `json:"choice"`
}

// FinishRequest finishes the waiting review of the epic.
type FinishRequest struct {
	Address string `json:"address"`
}

// Finished is the IDs of the fix tickets a finish made.
type Finished struct {
	FixTickets []string `json:"fix_tickets"`
}

// Saved is how many groups are answered after a save.
type Saved struct {
	Answered int `json:"answered"`
	Total    int `json:"total"`
	// AnsweredGroups are the IDs of the groups Answered counts.
	AnsweredGroups []string `json:"answered_groups"`
}

// Review is the waiting round of an epic's mock review, else its last finished
// one. It is empty when State is none.
type Review struct {
	State      State `json:"state"`
	LaterRound bool  `json:"later_round"`
	// FixTickets are the IDs of every fix ticket the finish made.
	FixTickets []string `json:"fix_tickets"`
	// Updates is the number of repairs the round shows.
	Updates int `json:"updates"`
	// Answered and Total count groups.
	Answered int      `json:"answered"`
	Total    int      `json:"total"`
	Groups   []Group  `json:"groups"`
	Repairs  []Repair `json:"repairs"`
	// Open is the differences nobody approved, with or without a round.
	Open []OpenScreen `json:"open,omitempty"`
	// Pending is the recorded round the Person cannot see yet.
	Pending *PendingRound `json:"pending,omitempty"`
}

// PendingRound is an unfinished round that does not wait for the Person.
type PendingRound struct {
	Groups []PendingGroup `json:"groups"`
	// Updates is the number of repairs the round records.
	Updates int `json:"updates"`
}

// PendingGroup is one recorded group of a PendingRound.
type PendingGroup struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Screens int    `json:"screens"`
}

// OpenScreen is one screen's open differences.
type OpenScreen struct {
	File        string           `json:"file"`
	State       string           `json:"state"`
	Width       string           `json:"width"`
	Differences []OpenDifference `json:"differences"`
}

// OpenDifference is one open difference, and the ID a group names it by.
type OpenDifference struct {
	ID         string `json:"id"`
	Part       string `json:"part"`
	Property   string `json:"property"`
	MockValue  string `json:"mock_value"`
	BuiltValue string `json:"built_value"`
}

// Group is the differences the Person answers together.
type Group struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
	// Recommendation is empty when there is none.
	Recommendation string `json:"recommendation"`
	// Failed is true when a screen of the group has no build to keep.
	Failed bool `json:"failed"`
	// Each is the "Answer each screen" switch.
	Each bool `json:"each"`
	// Answered is true when the review's count includes the group.
	Answered bool     `json:"answered"`
	Answer   *Answer  `json:"answer,omitempty"`
	Screens  []Screen `json:"screens"`
	// FixTickets are the group's, once the review is finished.
	FixTickets []string `json:"fix_tickets"`
}

// UnshownPart is a part the mock cannot show, and why.
type UnshownPart struct {
	Part string `json:"part"`
	Why  string `json:"why"`
}

// Screen is one screen of a group. A Failed screen did not open, and has no
// Built.
type Screen struct {
	File   string `json:"file"`
	State  string `json:"state"`
	Width  string `json:"width"`
	Failed bool   `json:"failed"`
	// Note is what the build Agent wrote when handing over a screen that did not open.
	Note    string        `json:"note,omitempty"`
	Unshown []UnshownPart `json:"unshown,omitempty"`
	Answer  *Answer       `json:"answer,omitempty"`
	Mock    *Picture      `json:"mock,omitempty"`
	Built   *Picture      `json:"built,omitempty"`
	Changes []Change      `json:"changes"`
}

// Answer is what the Person saved.
type Answer struct {
	Choice Choice `json:"choice"`
	Note   string `json:"note"`
}

// Picture is where to read a picture, and its pixel size.
type Picture struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Change is one property of one part that is not as the mock has it.
type Change struct {
	Part       string `json:"part"`
	Property   string `json:"property"`
	MockValue  string `json:"mock_value"`
	BuiltValue string `json:"built_value"`
	MockBox    Box    `json:"mock_box"`
	BuiltBox   Box    `json:"built_box"`
}

// Box is where a part sits on one side's picture.
type Box struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Repair is a change made without asking the Person.
type Repair struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	File   string  `json:"file"`
	State  string  `json:"state"`
	Width  string  `json:"width"`
	Proofs []Proof `json:"proofs"`
	Before Picture `json:"before"`
	After  Picture `json:"after"`
	// The boxes are what changed on each picture, to mark.
	BeforeBoxes []Box `json:"before_boxes"`
	AfterBoxes  []Box `json:"after_boxes"`
	// Undone is true when the Person marked the repair Undo.
	Undone bool `json:"undone"`
}

// Proof is why one difference of a repair was allowed to be fixed.
type Proof struct {
	Part     string `json:"part"`
	Property string `json:"property"`
	Proof    string `json:"proof"`
}
