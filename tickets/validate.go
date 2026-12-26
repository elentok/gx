package tickets

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

func isVCSNone(projectDir string) bool {
	pf, err := config.ReadProjectFile(projectDir)
	return err == nil && pf.VCS != nil && *pf.VCS == config.VCSNone
}

// ticketError is one validation failure and the file (or epic directory) it is
// about, so a caller can select by path without reading the message.
type ticketError struct {
	Path string
	Err  error // the full message, path included
}

func (e ticketError) Error() string { return e.Err.Error() }

func (e ticketError) Unwrap() error { return e.Err }

// ValidateProject loads every epic under projectDir and reports each ticket's
// problems at once: its own frontmatter (every ticket, so archived history is
// still well-formed) plus the cross-ticket checks — parent edge, blocked_by
// refs and wait cycles — each epic's own blocked_by, and the mock files its
// "## Mock check" names. Done and cancelled tickets get the frontmatter check
// only: their blockers and mocks may legitimately be gone.
func ValidateProject(projectDir string) error {
	found, err := collectProjectErrors(projectDir)
	if err != nil {
		return err
	}
	errs := make([]error, len(found))
	for i, e := range found {
		errs[i] = e
	}
	return errors.Join(errs...)
}

// ValidateTickets is ValidateProject limited to the failures of the ticket
// files at paths. The whole project is still loaded, for the cross-ticket
// checks.
func ValidateTickets(projectDir string, paths []string) error {
	found, err := collectProjectErrors(projectDir)
	if err != nil {
		return err
	}
	wanted := map[string]bool{}
	for _, p := range paths {
		wanted[filepath.Clean(p)] = true
	}
	var errs []error
	for _, e := range found {
		if wanted[filepath.Clean(e.Path)] {
			errs = append(errs, e)
		}
	}
	return errors.Join(errs...)
}

// collectProjectErrors returns every failure ValidateProject reports. Its error
// result is for a project that could not be read at all.
func collectProjectErrors(projectDir string) ([]ticketError, error) {
	epics, err := Load(projectDir)
	if err != nil {
		return nil, err
	}
	archived, err := ArchivedEpicNames(projectDir)
	if err != nil {
		return nil, err
	}
	archivedEpics, err := LoadArchivedMeta(projectDir)
	if err != nil {
		return nil, err
	}
	slicesIx := SliceIndex(epics, archivedEpics)
	graph := newProjectGraph(ProjectName(projectDir), epics, archived)
	vcsNone := isVCSNone(projectDir)
	var found []ticketError
	// add records a failure of path; its message is "<path>: <format>".
	add := func(path, format string, args ...any) {
		err := fmt.Errorf("%s: "+format, append([]any{path}, args...)...)
		found = append(found, ticketError{Path: path, Err: err})
	}
	liveNames, initiatives := map[string]bool{}, map[string]bool{}
	for _, e := range epics {
		liveNames[e.Name], initiatives[e.Name] = true, e.IsInitiative
	}
	for _, e := range archivedEpics {
		initiatives[e.Name] = initiatives[e.Name] || e.IsInitiative
	}
	for _, p := range sliceslist.Validate(sliceDesigns(epics, archivedEpics), liveNames, archived, initiatives) {
		dir := ArchiveDir(projectDir)
		if !p.Archived {
			dir = projectDir
		}
		add(filepath.Join(dir, p.Design, "ticket.md"), "%s", p.Msg)
	}
	for _, epic := range epics {
		epicMD := filepath.Join(epic.Path, "ticket.md")
		if !epic.HasTicketMD {
			add(epic.Path, "epic directory has no ticket.md (run `gx tickets migrate`)")
		}
		for _, msg := range epic.FrontmatterErrs {
			add(epicMD, "%s", msg)
		}
		for _, err := range graph.epicBlockedByErrors(epic) {
			add(epicMD, "%w", err)
		}
		for _, t := range epic.Tickets {
			if _, err := schema.ParseTicket(t.Path); err != nil {
				// ParseTicket's message already names the file.
				found = append(found, ticketError{Path: t.Path, Err: err})
				continue
			}
			if t.IsTerminal() {
				continue
			}
			if vcsNone && t.Base != "" {
				add(t.Path, "base: not allowed in a vcs: none project (there is no branch to base)")
			}
			if t.GraphErr != "" {
				add(t.Path, "%s", t.GraphErr)
			}
			for _, err := range append(graph.checkBlockedBy(epic.Name, t), graph.cycleErrors(epic.Name, t)...) {
				add(t.Path, "%w", err)
			}
			mapName := epic.Name
			if claim, ok := slicesIx.DesignOf(epic.Name); ok {
				mapName = claim.Design
			}
			for _, miss := range mockmisses.Misses(projectDir, mapName, t.Body, mockmisses.AnyPart) {
				add(t.Path, "%s", miss)
			}
		}
	}
	return found, nil
}
