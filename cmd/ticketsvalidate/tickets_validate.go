package ticketsvalidate

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketspec"
)

// runTicketsValidate parses path via schema.ParseTicket and reports whether
// it's well-formed. A parse/validation failure is returned as an error (for
// a non-zero exit code via cobra's RunE); success prints a confirmation to w.
//
// A ticket in the tracker's <project>/<epic>/issues/ layout is validated
// against its whole project, so an error in a sibling ticket or epic fails it
// too; an ad-hoc file is validated on its own frontmatter alone. Unless
// allowFileOverlap, the ticket must also not collide with another over a file
// (ticketspec.FileOverlaps).
func runTicketsValidate(path string, allowFileOverlap bool, w, stderr io.Writer) error {
	// An archived epic is read-only: nothing in it can be fixed, so no check runs.
	if label, ok := ticketref.ArchivedLabel(path); ok {
		fmt.Fprintf(w, "%s: in an archived epic, read-only, not validated\n", label)
		return nil
	}
	if ticketref.IsEpicTicketMD(path) {
		return runEpicValidate(path, w, stderr)
	}
	ticket, err := schema.ParseTicket(path)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := schema.ValidateFences(schema.ParseBody(string(raw))); err != nil {
		return fmt.Errorf("%s: %w", ticketref.TicketLabel(path), err)
	}
	if projectDir, ok := projectDirOfTicket(path); ok {
		if err := tickets.ValidateProject(projectDir); err != nil {
			return err
		}
		if err := printTicketWarnings(projectDir, path, stderr); err != nil {
			return err
		}
		if !allowFileOverlap {
			if err := checkTicketFileOverlap(path); err != nil {
				return err
			}
		}
	}
	if err := validateTicketLog(path, ticket, stderr); err != nil {
		return err
	}
	fmt.Fprintf(w, "%s: valid ticket (id=%s, status=%s)\n", ticketref.TicketLabel(path), ticket.ID, ticket.Status)
	return nil
}

// checkTicketFileOverlap refuses the ticket at path when it collides with
// another of its epic. path is in the <epic>/issues/<file>.md layout.
func checkTicketFileOverlap(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	_, id, _, ok := tickets.ParseTicketFilename(filepath.Base(abs))
	if !ok {
		return nil
	}
	epic := tickets.LoadEpicAt(filepath.Dir(filepath.Dir(abs)))
	return errors.Join(ticketspec.FileOverlaps(epic, map[string]string{id: ""})...)
}

// runEpicValidate validates an epic's own ticket.md, which carries epic
// frontmatter (kind, design_step, ...) and not a work ticket's id and type.
// ValidateProject checks that file together with every ticket of the epic
// and the rest of the project, for map and loop epics alike.
func runEpicValidate(path string, w, stderr io.Writer) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	epicDir := filepath.Dir(abs)
	projectDir := filepath.Dir(epicDir)
	if err := tickets.ValidateProject(projectDir); err != nil {
		return err
	}
	if err := printProjectWarnings(projectDir, stderr); err != nil {
		return err
	}
	fmt.Fprintf(w, "%s: valid epic\n", filepath.Base(epicDir))
	return nil
}

// validateTicketLog checks the ticket's log: a malformed middle line is an
// error (ReadLog skips a torn last line), a ticket paused for an answer must have an
// open latest question, and an over-long question summary only warns. This
// lives here rather than in schema.Validate, which stays free of log checks.
func validateTicketLog(path string, ticket schema.Ticket, stderr io.Writer) error {
	events, err := ticketlog.ReadLog(path)
	if err != nil {
		return err
	}
	if ticket.PausedAsking() && ticketlog.OpenQuestion(events) == nil {
		return fmt.Errorf("%s: ticket is paused for an answer but the log has no open question", ticketref.TicketLabel(path))
	}
	for _, ev := range events {
		if ev.Type != ticketlog.EventPauseQuestion {
			continue
		}
		if n := utf8.RuneCountInString(ev.Summary); n > ticketlog.MaxLogSummaryChars {
			fmt.Fprintf(stderr, "warning: %s: question %d summary is %d characters, max %d\n",
				ticketref.TicketLabel(path), ev.Seq, n, ticketlog.MaxLogSummaryChars)
		}
	}
	return nil
}

// runTicketsValidateAll validates every project in the ticket store, reporting
// the errors of all of them at once.
func runTicketsValidateAll(storePath string, w, stderr io.Writer) error {
	dirs, err := tickets.ProjectDirs(storePath)
	if err != nil {
		return err
	}
	var errs []error
	for _, dir := range dirs {
		if err := tickets.ValidateProject(dir); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := sharedFollowUpNumbers(dir); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := printProjectWarnings(dir, stderr); err != nil {
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	fmt.Fprintf(w, "%d projects valid\n", len(dirs))
	return nil
}

// printProjectWarnings writes projectDir's non-fatal findings to w.
func printProjectWarnings(projectDir string, w io.Writer) error {
	warnings, err := tickets.ProjectWarnings(projectDir)
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		fmt.Fprintf(w, "warning: %s\n", warning)
	}
	return nil
}

// printTicketWarnings writes only the findings for the ticket at path to w: an
// agent validating its own ticket shouldn't hear about the rest of the project
// (`validate --all` lists those).
func printTicketWarnings(projectDir, path string, w io.Writer) error {
	warnings, err := tickets.ProjectWarnings(projectDir)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		if filepath.Clean(warning.Path) == abs {
			fmt.Fprintf(w, "warning: %s\n", warning)
		}
	}
	return nil
}

// projectDirOfTicket is the project directory above path when it sits in the
// <project>/<epic>/issues/<file>.md layout.
func projectDirOfTicket(path string) (string, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	issuesDir := filepath.Dir(abs)
	if filepath.Base(issuesDir) != "issues" {
		return "", false
	}
	return filepath.Dir(filepath.Dir(issuesDir)), true
}
