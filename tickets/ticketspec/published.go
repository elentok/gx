package ticketspec

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/fsutil"
)

// The states of a PublishedRow, in the order publish reaches them.
const (
	PublishedPlanned = "planned"
	PublishedDraft   = "draft"
	PublishedOpened  = "opened"
)

// PublishedRow records the ticket publish made from one manifest entry. Epic is
// "project:epic". CreatedAt identifies the ticket after a move or renumber.
type PublishedRow struct {
	Epic      string    `json:"epic"`
	Slug      string    `json:"slug"`
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	From      []string  `json:"from,omitempty"`
	// ClosedFrom are the follow-ups of From that publish is done with, so one a
	// Person reopens stays open.
	ClosedFrom []string `json:"closed_from,omitempty"`
	State      string   `json:"state"`
}

// PublishedEpic notes an epic publish set out to create. Done is set once the
// epic and its Design list entry exist.
type PublishedEpic struct {
	Epic string `json:"epic"`
	Done bool   `json:"done"`
}

// Address is the address publish gave the ticket.
func (r PublishedRow) Address() string { return r.Epic + "/" + r.ID }

// Published is the publish record of one manifest. Its writers hold LockProgress.
type Published struct {
	Epics   []PublishedEpic `json:"epics,omitempty"`
	Tickets []PublishedRow  `json:"tickets"`
}

// Epic returns the note of epic, or nil.
func (p *Published) Epic(epic string) *PublishedEpic {
	for i := range p.Epics {
		if p.Epics[i].Epic == epic {
			return &p.Epics[i]
		}
	}
	return nil
}

// SetEpic replaces the note of epic; nil drops it.
func (p *Published) SetEpic(epic string, note *PublishedEpic) {
	p.Epics = slices.DeleteFunc(p.Epics, func(e PublishedEpic) bool { return e.Epic == epic })
	if note != nil {
		p.Epics = append(p.Epics, *note)
	}
}

// Row returns the row of slug in the first of epics that has one, or nil.
func (p *Published) Row(slug string, epics ...string) *PublishedRow {
	for _, epic := range epics {
		for i := range p.Tickets {
			if p.Tickets[i].Epic == epic && p.Tickets[i].Slug == slug {
				return &p.Tickets[i]
			}
		}
	}
	return nil
}

// SliceCreated reports whether a run of this publish created the epic at
// epicPath, so that its name is the Design's own. A note alone is not enough: a
// run can stop before it creates the folder.
func (p *Published) SliceCreated(epic, epicPath string) bool {
	if note := p.Epic(epic); note != nil {
		if note.Done {
			return true
		}
		info, err := os.Stat(epicPath)
		return err == nil && info.IsDir()
	}
	return slices.ContainsFunc(p.Tickets, func(r PublishedRow) bool { return r.Epic == epic })
}

// Remove drops the row of slug in epic.
func (p *Published) Remove(epic, slug string) {
	p.Tickets = slices.DeleteFunc(p.Tickets, func(r PublishedRow) bool { return r.Epic == epic && r.Slug == slug })
}

// PublishedPath is the publish record of the manifest at path, beside it.
func PublishedPath(manifestPath string) string {
	return strings.TrimSuffix(manifestPath, filepath.Ext(manifestPath)) + ".published.json"
}

// ReadPublished reads a manifest's publish record. A missing file is empty.
func ReadPublished(manifestPath string) (Published, error) {
	var p Published
	data, err := os.ReadFile(PublishedPath(manifestPath))
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return p, fmt.Errorf("publish record %s: %w", PublishedPath(manifestPath), err)
	}
	return p, nil
}

// WritePublished replaces a manifest's publish record.
func WritePublished(manifestPath string, p Published) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(PublishedPath(manifestPath), append(data, '\n'))
}
