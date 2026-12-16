// Package renderdata keeps what `gx tickets draft` rendered each body from, so
// that a hand-in renders the body again with the same facts.
package renderdata

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/tickets/ticketspec"
)

// Data is the plan facts of one draft run.
type Data struct {
	Scenario string
	Tickets  []ticketspec.DraftTicket
}

// Ticket is the saved ticket of slug.
func (r Data) Ticket(slug string) (ticketspec.DraftTicket, bool) {
	for _, t := range r.Tickets {
		if t.Slug == slug {
			return t, true
		}
	}
	return ticketspec.DraftTicket{}, false
}

func path(manifestPath string) string {
	return strings.TrimSuffix(manifestPath, filepath.Ext(manifestPath)) + ".render.json"
}

// Write saves data beside the manifest.
func Write(manifestPath string, data Data) error {
	out, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return os.WriteFile(path(manifestPath), out, 0o644)
}

// Read reads what Write saved.
func Read(manifestPath string) (Data, error) {
	var data Data
	in, err := os.ReadFile(path(manifestPath))
	if err != nil {
		return data, err
	}
	return data, json.Unmarshal(in, &data)
}
