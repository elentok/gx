package devbuild

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/procgroup"
	"github.com/elentok/gx/syshealth"
)

// Record names a running build's make, for the server start that follows one
// that died during the build.
type Record struct {
	PID int `json:"pid"`
	// Start is make's start time in Unix seconds. It tells make apart from a
	// later process with the same ID.
	Start int64 `json:"start"`
}

// RecordPath is where the server using stateDir keeps the record.
func RecordPath(stateDir string) string { return filepath.Join(stateDir, "devbuild.json") }

// WriteRecord replaces the record at path.
func WriteRecord(path string, r Record) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, data)
}

// ReadRecord reads the record at path.
func ReadRecord(path string) (Record, error) {
	var r Record
	data, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(data, &r)
}

// StopLeftover stops the process group of the build recorded at path, if its
// make still runs, and removes the record. It returns once the group is gone or
// killed. The caller must be the only owner of the record: no Builder using path
// may have started. grace is as Config.KillGrace.
//
// With make gone the group is left alone, whatever is still in it: nothing then
// shows that the group ID was not reused.
func StopLeftover(path string, grace time.Duration, log *slog.Logger) {
	r, err := ReadRecord(path)
	if errors.Is(err, fs.ErrNotExist) {
		// The usual start, so below the default log level.
		log.Debug("no leftover Dev build record", "path", path)
		return
	}
	// Removed last, so a server that dies during the stop leaves it for the next.
	defer removeRecord(path, log)
	if err != nil {
		log.Warn("unreadable Dev build record", "path", path, "error", err)
		return
	}
	start, err := syshealth.ProcessStart(r.PID)
	if err != nil || start != r.Start {
		log.Info("leftover Dev build not found, nothing stopped", "pid", r.PID, "error", err)
		return
	}
	log.Info("stopping the leftover Dev build", "pid", r.PID)
	procgroup.Stop(r.PID, graceOrDefault(grace))
}

// record saves the record of the make just started. A failure only costs the
// stop at a later server start.
func (b *Builder) record(pid int) {
	if b.cfg.RecordPath == "" {
		return
	}
	start, err := syshealth.ProcessStart(pid)
	if err == nil {
		err = WriteRecord(b.cfg.RecordPath, Record{PID: pid, Start: start})
	}
	if err != nil {
		b.cfg.Log.Warn("no Dev build record written", "pid", pid, "error", err)
	}
}

func removeRecord(path string, log *slog.Logger) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Warn("cannot remove the Dev build record", "path", path, "error", err)
	}
}
