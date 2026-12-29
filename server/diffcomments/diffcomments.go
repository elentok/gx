// Package diffcomments stores the Person's Comments on a Diff page, one JSON
// file per project. It is add-only: nothing edits, deletes or clears a
// Comment. It knows nothing of HTTP or events.
package diffcomments

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/elentok/gx/fsutil"
)

const (
	dirName = "diff-comments"

	MaxQuotedLines = 200
	MaxQuotedRunes = 100_000
	MaxTextRunes   = 10_000
)

// Refusals. The routes map each to a 4xx answer with its own message.
var (
	ErrBlank         = errors.New("The comment is empty.")
	ErrTooManyLines  = errors.New("Too many quoted lines (200 at most).")
	ErrQuotedTooLong = errors.New("The quoted lines are too long (100,000 characters at most).")
	ErrTextTooLong   = errors.New("The comment text is too long (10,000 characters at most).")
)

// Comment is one note on a range of lines. Quoted holds the lines as given,
// without line numbers.
type Comment struct {
	ID        string    `json:"id"`
	Target    string    `json:"target"`
	Path      string    `json:"path"`
	Side      string    `json:"side"` // "old" or "new"
	StartLine int       `json:"startLine"`
	EndLine   int       `json:"endLine"`
	Quoted    []string  `json:"quoted"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"createdAt"`
	Commit    string    `json:"commit,omitempty"`
	Ticket    string    `json:"ticket,omitempty"`
}

// Target keys always hold the project and never a resolved SHA.

// EpicKey is the key of a page that shows an epic address.
func EpicKey(project, epic string) string { return key(project, "epic", epic) }

// ChatKey is the key of a chat's Diff page.
func ChatKey(project, id string) string { return key(project, "chat", id) }

// DesignKey is the key of a Design's Diff page.
func DesignKey(project, slug string) string { return key(project, "design", slug) }

// TicketKey is the key of a ticket's Diff page.
func TicketKey(project, address string) string { return key(project, "ticket", address) }

// RefsKey is the key of a page that shows two refs as typed.
func RefsKey(project, base, head string) string {
	return key(project, "refs", base+".."+head)
}

func key(project, kind, rest string) string { return project + "\x00" + kind + ":" + rest }

type target struct {
	Label    string    `json:"label"`
	Comments []Comment `json:"comments"`
}

type projectFile struct {
	Targets map[string]*target `json:"targets"`
}

// Store keeps every project's Comments under dir/diff-comments.
type Store struct {
	// mu covers read, change and save, so concurrent adds all stick.
	mu       sync.Mutex
	dir      string
	projects map[string]*projectFile
}

// Open returns a store rooted in the server state dir.
func Open(stateDir string) *Store {
	return &Store{dir: filepath.Join(stateDir, dirName), projects: map[string]*projectFile{}}
}

func (s *Store) path(project string) string {
	return filepath.Join(s.dir, url.PathEscape(project)+".json")
}

// load returns the project's file, reading it on first use. Caller holds mu.
func (s *Store) load(project string) (*projectFile, error) {
	if pf, ok := s.projects[project]; ok {
		return pf, nil
	}
	pf := &projectFile{Targets: map[string]*target{}}
	data, err := os.ReadFile(s.path(project))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(data, pf); err != nil {
			return nil, fmt.Errorf("parse %s: %w", s.path(project), err)
		}
		if pf.Targets == nil {
			pf.Targets = map[string]*target{}
		}
	}
	s.projects[project] = pf
	return pf, nil
}

func validate(c Comment) error {
	if strings.TrimSpace(c.Text) == "" {
		return ErrBlank
	}
	if len(c.Quoted) > MaxQuotedLines {
		return ErrTooManyLines
	}
	quoted := 0
	for _, l := range c.Quoted {
		quoted += utf8.RuneCountInString(l)
	}
	if quoted > MaxQuotedRunes {
		return ErrQuotedTooLong
	}
	if utf8.RuneCountInString(c.Text) > MaxTextRunes {
		return ErrTextTooLong
	}
	return nil
}

func newID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// Add stores c under its Target key in project, sets its id and time, and
// rewrites the target's label. A refusal or failed save changes nothing.
func (s *Store) Add(project, label string, c Comment) (Comment, error) {
	if err := validate(c); err != nil {
		return Comment{}, err
	}
	id, err := newID()
	if err != nil {
		return Comment{}, err
	}
	c.ID = id
	c.CreatedAt = time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()
	pf, err := s.load(project)
	if err != nil {
		return Comment{}, err
	}
	next := &projectFile{Targets: make(map[string]*target, len(pf.Targets)+1)}
	maps.Copy(next.Targets, pf.Targets)
	old := pf.Targets[c.Target]
	t := &target{Label: label}
	if old != nil {
		t.Comments = slices.Clone(old.Comments)
	}
	t.Comments = append(t.Comments, c)
	next.Targets[c.Target] = t

	if err := s.commit(project, next); err != nil {
		return Comment{}, err
	}
	return c, nil
}

// commit saves next and only then makes it current. Caller holds mu.
func (s *Store) commit(project string, next *projectFile) error {
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	if err := fsutil.WriteFilePrivateAtomic(s.path(project), data); err != nil {
		return err
	}
	s.projects[project] = next
	return nil
}

// List returns the target's Comments in the order they were added.
func (s *Store) List(project, targetKey string) ([]Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pf, err := s.load(project)
	if err != nil {
		return nil, err
	}
	t := pf.Targets[targetKey]
	if t == nil {
		return []Comment{}, nil
	}
	return slices.Clone(t.Comments), nil
}

// Target is List and Label under one lock, so the two cannot disagree.
func (s *Store) Target(project, targetKey string) (comments []Comment, label string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pf, err := s.load(project)
	if err != nil {
		return nil, "", err
	}
	t := pf.Targets[targetKey]
	if t == nil {
		return []Comment{}, "", nil
	}
	return slices.Clone(t.Comments), t.Label, nil
}

// Rekey moves the epic, ticket and design targets of the epic address `from`
// to `to` in one atomic write: a key moves when its address is `from` or a
// ticket address under it, and its label and Comments' Target follow. Other
// epics' keys stay put.
func (s *Store) Rekey(project, from, to string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pf, err := s.load(project)
	if err != nil {
		return err
	}
	next := &projectFile{Targets: make(map[string]*target, len(pf.Targets))}
	moved := false
	for k, t := range pf.Targets {
		nk, ok := rekeyed(project, k, from, to)
		if !ok {
			next.Targets[k] = t
			continue
		}
		moved = true
		nt := &target{Label: strings.Replace(t.Label, from, to, 1), Comments: slices.Clone(t.Comments)}
		for i := range nt.Comments {
			nt.Comments[i].Target = nk
		}
		next.Targets[nk] = nt
	}
	if !moved {
		return nil
	}
	return s.commit(project, next)
}

// rekeyed returns the key k moved from epic address `from` to `to`. A design
// key carries the bare Design name (the part after "project:"), as the Diff
// page saves it, so it is matched and written bare.
func rekeyed(project, k, from, to string) (string, bool) {
	bare := func(addr string) string { return strings.TrimPrefix(addr, project+":") }
	for _, kind := range []string{"epic", "ticket", "design"} {
		f, t := from, to
		if kind == "design" {
			f, t = bare(from), bare(to)
		}
		rest, ok := strings.CutPrefix(k, key(project, kind, ""))
		if ok && (rest == f || strings.HasPrefix(rest, f+"/")) {
			return key(project, kind, t+strings.TrimPrefix(rest, f)), true
		}
	}
	return "", false
}

// Label returns the label saved with the target's latest Add, or "".
func (s *Store) Label(project, targetKey string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pf, err := s.load(project)
	if err != nil {
		return "", err
	}
	if t := pf.Targets[targetKey]; t != nil {
		return t.Label, nil
	}
	return "", nil
}
