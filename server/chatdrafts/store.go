// Package chatdrafts keeps chat drafts: a brief and the launch settings of a
// chat that does not exist yet, one JSON file per draft in its own folder of
// the gx state dir.
package chatdrafts

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/wire/ops"
)

const (
	rootDir    = "chat-drafts"
	recordName = "draft.json"
)

// ErrNotFound: the draft id does not exist (or is not a well-formed id).
var ErrNotFound = errors.New("chat draft not found")

var idPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Store reads and writes drafts under <stateDir>/chat-drafts. Each draft lives
// in <id>/draft.json.
type Store struct {
	root string
	now  func() time.Time
	// locks maps a draft id to its *sync.Mutex.
	locks sync.Map
}

// New builds a Store rooted in stateDir.
func New(stateDir string) *Store {
	s := &Store{root: filepath.Join(stateDir, rootDir), now: time.Now}
	s.pruneStartedImages(startedImagesMaxAge)
	return s
}

func (s *Store) dir(id string) string    { return filepath.Join(s.root, id) }
func (s *Store) record(id string) string { return filepath.Join(s.dir(id), recordName) }

// File is the file a draft is stored in.
func (s *Store) File(id string) string { return s.record(id) }

func (s *Store) lock(id string) func() {
	m, _ := s.locks.LoadOrStore(id, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// NewID makes a draft id: 16 hex characters.
func NewID() (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

const (
	labelWords    = 5
	labelMaxRunes = 40
	labelFallback = "Untitled chat"
)

// Label is the one rule for a draft's display name: the name, else the first 5
// words of the brief cut at 40 characters, else "Untitled chat".
func Label(name, brief string) string {
	if name != "" {
		return name
	}
	words := strings.Fields(brief)
	if len(words) == 0 {
		return labelFallback
	}
	if len(words) > labelWords {
		words = words[:labelWords]
	}
	r := []rune(strings.Join(words, " "))
	return string(r[:min(len(r), labelMaxRunes)])
}

// Create stores d, whose ID came from NewID, at revision 1.
func (s *Store) Create(d *ops.ChatDraft) error {
	if !idPattern.MatchString(d.ID) {
		return fmt.Errorf("bad chat draft id %q", d.ID)
	}
	d.Revision = 1
	d.EditedAt = s.now().UTC()
	unlock := s.lock(d.ID)
	defer unlock()
	if err := s.write(d); err != nil {
		return err
	}
	d.Label = Label(d.Name, d.Brief)
	d.Files = imagestore.PromptFiles(s.dir(d.ID), d.Images)
	return nil
}

// Get reads a draft without changing its revision or edited-at.
func (s *Store) Get(id string) (*ops.ChatDraft, error) {
	if !idPattern.MatchString(id) {
		return nil, ErrNotFound
	}
	b, err := os.ReadFile(s.record(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var d ops.ChatDraft
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("chat draft %s: %w", id, err)
	}
	if d.Images == nil {
		d.Images = []string{}
	}
	d.Label = Label(d.Name, d.Brief)
	d.Files = imagestore.PromptFiles(s.dir(id), d.Images)
	return &d, nil
}

// Exists reports whether a readable draft has this id.
func (s *Store) Exists(id string) bool {
	_, err := s.Get(id)
	return err == nil
}

// List returns every draft, most recently edited first. An unreadable draft is skipped.
func (s *Store) List() ([]ops.ChatDraft, error) {
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, os.ErrNotExist) {
		return []ops.ChatDraft{}, nil
	}
	if err != nil {
		return nil, err
	}
	items := []ops.ChatDraft{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if d, err := s.Get(e.Name()); err == nil {
			items = append(items, *d)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].EditedAt.After(items[j].EditedAt) })
	return items, nil
}

// SaveChecked writes the brief and merges each settings field the request
// carries. The record's Dir and StartError are left to check,
// which sees the merged draft under the draft's lock and may fix up Dir;
// a non-nil result from it is the refusal and nothing is written. A stale
// revision or a missing draft is a refused result, not an error.
func (s *Store) SaveChecked(req ops.ChatDraftSaveRequest, check func(d *ops.ChatDraft, before ops.ChatDraft) *ops.ChatDraftResult) (ops.ChatDraftResult, error) {
	if !idPattern.MatchString(req.ID) {
		return ops.ChatDraftResult{Refused: true, Reason: ops.ReasonDraftGone}, nil
	}
	unlock := s.lock(req.ID)
	defer unlock()
	d, err := s.Get(req.ID)
	if errors.Is(err, ErrNotFound) {
		return ops.ChatDraftResult{Refused: true, Reason: ops.ReasonDraftGone}, nil
	}
	if err != nil {
		return ops.ChatDraftResult{}, err
	}
	if d.Revision != req.Revision {
		return ops.ChatDraftResult{Refused: true, Reason: ops.ReasonDraftRevisionConflict}, nil
	}
	refusal, err := s.applyEdit(d, req.Edit(), check)
	if err != nil {
		return ops.ChatDraftResult{}, err
	}
	if refusal != nil {
		return *refusal, nil
	}
	return ops.ChatDraftResult{Draft: d}, nil
}

// applyEdit merges e into d, runs check, bumps the revision and writes d. The
// caller holds the draft's lock. A refusal from check writes nothing.
func (s *Store) applyEdit(d *ops.ChatDraft, e ops.ChatDraftEdit, check func(d *ops.ChatDraft, before ops.ChatDraft) *ops.ChatDraftResult) (*ops.ChatDraftResult, error) {
	before := *d
	d.Brief = e.Brief
	for dst, src := range map[*string]*string{
		&d.Project: e.Project, &d.Name: e.Name, &d.Harness: e.Harness, &d.Model: e.Model,
		&d.Effort: e.Effort, &d.Folder: e.Folder, &d.Worktree: e.Worktree, &d.Dir: e.Dir,
	} {
		if src != nil {
			*dst = *src
		}
	}
	d.Name = strings.TrimSpace(d.Name)
	if check != nil {
		if refusal := check(d, before); refusal != nil {
			return refusal, nil
		}
	}
	d.Revision++
	d.EditedAt = s.now().UTC()
	if err := s.write(d); err != nil {
		return nil, err
	}
	d.Label = Label(d.Name, d.Brief)
	return nil, nil
}

// Pick restores a history entry onto draft id under the draft's lock. A stale
// revision or a missing draft returns the refusal reason and writes nothing.
// apply changes the draft and reports whether it did; only then does the draft
// get the next revision.
func (s *Store) Pick(id string, revision int, apply func(d *ops.ChatDraft) (changed bool, err error)) (*ops.ChatDraft, string, error) {
	if !idPattern.MatchString(id) {
		return nil, ops.ReasonDraftGone, nil
	}
	unlock := s.lock(id)
	defer unlock()
	d, err := s.Get(id)
	if errors.Is(err, ErrNotFound) {
		return nil, ops.ReasonDraftGone, nil
	}
	if err != nil {
		return nil, "", err
	}
	if d.Revision != revision {
		return nil, ops.ReasonDraftRevisionConflict, nil
	}
	changed, err := apply(d)
	if err != nil || !changed {
		return d, "", err
	}
	d.Revision++
	d.EditedAt = s.now().UTC()
	if err := s.write(d); err != nil {
		return nil, "", err
	}
	d.Label = Label(d.Name, d.Brief)
	// apply may have replaced the id list.
	d.Files = imagestore.PromptFiles(s.dir(id), d.Images)
	return d, "", nil
}

// Delete removes a draft's folder and reports whether a draft was there.
func (s *Store) Delete(id string) (bool, error) {
	if !idPattern.MatchString(id) {
		return false, nil
	}
	unlock := s.lock(id)
	defer unlock()
	return s.remove(id)
}

// remove is Delete for a caller that already holds the draft's lock.
func (s *Store) remove(id string) (bool, error) {
	if _, err := s.Get(id); errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return true, os.RemoveAll(s.dir(id))
}

// MemberKey is the one name of a chat draft's workspace membership. The
// prefix keeps it from parsing as a Design draft key (see drafts.ParseMemberKey).
func MemberKey(id string) string { return memberPrefix + id }

const memberPrefix = "chat-draft/"

// ParseMemberKey is MemberKey's inverse: the draft id of a member key, and
// false for any other key.
func ParseMemberKey(key string) (id string, ok bool) {
	id, ok = strings.CutPrefix(key, memberPrefix)
	return id, ok && id != ""
}

func (s *Store) write(d *ops.ChatDraft) error {
	rec := *d
	rec.Label, rec.Files = "", nil // computed on read, never stored
	b, err := json.MarshalIndent(&rec, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.record(d.ID), b)
}

// writeAtomic writes b to path through a temp file in the same folder, so a
// reader never sees a half-written record.
func writeAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
