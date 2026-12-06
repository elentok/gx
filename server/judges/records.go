package judges

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/elentok/gx/fsutil"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

// record is what gx saves of one Judge. Parts, Listed and Backlogs are built at
// the first read and then kept, so a Judge never sees its assignment change
// under it. The embedded structs keep their keys flat in the JSON.
type record struct {
	Judge    string            `json:"judge"`
	FollowUp string            `json:"followUp"`
	Note     string            `json:"note,omitempty"`
	Key      string            `json:"key"`
	Parts    []string          `json:"parts,omitempty"`
	Listed   map[string]listed `json:"listed,omitempty"`
	Backlogs []string          `json:"backlogs,omitempty"`
	// NoClose is set on a judge that Reopen started: its submit may not close.
	NoClose bool `json:"no_close,omitempty"`
	// MaxPart is the largest plain estimate one part may have, saved when the
	// Judge is created so its prompt and its submit check agree.
	MaxPart int `json:"max_part,omitempty"`
	// Harness is the agent the Judge runs on, as its ticket pins it, so a later
	// switch of the project's default does not change what it publishes.
	Harness string `json:"harness,omitempty"`
	// Settled is set once the take-over has nothing left to do for a finished
	// Judge whose follow-up left follow-ups, so later passes skip the lookup.
	Settled bool `json:"settled,omitempty"`
	outcome
	session
}

// outcome is what the Judge's result did to its follow-up.
type outcome struct {
	// Closed says the result closed the follow-up.
	Closed bool `json:"closed,omitempty"`
	// MovedTo is the Backlog ticket the result made of the follow-up. FollowUp
	// keeps the old address, which the Judge submits with.
	MovedTo string `json:"moved_to,omitempty"`
}

// movedOrClosed reports a result that already moved or closed the follow-up.
func (o outcome) movedOrClosed() bool { return o.Closed || o.MovedTo != "" }

// session is what the Judge's launches and their agent sessions leave behind.
type session struct {
	Ready bool   `json:"ready,omitempty"`
	Read  []bool `json:"read,omitempty"`
	// CodexHome is the Codex home of a Codex judge's latest launch.
	CodexHome string `json:"codex_home,omitempty"`
	// Checkout is the folder the Judge's latest launch reads, which a submit
	// checks the parts against.
	Checkout string `json:"checkout,omitempty"`
}

// listed is where a ticket the assignment names was when it was built.
type listed struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

// maxPart is the largest plain estimate one part may have. A record saved
// before the limit was kept gets the limit in real work.
func (r record) maxPart() int {
	if r.MaxPart > 0 {
		return r.MaxPart
	}
	return ticketspec.SplitLimitTokens
}

func (r record) allRead() bool { return len(r.Read) > 0 && !slices.Contains(r.Read, false) }

func unknownJudge(judge string) string { return fmt.Sprintf("no judge %q", judge) }

// Records keeps the saved records of the Judges and their own folders in the gx
// state dir.
type Records struct {
	stateDir  string
	takeOvers *tickets.StatCache[takeOverFields]
	// mu guards the record files. A caller in the package holds it across load,
	// its own steps and save, and takes it after any other lock of Judges.
	mu sync.Mutex
}

// create saves rec as a new Judge's record, replacing any older one.
func (r *Records) create(rec record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.save(rec)
}

// MaxPart is the largest plain estimate a part of judge's result may have.
func (r *Records) MaxPart(judge tickets.Address) (int, error) {
	rec, err := r.known(judge.String())
	if err != nil {
		return 0, err
	}
	return rec.maxPart(), nil
}

// FollowUp is the address of the follow-up judge judges.
func (r *Records) FollowUp(judge tickets.Address) (string, error) {
	rec, err := r.known(judge.String())
	return rec.FollowUp, err
}

// known is saved, with an error when there is no such Judge.
func (r *Records) known(judge string) (record, error) {
	rec, ok, err := r.saved(judge)
	if err == nil && !ok {
		err = errors.New(unknownJudge(judge))
	}
	return rec, err
}

// AllRead reports whether the Judge has read every part of its assignment.
func (r *Records) AllRead(judge tickets.Address) (bool, error) {
	rec, _, err := r.saved(judge.String())
	return rec.allRead(), err
}

// Ready records that the Judge's gx tools are up.
func (r *Records) Ready(req wirejudges.ReadyRequest) (wirejudges.Ready, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var none wirejudges.Ready
	rec, ok, err := r.load(req.Judge)
	if err != nil {
		return none, err
	}
	if !ok {
		return none.Refuse(wirejudges.ReasonUnknownJudge, unknownJudge(req.Judge)), nil
	}
	rec.Ready = true
	return none, r.save(rec)
}

// IsReady reports whether the Judge's gx tools have said they are up.
func (r *Records) IsReady(judge tickets.Address) (bool, error) {
	rec, _, err := r.saved(judge.String())
	return rec.Ready, err
}

// ClearSession forgets what an earlier session did, its Ready and the parts it
// read, ahead of a new one. The assignment itself stays.
func (r *Records) ClearSession(judge tickets.Address) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok, err := r.load(judge.String())
	if err != nil || !ok {
		return err
	}
	rec.Ready = false
	clear(rec.Read)
	return r.save(rec)
}

// saveCheckout saves path on judge's record and returns its follow-up.
func (r *Records) saveCheckout(judge, path string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok, err := r.load(judge)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New(unknownJudge(judge))
	}
	rec.Checkout = path
	return rec.FollowUp, r.save(rec)
}

// settle marks judge's record as Settled.
func (r *Records) settle(judge string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok, err := r.load(judge)
	if err != nil || !ok {
		return err
	}
	rec.Settled = true
	return r.save(rec)
}

// CodexHome is the judge's own Codex home, the same on every launch.
func (r *Records) CodexHome(judge tickets.Address) string {
	return filepath.Join(r.stateDir, "judges", url.QueryEscape(judge.String())+".codex")
}

// PrepareCodexHome makes the judge's Codex home with the login of the person's
// Codex home, and saves it on the judge's record. The login files are symlinks:
// a token refresh through a copy logs the person out.
func (r *Records) PrepareCodexHome(judge tickets.Address, personHome string) (string, error) {
	login := filepath.Join(personHome, "auth.json")
	if _, err := os.Stat(login); errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("a Codex judge needs the login file %s: a keyring login is not visible in a judge's home", login)
	} else if err != nil {
		return "", err
	}
	home := r.CodexHome(judge)
	if err := os.MkdirAll(home, 0o700); err != nil {
		return "", err
	}
	// auth.lock may not exist yet; Codex then creates it through the link.
	for _, name := range []string{"auth.json", "auth.lock"} {
		link := filepath.Join(home, name)
		if err := os.Remove(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if err := os.Symlink(filepath.Join(personHome, name), link); err != nil {
			return "", err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok, err := r.load(judge.String())
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New(unknownJudge(judge.String()))
	}
	rec.CodexHome = home
	return home, r.save(rec)
}

// SavedCodexHome is the Codex home addr's judge record holds, "" without a
// record or a home.
func (r *Records) SavedCodexHome(addr tickets.Address) (string, error) {
	rec, _, err := r.saved(addr.String())
	return rec.CodexHome, err
}

// followUpNow is the address of judge's follow-up, where it moved to if it
// moved. Empty when the judge has no record.
func (r *Records) followUpNow(judge string) string {
	rec, ok, err := r.saved(judge)
	if err != nil || !ok {
		return ""
	}
	return cmp.Or(rec.MovedTo, rec.FollowUp)
}

// saved loads the Judge's record without building its assignment.
func (r *Records) saved(judge string) (record, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.load(judge)
}

// first is the record of the first of addresses that has one.
func (r *Records) first(addresses []string) (record, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, a := range addresses {
		if rec, ok, err := r.load(a); err != nil || ok {
			return rec, ok, err
		}
	}
	return record{}, false, nil
}

// takeOverFields is all of a record the take-over pass reads. The cache keeps
// these and not the record, whose listed and parts fields are large.
type takeOverFields struct {
	FollowUp string
	Settled  bool
	outcome
	exists bool
	err    error
}

// takeOver is judge's take-over fields. An unchanged record costs one stat.
func (r *Records) takeOver(judge string) takeOverFields {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.takeOvers.Get(r.path(judge), func() takeOverFields {
		rec, ok, err := r.load(judge)
		return takeOverFields{FollowUp: rec.FollowUp, Settled: rec.Settled, outcome: rec.outcome, exists: ok, err: err}
	})
}

func (r *Records) path(judge string) string {
	return filepath.Join(r.stateDir, "judges", url.QueryEscape(judge)+".json")
}

// load reads the Judge's record. The caller holds mu.
func (r *Records) load(judge string) (record, bool, error) {
	var rec record
	data, err := os.ReadFile(r.path(judge))
	if errors.Is(err, fs.ErrNotExist) {
		return rec, false, nil
	}
	if err != nil {
		return rec, false, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return rec, false, fmt.Errorf("judge record %s: %w", r.path(judge), err)
	}
	return rec, true, nil
}

// save writes rec to its file. The caller holds mu.
func (r *Records) save(rec record) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	path := r.path(rec.Judge)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return fsutil.WriteFilePrivateAtomic(path, data)
}
