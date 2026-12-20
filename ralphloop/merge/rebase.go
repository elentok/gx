package merge

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	// ConflictResolutionTimeout is how long a conflict agent may hold the merge lock.
	ConflictResolutionTimeout = 30 * time.Minute

	// MergeDeferCap outlasts a whole conflict resolution by the lock holder,
	// plus its own. It bounds both a ticket's wait for the lock and a rebase's.
	MergeDeferCap = 2*ConflictResolutionTimeout + 10*time.Minute

	// RebaseLockPoll is how often the rebase looks at a held lock.
	RebaseLockPoll = 2 * time.Second
)

// ErrRebaseLockTimeout is the wait's failure at the cap.
var ErrRebaseLockTimeout = errors.New("Timed out waiting for a ticket merge")

// RebaseMarker keeps what a restore needs after a rebase of an epic.
type RebaseMarker struct {
	Epic string `json:"epic"`
	// TicketTips maps a ticket identifier to its branch's old tip, taken after
	// the ticket work-in-progress commits.
	TicketTips map[string]string `json:"ticket_tips"`
	// FeatureTipBefore and FeatureTipAfter bracket the feature branch's
	// work-in-progress commit.
	FeatureTipBefore string `json:"feature_tip_before"`
	FeatureTipAfter  string `json:"feature_tip_after"`
	// RemoteTip is origin/<epic>'s live tip; empty when not on origin.
	RemoteTip string `json:"remote_tip"`
}

// WriteRebaseMarker writes the marker beside the lock, atomically.
func WriteRebaseMarker(dir string, m RebaseMarker) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, rebaseMarkerFile+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmpPath, filepath.Join(dir, rebaseMarkerFile))
	}
	if err != nil {
		os.Remove(tmpPath)
	}
	return err
}

// ReadRebaseMarker returns the marker, or nil when none exists.
func ReadRebaseMarker(dir string) (*RebaseMarker, error) {
	b, err := os.ReadFile(filepath.Join(dir, rebaseMarkerFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m RebaseMarker
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// ClearRebaseMarker removes the marker. A missing one is not an error.
func ClearRebaseMarker(dir string) error {
	return removeIfExists(filepath.Join(dir, rebaseMarkerFile))
}

// RebaseInProgress reports whether a rebase marker sits in dir. The squash
// paths skip while it does.
func RebaseInProgress(dir string) (bool, error) {
	m, err := ReadRebaseMarker(dir)
	return m != nil, err
}

// RebaseLockWait is the clock and limits of AcquireForRebase; zero fields take
// the production values.
type RebaseLockWait struct {
	Cap   time.Duration
	Poll  time.Duration
	Sleep func(time.Duration)
	// OnWait, when set, is called with true when the first try finds the lock
	// held, and with false once the wait ends.
	OnWait func(waiting bool)
}

// AcquireForRebase takes the epic's merge lock, waiting while a live owner
// holds it. A lock whose owner is dead is cleared and taken at once. It only
// polls the lock file: it never signals the owner or a conflict agent. The
// lock's owner has no Ticket, so restart recovery treats it as a rebase's.
func AcquireForRebase(dir, epic string, w RebaseLockWait) error {
	if w.Cap <= 0 {
		w.Cap = MergeDeferCap
	}
	if w.Poll <= 0 {
		w.Poll = RebaseLockPoll
	}
	if w.Sleep == nil {
		w.Sleep = time.Sleep
	}
	waiting := false
	defer func() {
		if waiting && w.OnWait != nil {
			w.OnWait(false)
		}
	}()
	for waited := time.Duration(0); ; waited += w.Poll {
		err := AcquireMergeLockAt(dir, epic, "", "")
		if !errors.Is(err, ErrMergeLocked) {
			return err
		}
		if !waiting && w.OnWait != nil {
			waiting = true
			w.OnWait(true)
		}
		owner, err := ReadMergeLock(dir)
		if err != nil {
			return err
		}
		if owner != nil && !owner.Alive() {
			if err := ReleaseMergeLock(dir); err != nil {
				return fmt.Errorf("clearing orphan merge lock: %w", err)
			}
			continue
		}
		if waited >= w.Cap {
			return ErrRebaseLockTimeout
		}
		w.Sleep(w.Poll)
	}
}
