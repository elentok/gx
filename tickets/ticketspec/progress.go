package ticketspec

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/elentok/gx/fsutil"
)

const (
	// DraftsDir is the folder of a Design's map folder that holds its draft
	// files: the manifest, the body files and the progress file.
	DraftsDir = "drafts"
	// DraftManifestName is the manifest's file name in DraftsDir.
	DraftManifestName = "manifest.yaml"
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

// TicketProgress is one drafted ticket in the progress file.
type TicketProgress struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	// Writer is the writer's number; 0 is the main session.
	Writer   int           `json:"writer"`
	State    ProgressState `json:"state"`
	Problems []string      `json:"problems,omitempty"`
}

// Progress is the progress file of one drafted manifest, in plan order.
type Progress struct {
	Tickets []TicketProgress `json:"tickets"`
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
