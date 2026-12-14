package ticketspec

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/elentok/gx/fsutil"
)

// ProgressState is how far a drafted ticket's body is.
type ProgressState string

const (
	// ProgressWaiting is a ticket that was never handed in.
	ProgressWaiting ProgressState = "waiting"
	// ProgressWritten passed the hand-in checks.
	ProgressWritten ProgressState = "written"
	// ProgressRefused was handed in and has Problems.
	ProgressRefused ProgressState = "refused"
)

// TicketProgress is one drafted ticket in the progress file. A rewrite keeps
// the JSON fields this type does not know.
type TicketProgress struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	// Writer is the writer's number; 0 is the main session.
	Writer   int           `json:"writer"`
	State    ProgressState `json:"state"`
	Problems []string      `json:"problems,omitempty"`
	// LastProblems is the text of the last refusal. A later hand-in that passes
	// clears Problems but keeps this, so a retro can read why the writer was refused.
	LastProblems []string `json:"last_problems,omitempty"`
	// Tries holds the writer number of each try, the planned one first.
	Tries []int `json:"tries,omitempty"`
	// HandedInAt is the time of the last `draft submit`. A recheck by `draft`
	// keeps it, since nobody handed anything in.
	HandedInAt time.Time `json:"handed_in_at,omitzero"`

	unknown map[string]json.RawMessage
}

// Retried reports whether the one retry is recorded.
func (t TicketProgress) Retried() bool { return len(t.Tries) > 1 }

// Plan takes the writer number of the draft plan. A recorded retry is kept, so a
// later draft run never puts an old writer back.
func (t *TicketProgress) Plan(writer int) {
	if t.Retried() {
		return
	}
	t.Writer, t.Tries = writer, nil
	if writer > 0 {
		t.Tries = []int{writer}
	}
}

// Retry records the one retry, under the same writer number.
func (t *TicketProgress) Retry() error {
	switch {
	case t.State == ProgressWritten:
		return errors.New("already handed in")
	case t.Writer == 0:
		return errors.New("the Main agent has it; there is no writer to retry")
	case t.Retried():
		return errors.New("the one retry is spent; move it to the Main agent with `gx tickets draft takeover`")
	}
	if len(t.Tries) == 0 {
		t.Tries = []int{t.Writer}
	}
	t.Tries = append(t.Tries, t.Writer)
	return nil
}

// TakeOver moves the ticket to the Main agent, keeping its tries.
func (t *TicketProgress) TakeOver() error {
	switch {
	case t.State == ProgressWritten:
		return errors.New("already handed in")
	case t.Writer != 0 && !t.Retried():
		return errors.New("its retry is not spent; record it with `gx tickets draft retry`")
	}
	t.Writer = 0
	return nil
}

// progressFields is TicketProgress without its JSON methods.
type progressFields TicketProgress

// UnmarshalJSON reads a row and holds on to its unknown fields.
func (t *TicketProgress) UnmarshalJSON(data []byte) error {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	if err := json.Unmarshal(data, (*progressFields)(t)); err != nil {
		return err
	}
	for _, known := range []string{"slug", "title", "writer", "state", "problems", "tries", "handed_in_at"} {
		delete(all, known)
	}
	t.unknown = all
	return nil
}

// MarshalJSON writes the known fields and the unknown ones the row was read with.
func (t TicketProgress) MarshalJSON() ([]byte, error) {
	data, err := json.Marshal(progressFields(t))
	if err != nil || len(t.unknown) == 0 {
		return data, err
	}
	all := maps.Clone(t.unknown)
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	return json.Marshal(all)
}

// Progress is the progress file of one drafted manifest, in plan order.
type Progress struct {
	// StartedAt is when the manifest was first drafted. It is stored because a
	// later draft run rewrites the manifest, so no file time keeps it.
	StartedAt time.Time        `json:"started_at,omitzero"`
	Tickets   []TicketProgress `json:"tickets"`
	// Refusals counts every refused `draft submit`. It is nil in a file started
	// before it was counted, which a later submit must not turn into a count.
	Refusals *int `json:"refusals,omitempty"`
	// ConfirmedSplit is the split of the last `draft confirm-split`.
	ConfirmedSplit []ConfirmedSlice `json:"confirmed_split,omitempty"`
}

// Ticket returns the row of slug, or nil.
func (p *Progress) Ticket(slug string) *TicketProgress {
	for i := range p.Tickets {
		if p.Tickets[i].Slug == slug {
			return &p.Tickets[i]
		}
	}
	return nil
}

// ProgressPath is the progress file of the manifest at path. It sits beside it,
// named after it, so two manifests in one folder keep two files.
func ProgressPath(manifestPath string) string {
	return strings.TrimSuffix(manifestPath, filepath.Ext(manifestPath)) + ".progress.json"
}

// LockProgress takes the exclusive lock that serialises draft and its hand-ins
// on one manifest, waiting for the current holder.
func LockProgress(manifestPath string) (unlock func(), err error) {
	f, err := os.OpenFile(ProgressPath(manifestPath)+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, fmt.Errorf("locking %s: %w", f.Name(), err)
	}
	return func() { f.Close() }, nil
}

// ReadProgress reads the progress file of a manifest. A missing file is an
// empty Progress. Writers of the file hold LockProgress; a reader needs no lock
// because the file is replaced as a whole.
func ReadProgress(manifestPath string) (Progress, error) {
	var p Progress
	data, err := os.ReadFile(ProgressPath(manifestPath))
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return p, fmt.Errorf("progress file %s: %w", ProgressPath(manifestPath), err)
	}
	return p, nil
}

// WriteProgress replaces the progress file of a manifest.
func WriteProgress(manifestPath string, p Progress) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(ProgressPath(manifestPath), append(data, '\n'))
}
