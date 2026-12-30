package ticketsflow

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/schema"
)

const initialPromptHeading = "Initial prompt"

// addInitiativeInputs gives the new map at epicPath its own copy of every image
// and file of its Initiative and lists them in its initial prompt. The
// initiative is read from the stored epic because the body's frontmatter can set
// it too.
func addInitiativeInputs(projectDir, epicPath string) error {
	initiative := tickets.LoadEpicTicketMD(epicPath).Initiative
	if initiative == "" {
		return nil
	}
	initiativeDir := filepath.Join(projectDir, initiative)
	images, err := copyInitiativeImages(initiativeDir, epicPath)
	if err != nil {
		return err
	}
	files, err := copyInitiativeFiles(projectDir, initiativeDir, epicPath)
	if err != nil {
		return err
	}
	list := strings.TrimPrefix(images+"\n\n"+files, "\n\n")
	list = strings.TrimSuffix(list, "\n\n")
	if list == "" {
		return nil
	}
	return epicwrite.EditEpicBody(filepath.Join(epicPath, "ticket.md"), func(body string) (string, error) {
		if schema.HasSection(body, initialPromptHeading) {
			return schema.AppendToSection(body, initialPromptHeading, list), nil
		}
		return schema.SetSection(body, initialPromptHeading, list), nil
	})
}

// copyInitiativeImages returns the "Images:" block of what it copied, or "".
func copyInitiativeImages(initiativeDir, epicPath string) (string, error) {
	srcDir := filepath.Join(initiativeDir, "images")
	entries, err := os.ReadDir(srcDir)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var srcs []string
	for _, e := range entries {
		if e.Type().IsRegular() {
			srcs = append(srcs, filepath.Join(srcDir, e.Name()))
		}
	}
	if len(srcs) == 0 {
		return "", nil
	}
	dest := filepath.Join(epicPath, "images")
	if err := fsutil.CopyFiles(srcs, dest); err != nil {
		return "", err
	}
	return epicwrite.ImagesList(srcs, dest), nil
}

// copyInitiativeFiles returns the "Files:" block of what it copied, or "".
func copyInitiativeFiles(projectDir, initiativeDir, epicPath string) (string, error) {
	files, err := epicwrite.ListAttachedFiles(initiativeDir)
	if err != nil || len(files) == 0 {
		return "", err
	}
	// A project folder is a direct child of the ticket store.
	if err := epicwrite.IgnoreAttachedFiles(filepath.Dir(projectDir)); err != nil {
		return "", err
	}
	if err := epicwrite.CopyAttachedFiles(files, epicPath); err != nil {
		return "", err
	}
	return epicwrite.FilesList(files, epicPath), nil
}
