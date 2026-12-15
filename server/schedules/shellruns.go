package schedules

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/elentok/gx/fsutil"
)

const (
	shellRunsFileName = "shellruns.json"
	maxFinishedRuns   = 10
)

// RunStatus is the state of one shell run record.
type RunStatus string

const (
	RunWaiting     RunStatus = "waiting"
	RunRunning     RunStatus = "running"
	RunPassed      RunStatus = "passed"
	RunFailed      RunStatus = "failed"
	RunSkipped     RunStatus = "skipped"
	RunInterrupted RunStatus = "interrupted"
)

// Active reports whether the run has not ended yet.
func (s RunStatus) Active() bool { return s == RunWaiting || s == RunRunning }

// ShellRun is one Shell, Cleanup or Daily full check run on this machine. It is
// not a One-off ticket and never reaches the One-off list or the Queue.
type ShellRun struct {
	ID       string    `json:"id"`
	Key      Key       `json:"key"`
	SetTime  time.Time `json:"set_time"`
	Status   RunStatus `json:"status"`
	Started  time.Time `json:"started,omitzero"`
	Finished time.Time `json:"finished,omitzero"`
	// ExitCode is nil until the run ends.
	ExitCode *int `json:"exit_code,omitempty"`
	// Reason says why a run was skipped.
	Reason string `json:"reason,omitempty"`
	// ReasonText is the line the skipping verb printed.
	ReasonText string `json:"reason_text,omitempty"`
	// Load is the latest 1-minute load average seen while the run waited.
	Load float64 `json:"load,omitempty"`
	// WaitingFor is the row text of a Daily run that waits for the slot.
	WaitingFor string `json:"waiting_for,omitempty"`
	// OutputPath is the output file, inside the state dir.
	OutputPath string `json:"output_path,omitempty"`
}

type scheduleRuns struct {
	Runs []ShellRun `json:"runs,omitempty"`
}

type shellRunsFile struct {
	NextID    int                     `json:"next_id"`
	Schedules map[string]scheduleRuns `json:"schedules,omitempty"`
}

// ShellRuns stores the shell run records beside state.json. Safe for concurrent use.
type ShellRuns struct {
	mu   sync.Mutex
	path string
	f    shellRunsFile
}

func openShellRuns(dir string) (*ShellRuns, error) {
	r := &ShellRuns{path: filepath.Join(dir, shellRunsFileName)}
	data, err := os.ReadFile(r.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &r.f); err != nil {
			return nil, err
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	return r, nil
}

func (r *ShellRuns) save() error {
	data, err := json.Marshal(r.f)
	if err != nil {
		return err
	}
	return fsutil.WriteFilePrivateAtomic(r.path, data)
}

// commit runs fn on a copy of the file and keeps it only when the save works.
// Callers hold r.mu.
func (r *ShellRuns) commit(fn func(f *shellRunsFile) error) error {
	next := shellRunsFile{NextID: r.f.NextID, Schedules: make(map[string]scheduleRuns, len(r.f.Schedules))}
	for k, v := range r.f.Schedules {
		v.Runs = slices.Clone(v.Runs)
		next.Schedules[k] = v
	}
	if err := fn(&next); err != nil {
		return err
	}
	prev := r.f
	r.f = next
	if err := r.save(); err != nil {
		r.f = prev
		return err
	}
	return nil
}

// Create stores a new record and returns its id. Only the newest 10 ended
// records of the Schedule stay, plus every active one.
func (r *ShellRuns) Create(run ShellRun) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var id string
	err := r.commit(func(f *shellRunsFile) error {
		f.NextID++
		id = "run-" + strconv.Itoa(f.NextID)
		run.ID = id
		sr := f.Schedules[run.Key.String()]
		sr.Runs = trimRuns(append(sr.Runs, run))
		f.Schedules[run.Key.String()] = sr
		return nil
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// trimRuns keeps every active run and the newest maxFinishedRuns ended ones.
func trimRuns(runs []ShellRun) []ShellRun {
	ended := 0
	for _, run := range runs {
		if !run.Status.Active() {
			ended++
		}
	}
	drop := ended - maxFinishedRuns
	if drop <= 0 {
		return runs
	}
	return slices.DeleteFunc(runs, func(run ShellRun) bool {
		if run.Status.Active() || drop == 0 {
			return false
		}
		drop--
		return true
	})
}

// Update applies fn to the record and saves it. The id and Schedule key stay.
func (r *ShellRuns) Update(id string, fn func(run *ShellRun)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.commit(func(f *shellRunsFile) error {
		for name, sr := range f.Schedules {
			for i := range sr.Runs {
				if sr.Runs[i].ID != id {
					continue
				}
				key := sr.Runs[i].Key
				fn(&sr.Runs[i])
				sr.Runs[i].ID, sr.Runs[i].Key = id, key
				sr.Runs = trimRuns(sr.Runs)
				f.Schedules[name] = sr
				return nil
			}
		}
		return fmt.Errorf("shell run %q not found", id)
	})
}

// Recent returns the Schedule's newest n records, newest first.
func (r *ShellRuns) Recent(k Key, n int) []ShellRun {
	r.mu.Lock()
	defer r.mu.Unlock()
	runs := slices.Clone(r.f.Schedules[k.String()].Runs)
	slices.Reverse(runs)
	if len(runs) > n {
		runs = runs[:max(n, 0)]
	}
	return runs
}

// Active lists every waiting or running record of every Schedule.
func (r *ShellRuns) Active() []ShellRun {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []ShellRun
	for _, sr := range r.f.Schedules {
		for _, run := range sr.Runs {
			if run.Status.Active() {
				out = append(out, run)
			}
		}
	}
	return out
}

// DeleteSchedule removes every record of one Schedule.
func (r *ShellRuns) DeleteSchedule(k Key) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.f.Schedules[k.String()]; !ok {
		return nil
	}
	return r.commit(func(f *shellRunsFile) error {
		delete(f.Schedules, k.String())
		return nil
	})
}

func (r *ShellRuns) keys() []Key {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Key, 0, len(r.f.Schedules))
	for name := range r.f.Schedules {
		out = append(out, splitKey(name))
	}
	return out
}
