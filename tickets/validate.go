package tickets

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/tickets/schema"
)

func isVCSNone(projectDir string) bool {
	pf, err := config.ReadProjectFile(projectDir)
	return err == nil && pf.VCS != nil && *pf.VCS == config.VCSNone
}

// ValidateProject loads every epic under projectDir and reports each ticket's
// problems at once: its own frontmatter (every ticket, so archived history is
// still well-formed) plus the cross-ticket checks — parent edge, blocked_by
// refs and wait cycles — each epic's own blocked_by, and the mock files its
// "## Mock check" names. Done and cancelled tickets get the frontmatter check
// only: their blockers and mocks may legitimately be gone.
func ValidateProject(projectDir string) error {
	epics, err := Load(projectDir)
	if err != nil {
		return err
	}
	archived, err := ArchivedEpicNames(projectDir)
	if err != nil {
		return err
	}
	graph := newProjectGraph(ProjectName(projectDir), epics, archived)
	vcsNone := isVCSNone(projectDir)
	var errs []error
	for _, epic := range epics {
		if !epic.HasTicketMD {
			errs = append(errs, fmt.Errorf("%s: epic directory has no ticket.md (run `gx tickets migrate`)", epic.Path))
		}
		for _, msg := range epic.FrontmatterErrs {
			errs = append(errs, fmt.Errorf("%s: %s", filepath.Join(epic.Path, "ticket.md"), msg))
		}
		for _, err := range graph.epicBlockedByErrors(epic) {
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Join(epic.Path, "ticket.md"), err))
		}
		for _, t := range epic.Tickets {
			if _, err := schema.ParseTicket(t.Path); err != nil {
				errs = append(errs, err)
				continue
			}
			if t.IsTerminal() {
				continue
			}
			if vcsNone && t.Base != "" {
				errs = append(errs, fmt.Errorf("%s: base: not allowed in a vcs: none project (there is no branch to base)", t.Path))
			}
			if t.GraphErr != "" {
				errs = append(errs, fmt.Errorf("%s: %s", t.Path, t.GraphErr))
			}
			for _, err := range append(graph.checkBlockedBy(epic.Name, t), graph.cycleErrors(epic.Name, t)...) {
				errs = append(errs, fmt.Errorf("%s: %w", t.Path, err))
			}
			for _, miss := range MockCheckMisses(projectDir, epic.Name, t.Body) {
				errs = append(errs, fmt.Errorf("%s: %s", t.Path, miss))
			}
		}
	}
	return errors.Join(errs...)
}
