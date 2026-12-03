package claudelogin

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/procgroup"
	"github.com/elentok/gx/syshealth"
)

const (
	restartReason  = "gx restarted. Your login did not change."
	recordFileName = "claude-signin.json"
)

// signInRecord names the running sign-in for the server start that follows one
// that ended during it. It never holds the link or the code.
type signInRecord struct {
	ID  string `json:"id"`
	PID int    `json:"pid"`
	// Start is the process start time in Unix seconds. It tells the sign-in apart
	// from a later process with the same ID.
	Start int64 `json:"start"`
}

type recordFile struct {
	path string
	log  *slog.Logger
}

// write saves the record of the sign-in id. A failure only costs the stop at a
// later server start.
func (f recordFile) write(id string, pid int) bool {
	start, err := syshealth.ProcessStart(pid)
	var data []byte
	if err == nil {
		data, err = json.Marshal(signInRecord{ID: id, PID: pid, Start: start})
	}
	if err == nil {
		err = fsutil.WriteFilePrivateAtomic(f.path, data)
	}
	if err != nil {
		f.log.Warn("no Claude sign-in record written", "pid", pid, "err", err)
	}
	return err == nil
}

func (f recordFile) remove() {
	if err := os.Remove(f.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		f.log.Warn("cannot remove the Claude sign-in record", "err", err)
	}
}

// StopLeftoverSignIn stops the sign-in that an earlier server left running, and
// makes it the last ended one. Call it before the server takes requests.
func (l *Login) StopLeftoverSignIn() {
	file := l.signIn.file
	data, err := os.ReadFile(file.path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var r signInRecord
	if err == nil {
		err = json.Unmarshal(data, &r)
	}
	if err != nil {
		l.log.Warn("unreadable Claude sign-in record", "err", err)
		file.remove()
		return
	}
	if start, err := syshealth.ProcessStart(r.PID); err == nil && start == r.Start {
		l.log.Info("stopping the leftover Claude sign-in", "pid", r.PID)
		procgroup.Stop(r.PID, outputDelay)
	}
	// Removed after the stop, so a server that dies during it leaves the record.
	file.remove()
	l.signIn.change(func() {
		l.signIn.run = &signInRun{
			SignIn: SignIn{ID: r.ID, State: SignInFailed, Reason: restartReason},
			exited: true,
		}
	})
}
