// Package splitdesign defines the scenario of one Design too big for one Slice.
// It is a sub-package of spec because spec is at its sizeguard limit.
package splitdesign

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

const project = limitseed.Project

// design is the scenario's Design.
const design = "big"

// folder holds the plans and the script, under the fixture root.
const folder = "split-design/"

//go:embed hand-in.sh
var handIn string

//go:embed spec.md
var designSpec string

// Scenario is the Design `big` at Create tickets, with its spec on the design
// branch and its design worktree made. Next to the repo it ships a plan of two
// Slices, a small plan with none, and the script that hands drafted bodies in.
// It seeds no draft and no Slice epic or branch.
func Scenario() spec.Scenario {
	address := project + ":" + design
	return spec.Scenario{
		Epics:       []spec.Epic{{Project: project, Name: design}},
		DesignSteps: map[string]string{address: string(tickets.StepCreateTickets)},
		Files: map[string]string{
			folder + "big-plan.yaml":   bigPlan(),
			folder + "small-plan.yaml": smallPlan(),
			folder + "hand-in.sh":      handIn,
		},
		GitSetup: commitSpec,
		PostStart: func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
			if out, err := env.Gx(env.Repo, "designs", "worktree", address, "--json"); err != nil {
				return nil, fmt.Errorf("designs worktree: %w\n%s", err, out)
			}
			return nil, nil
		},
	}
}

// commitSpec commits the spec on the design branch only.
func commitSpec(git spec.Git, repo string) error {
	path := filepath.Join(repo, ticketspec.SpecPath(design))
	branch := tickets.DesignBranch(tickets.Epic{Name: design})
	if err := git(repo, "checkout", "-b", branch); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(designSpec), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-m", "Add the big spec"}, {"checkout", "main"}} {
		if err := git(repo, args...); err != nil {
			return err
		}
	}
	return nil
}

// bigPlan is over the split limit as a whole, and neither of its Slices is.
func bigPlan() string {
	const perSlice, perWriter = 15, 3
	var list strings.Builder
	list.WriteString("tickets:\n")
	var slugs []string
	for i := range 2 * perSlice {
		slug := fmt.Sprintf("big-%02d", i+1)
		slugs = append(slugs, slug)
		planTicket(&list, slug, i+1)
		fmt.Fprintf(&list, "    writer: %d\n", i/perWriter+1)
	}
	list.WriteString("slices:\n")
	slice := func(title, delivers, stories string, tickets []string) {
		fmt.Fprintf(&list, "  - title: %s\n    delivers: %s\n    stories: [%s]\n    tickets: [%s]\n",
			title, delivers, stories, strings.Join(tickets, ", "))
	}
	slice("Read the list", "The Person reads and searches the list.", `"1", "2"`, slugs[:perSlice])
	slice("Change the list", "The Person adds and removes items.", `"3", "4"`, slugs[perSlice:])
	return list.String()
}

// smallPlan has no Slice and no writer: the main session writes all of it.
func smallPlan() string {
	var list strings.Builder
	list.WriteString("tickets:\n")
	for i := range 3 {
		planTicket(&list, fmt.Sprintf("small-%02d", i+1), i+1)
	}
	return list.String()
}

// planTicket names no symbol, test file or area: the demo repo has no code.
func planTicket(w *strings.Builder, slug string, number int) {
	fmt.Fprintf(w, "  - slug: %s\n    title: Build part %d of the list\n    type: implement\n    window: 20000\n", slug, number)
}
