package dailyrun

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/git"
)

// Record is what one Schedule remembers on this machine about its Daily full
// check runs. It sits beside the Schedule state, in a file of its own because
// the verb runs in another process than the server.
type Record struct {
	LastGreenCommit string    `json:"last_green_commit,omitempty"`
	LastGreenAt     time.Time `json:"last_green_at,omitzero"`
	// OutputLink points at the output of the last green run.
	OutputLink string    `json:"output_link,omitempty"`
	LastRedAt  time.Time `json:"last_red_at,omitzero"`
}

func recordPath(stateDir, project, slug string) string {
	return filepath.Join(stateDir, "schedules", "daily", project+"--"+slug+".json")
}

// TrunkUnchanged reports the trunk tip of the project at dir and whether it is
// the Schedule's last green commit. The verb's skip and the scheduler's slot
// guess both use it.
func TrunkUnchanged(dir, stateDir, project, slug string) (tip string, same bool, err error) {
	_, tip, same, err = trunkTip(dir, "", stateDir, project, slug)
	return tip, same, err
}

// trunkTip is TrunkUnchanged with an optional ref (empty: the default
// branch); it also returns the checkout's top level.
func trunkTip(dir, ref, stateDir, project, slug string) (top, tip string, same bool, err error) {
	if top, err = git.Toplevel(dir); err != nil {
		return "", "", false, err
	}
	if ref == "" {
		ref = git.TrunkBaseRef(top, git.RemoteDefaultBranch(top))
	}
	if tip, err = git.RevParse(top, ref); err != nil {
		return "", "", false, err
	}
	rec, err := ReadRecord(stateDir, project, slug)
	if err != nil {
		return "", "", false, err
	}
	return top, tip, rec.LastGreenCommit != "" && rec.LastGreenCommit == tip, nil
}

// ReadRecord loads the Schedule's record; a Schedule that never ran has none.
func ReadRecord(stateDir, project, slug string) (Record, error) {
	var rec Record
	data, err := os.ReadFile(recordPath(stateDir, project, slug))
	if errors.Is(err, os.ErrNotExist) {
		return rec, nil
	}
	if err != nil {
		return rec, err
	}
	return rec, json.Unmarshal(data, &rec)
}

// WriteRecord stores the Schedule's record; the fixture seeds a Last green line with it.
func WriteRecord(stateDir, project, slug string, rec Record) error {
	path := recordPath(stateDir, project, slug)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return fsutil.WriteFilePrivateAtomic(path, data)
}
