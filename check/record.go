package check

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/filelock"
	"github.com/elentok/gx/check/checklock"
	"github.com/elentok/gx/check/testcount"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

const (
	// recordRetention is how long run records are kept.
	recordRetention = 90 * 24 * time.Hour
	// recentWindow is how long run folders are kept, and how far back
	// ReadRecords sees. Records outlive it only for ReadHistory, so that no
	// other reader starts to see older runs.
	recentWindow = 30 * 24 * time.Hour
)

// How a record's branch relates to the work: a ralph-loop ticket branch, the
// project's trunk, or anything else.
const (
	LinkTicket = "ticket"
	LinkTrunk  = "trunk"
	LinkOther  = "other"
)

// KindRecord is one kind's line of a Record.
type KindRecord struct {
	Kind       string `json:"kind"`
	Status     Status `json:"status"`
	DurationMS int64  `json:"duration_ms"`
	SkipReason string `json:"skip_reason,omitempty"` // set when Status is skip
	// Failed names the failing tests of the brief runs this kind started. A
	// configured command that never calls `gx brief` has none.
	Failed []string `json:"failed,omitempty"`
	// Log is the kind's check log, which lists every failure.
	Log string `json:"log,omitempty"`
	// Slow names the tests that passed but ran over the slow limit. They are
	// also in Failed, so the finish guard sees them; a failing-test count
	// subtracts Slow from Failed.
	Slow     []string `json:"slow,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// Record is one line of <data>/check/<project>.jsonl: what one `gx check` run
// did and the tree it checked.
type Record struct {
	Run        string       `json:"run"`
	Time       string       `json:"time"`
	Kinds      []KindRecord `json:"kinds"`
	Exit       int          `json:"exit"`
	Scope      string       `json:"scope"`
	KindFilter string       `json:"kind_filter"`
	Branch     string       `json:"branch"`
	Worktree   string       `json:"worktree"`
	Head       string       `json:"head"`
	TreeID     string       `json:"tree_id"`
	TreeError  string       `json:"tree_error,omitempty"` // set when TreeID is empty
	Link       string       `json:"link"`
	// Auto is set only by a --auto run. Only such runs are a baseline for the
	// next --auto run (see LastPassingAuto).
	Auto   bool   `json:"auto,omitempty"`
	Epic   string `json:"epic,omitempty"`   // set for LinkTicket
	Ticket string `json:"ticket,omitempty"` // set for LinkTicket
	// Load averages (1 minute) at the start and end of the run; a record
	// without them reads as 0.
	LoadStart float64 `json:"load_start"`
	LoadEnd   float64 `json:"load_end"`
	// LockWaitMS is how long the run waited for the check lock; it is not part
	// of any kind's duration. Zero when it did not wait.
	LockWaitMS int64 `json:"lock_wait_ms"`
	// RunMS is the time from taking the check lock to the end of the last kind.
	RunMS int64 `json:"run_ms,omitempty"`
	// TestsRun is how many tests the test kind ran. It is absent, never 0, when
	// that is not known (see testcount).
	TestsRun int `json:"tests_run,omitempty"`
	// Affected is set only by an --affected run.
	Affected *AffectedRecord `json:"affected,omitempty"`
}

// AffectedRecord is what an --affected run picked. A package missing from
// Picked was skipped, so no skipped list is stored.
type AffectedRecord struct {
	Picked []string `json:"picked"`
	// BinaryRuns are the argv of the binary-tests runs, kept apart from Picked.
	BinaryRuns [][]string      `json:"binary_runs,omitempty"`
	Fallback   *FallbackRecord `json:"fallback,omitempty"`
}

// FallbackRecord is why the run fell back to the full test command, and the
// changed file that caused it when one did.
type FallbackRecord struct {
	Reason string `json:"reason"`
	File   string `json:"file,omitempty"`
}

func (m Mode) scope() string {
	return [...]string{"changed", "staged", "since", "full"}[m]
}

// RecordPath is the file that holds the run records of project.
func RecordPath(dataDir, project string) string {
	return filepath.Join(dataDir, "check", project+".jsonl")
}

// ProjectIn is the project name records of the repo at dir are filed under:
// the registered project's name in the ticket store at storePath, else the
// repo root's base name.
func ProjectIn(storePath, dir string) string {
	return projectFor(func(root string) (string, error) { return tickets.RootIn(storePath, root) }, dir)
}

// ProjectForDirs is ProjectIn with the store path read from dirs.
func ProjectForDirs(dirs config.Dirs, dir string) string {
	return projectFor(func(root string) (string, error) { return tickets.RootForDirs(dirs, root) }, dir)
}

// ResolveProject is ProjectForDirs for callers that must not guess: it returns
// what stopped the lookup. A repo with no project is not an error and keeps the
// folder name, as does a dir outside git.
func ResolveProject(dirs config.Dirs, dir string) (string, error) {
	root, err := repoRoot(dir)
	if err != nil {
		return filepath.Base(dir), nil
	}
	projectDir, err := tickets.RootForDirs(dirs, root)
	if errors.Is(err, tickets.ErrNoProject) {
		return filepath.Base(root), nil
	}
	if err != nil {
		return "", err
	}
	return tickets.ProjectName(projectDir), nil
}

// PassingElsewhere is the record file of a project other than project that
// holds a passing, unfiltered run of branch and tree; empty when none does. It
// only explains a refusal, so a file it cannot read is passed over.
func PassingElsewhere(dataDir, project, branch, tree string) string {
	entries, err := os.ReadDir(filepath.Join(dataDir, "check"))
	if err != nil {
		return ""
	}
	for _, e := range entries {
		other, ok := strings.CutSuffix(e.Name(), ".jsonl")
		if !ok || other == project {
			continue
		}
		recs, err := ReadRecords(dataDir, other)
		if err == nil && slices.ContainsFunc(FilterRecords(recs, branch, tree), func(r Record) bool {
			return r.Exit == ExitPass && r.KindFilter == ""
		}) {
			return RecordPath(dataDir, other)
		}
	}
	return ""
}

func projectFor(rootFor func(string) (string, error), dir string) string {
	root, err := repoRoot(dir)
	if err != nil {
		return filepath.Base(dir)
	}
	if projectDir, err := rootFor(root); err == nil {
		return tickets.ProjectName(projectDir)
	}
	return filepath.Base(root)
}

// ReadRecords returns the records of project from the last 30 days, oldest
// first. A missing file is empty; a line that does not decode is skipped.
func ReadRecords(dataDir, project string) ([]Record, error) {
	return readRecordsSince(dataDir, project, time.Now().Add(-recentWindow))
}

// ReadHistory is ReadRecords over every record that is kept, 90 days.
func ReadHistory(dataDir, project string) ([]Record, error) {
	return readRecordsSince(dataDir, project, time.Now().Add(-recordRetention))
}

// expired reports whether r is older than cutoff. A record whose time does not
// parse never is.
func expired(r Record, cutoff time.Time) bool {
	t, err := time.Parse(time.RFC3339, r.Time)
	return err == nil && t.Before(cutoff)
}

func readRecordsSince(dataDir, project string, cutoff time.Time) ([]Record, error) {
	data, err := os.ReadFile(RecordPath(dataDir, project))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var recs []Record
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		var r Record
		if len(line) > 0 && json.Unmarshal(line, &r) == nil && !expired(r, cutoff) {
			recs = append(recs, r)
		}
	}
	return recs, nil
}

// FilterRecords keeps the records of branch and tree; an empty one matches any.
func FilterRecords(recs []Record, branch, tree string) []Record {
	return slices.DeleteFunc(slices.Clone(recs), func(r Record) bool {
		return (branch != "" && r.Branch != branch) || (tree != "" && r.TreeID != tree)
	})
}

// LastPassingAuto returns the records of epic that can be the baseline of the
// next --auto run: passing, unfiltered --auto runs of a ticket branch of epic,
// newest first. recs is oldest first. The caller checks that a record's Head is
// still an ancestor of HEAD.
func LastPassingAuto(recs []Record, epic string) []Record {
	var out []Record
	for _, r := range slices.Backward(recs) {
		if r.Auto && r.Exit == ExitPass && r.KindFilter == "" && r.Link == LinkTicket && r.Epic == epic && r.Head != "" {
			out = append(out, r)
		}
	}
	return out
}

// newRecord describes the finished run.
func (r *runner) newRecord(opts Options, started time.Time, took time.Duration, res Result, lock *checklock.FullLock) Record {
	rec := Record{
		Run:        r.runID,
		RunMS:      took.Milliseconds(),
		Time:       started.UTC().Format(time.RFC3339),
		Exit:       res.Exit,
		Scope:      r.mode.scope(),
		KindFilter: strings.Join(opts.Kinds, ","),
		Worktree:   r.root,
		TreeID:     r.treeID,
		TreeError:  r.treeErr,
		Auto:       opts.Auto,
		Link:       LinkOther,
		LoadStart:  r.loadStart,
		LoadEnd:    r.loadEnd,
	}
	if lock != nil {
		rec.LockWaitMS = lock.Waited.Milliseconds()
	}
	if r.affected {
		rec.Affected = &AffectedRecord{Picked: append([]string{}, r.affectedPkgs...), BinaryRuns: r.binaryRuns}
		if r.fallback != "" {
			rec.Affected.Fallback = &FallbackRecord{Reason: r.fallback, File: r.fallbackFile}
		}
	}
	rec.Branch, _ = git.CurrentBranch(r.root)
	rec.Head, _ = git.RevParse(r.root, "HEAD")
	if epic, id, ok := ticketgit.ParseIterationBranch(rec.Branch); ok {
		rec.Link, rec.Epic, rec.Ticket = LinkTicket, epic, id
	} else if trunk, err := ticketgit.TrunkIn(r.ticketStore, r.root); err == nil && trunk == rec.Branch {
		rec.Link = LinkTrunk
	}

	failed := map[string][]string{}
	var count testcount.Count
	// A read error leaves the record without failed test names or a test count.
	err := brief.ScanIndex(r.dataDir, r.runID, func(l brief.IndexEntry) {
		if l.CheckRun == r.runID {
			failed[l.CheckKind] = append(failed[l.CheckKind], l.Failed...)
			if l.CheckKind == kindTest {
				count.Add(l)
			}
		}
	})
	if err == nil {
		rec.TestsRun = count.Total(slices.ContainsFunc(res.Kinds, func(k KindResult) bool { return k.cmdFailed }))
	}
	for _, k := range res.Kinds {
		kindFailed := slices.DeleteFunc(slices.Clone(failed[k.Kind]), func(n string) bool { return slices.Contains(k.Flaky, n) })
		rec.Kinds = append(rec.Kinds, KindRecord{
			Kind: k.Kind, Status: k.Status, SkipReason: k.Reason, DurationMS: k.Duration.Milliseconds(), Failed: append(kindFailed, k.SlowTests...), Log: k.Log, Slow: k.SlowTests, Warnings: k.Warnings,
		})
	}
	return rec
}

// appendRecord sweeps old records and run folders and appends rec in one
// O_APPEND write, both under the project's lock. A failed sweep never fails
// the run.
func appendRecord(dataDir, project string, rec Record, now time.Time) error {
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	path := RecordPath(dataDir, project)
	unlock, err := filelock.Lock(path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	sweepRecords(path, now.Add(-recordRetention))
	sweepRunDirs(filepath.Dir(path), now.Add(-recentWindow))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

func sweepRecords(path string, cutoff time.Time) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var kept bytes.Buffer
	dropped := false
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var r Record
		if json.Unmarshal(sc.Bytes(), &r) == nil && expired(r, cutoff) {
			dropped = true
			continue
		}
		kept.Write(sc.Bytes())
		kept.WriteByte('\n')
	}
	if !dropped {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, kept.Bytes(), 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

func sweepRunDirs(checkDir string, cutoff time.Time) {
	entries, err := os.ReadDir(checkDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = os.RemoveAll(filepath.Join(checkDir, e.Name()))
		}
	}
}
