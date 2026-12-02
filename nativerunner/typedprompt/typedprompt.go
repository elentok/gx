// Package typedprompt keeps the prompt gx last typed into a pty session, on
// disk in the session folder so it survives a server restart.
package typedprompt

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/elentok/gx/agentrunner/deliver"
)

// File is the record's name in the session folder.
const File = "typed-prompt.json"

type record struct {
	Text string `json:"text"`
	// PersonInputs is the holder's person input count just before gx typed.
	PersonInputs int `json:"person_inputs"`
}

// Save records that gx is about to type text.
func Save(dir, text string, personInputs int) error {
	data, err := json.Marshal(record{Text: text, PersonInputs: personInputs})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, File), data, 0o600)
}

// Unsent reports whether the input box on rows still holds the recorded text
// and no person input reached the session since: only then is an Enter safe.
// A missing or torn record reads as no.
func Unsent(dir string, rows []string, personInputs int) bool {
	data, err := os.ReadFile(filepath.Join(dir, File))
	if err != nil {
		return false
	}
	var r record
	if json.Unmarshal(data, &r) != nil {
		return false
	}
	return r.PersonInputs == personInputs && deliver.BoxHoldsText(rows, r.Text, 0)
}
