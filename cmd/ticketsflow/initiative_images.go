package ticketsflow

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/schema"
)

const initialPromptHeading = "Initial prompt"

// addInitiativeImages gives the new map at epicPath its own copy of every image
// of its Initiative and lists them in its initial prompt. The initiative is
// read from the stored epic because the body's frontmatter can set it too.
func addInitiativeImages(projectDir, epicPath string) error {
	initiative := tickets.LoadEpicTicketMD(epicPath).Initiative
	if initiative == "" {
		return nil
	}
	srcDir := filepath.Join(projectDir, initiative, "images")
	entries, err := os.ReadDir(srcDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var srcs []string
	for _, e := range entries {
		if e.Type().IsRegular() {
			srcs = append(srcs, filepath.Join(srcDir, e.Name()))
		}
	}
	if len(srcs) == 0 {
		return nil
	}
	dest := filepath.Join(epicPath, "images")
	if err := fsutil.CopyFiles(srcs, dest); err != nil {
		return err
	}
	list := epicwrite.ImagesList(srcs, dest)
	return epicwrite.EditEpicBody(filepath.Join(epicPath, "ticket.md"), func(body string) (string, error) {
		if schema.HasSection(body, initialPromptHeading) {
			return schema.AppendToSection(body, initialPromptHeading, list), nil
		}
		return schema.SetSection(body, initialPromptHeading, list), nil
	})
}
