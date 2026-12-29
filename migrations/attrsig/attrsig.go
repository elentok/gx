// Package attrsig signs what the attribution and the Slice steps read from the
// ticket stores, so a collection can keep them until an input changes.
package attrsig

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// SessionMeta is the part of a session's meta.json the attribution reads. Every
// field is signed.
type SessionMeta struct {
	ID             string `json:"id"`
	ConversationID string `json:"conversation_id"`
	Harness        string `json:"harness"`
	Project        string `json:"project"`
	Ticket         string `json:"ticket"`
	Design         bool   `json:"design"`
	Flow           string `json:"flow"`
}

// Signer signs the values read, not file stats: a ticket note or a meta field
// nobody reads leaves the signature alone. A file is parsed again only when its
// size or mtime changed. The zero value works.
type Signer struct {
	seen, next map[string]parsed
}

type parsed struct {
	size  int64
	mtime time.Time
	value string
}

// Sign covers the projects at roots, the session metas and the conversation
// records. A new read of the attribution or the Slice steps must be added here,
// or it serves stale evidence.
func (s *Signer) Sign(dirs config.Dirs, roots []string) string {
	h := fnv.New64a()
	add := func(v string) { _, _ = io.WriteString(h, v+"\x00") }
	s.next = map[string]parsed{}
	for _, root := range roots {
		add(root)
		s.signProject(add, root)
	}
	if data, err := dirs.DataDir(); err != nil {
		add(err.Error())
	} else {
		sessions := filepath.Join(data, "sessions")
		entries, _ := os.ReadDir(sessions)
		for _, e := range entries {
			s.signFile(add, filepath.Join(sessions, e.Name(), "meta.json"), readMeta)
		}
	}
	if dir, err := conversations.DirIn(dirs); err != nil {
		add(err.Error())
	} else {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".json") {
				s.signFile(add, filepath.Join(dir, e.Name()), readRecord)
			}
		}
	}
	s.seen, s.next = s.next, nil
	return strconv.FormatUint(h.Sum64(), 16)
}

// signProject covers project.json, each epic's ticket.md and each ticket file.
func (s *Signer) signProject(add func(string), root string) {
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir():
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
		case path == filepath.Join(root, config.ProjectFileName):
			s.signFile(add, path, readWhole)
		case d.Name() == "ticket.md":
			s.signFile(add, path, readEpic)
		case strings.HasSuffix(path, ".md") && filepath.Base(filepath.Dir(path)) == "issues":
			s.signFile(add, path, readTicket)
		}
		return nil
	})
}

// signFile adds path and what read takes from it. A file that cannot be read is
// left out, and tried again next time.
func (s *Signer) signFile(add func(string), path string, read func(path string) (string, error)) {
	fi, err := os.Stat(path)
	if err != nil {
		return
	}
	p, ok := s.seen[path]
	if !ok || p.size != fi.Size() || !p.mtime.Equal(fi.ModTime()) {
		value, err := read(path)
		if err != nil {
			if _, unread := errors.AsType[*fs.PathError](err); unread {
				add(path + "!unread")
				return
			}
			// A broken file is a value too: the reader fails on it until it is fixed.
			value = "!" + err.Error()
		}
		p = parsed{fi.Size(), fi.ModTime(), value}
	}
	s.next[path] = p
	add(path)
	add(p.value)
}

func readWhole(path string) (string, error) {
	data, err := os.ReadFile(path)
	return string(data), err
}

func readEpic(path string) (string, error) {
	epic, err := tickets.ReadEpicTicketMD(filepath.Dir(path))
	return fmt.Sprint(epic.IsMap), err
}

func readTicket(path string) (string, error) {
	t, err := schema.ParseTicket(path)
	if err != nil {
		return "", err
	}
	parent := ""
	if t.Parent != nil {
		parent = fmt.Sprint(*t.Parent)
	}
	return fmt.Sprintf("%v %q %q %q %q", t.ID, t.Unique, t.Type, parent, t.SessionIDs), nil
}

func readMeta(path string) (string, error) {
	var m SessionMeta
	err := readJSON(path, &m)
	return fmt.Sprintf("%#v", m), err
}

func readRecord(path string) (string, error) {
	var r conversations.Record
	err := readJSON(path, &r)
	return fmt.Sprintf("%q %v %q %q %v", r.ID, r.IsSession(), r.Ticket, r.Harness, r.Design), err
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
