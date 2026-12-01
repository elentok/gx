// Package ticketsplan holds `gx tickets check-plan` and `gx tickets claims`:
// the mechanical report on a Design's stored ticket plan, and the bookkeeping of
// its claim list. The checks themselves are in tickets/ticketspec.
package ticketsplan

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Deps is what the plan verbs need on top of the shared env.
type Deps struct {
	cmdbase.Env
	// CommandTree builds the gx command tree that command claims are checked
	// against. Root supplies it lazily.
	CommandTree func() *cobra.Command
}

// Commands returns `gx tickets check-plan` and `gx tickets claims`.
func Commands(d Deps) []*cobra.Command {
	return []*cobra.Command{newCheckPlanCmd(d), newClaimsCmd(d)}
}

// target is a Design's stored plan and where its reports go.
type target struct {
	co                  claimlint.Checkout
	projectDir, project string
	// design is the name of the Design's map epic.
	design string
	// planRel and specRel are relative to the checkout.
	planRel, specRel string
}

func (t target) plan() string    { return filepath.Join(t.co.Root, t.planRel) }
func (t target) mapDir() string  { return filepath.Join(t.projectDir, t.design) }
func (t target) mapFile() string { return filepath.Join(t.mapDir(), "ticket.md") }

// report is the path of a report file in the map's drafts folder.
func (t target) report(name string) string {
	return filepath.Join(t.mapDir(), ticketspec.DraftsDir, name)
}

// resolve places the plan of the Design that epicArg names, by its map or by
// its -impl epic.
func (d Deps) resolve(epicArg string) (target, error) {
	cwd, err := d.Getwd()
	if err != nil {
		return target{}, err
	}
	projectDir, project, name, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, epicArg)
	if err != nil {
		return target{}, err
	}
	base := strings.TrimSuffix(name, tickets.ImplEpicSuffix)
	if !tickets.LoadEpic(projectDir, base).IsMap {
		return target{}, fmt.Errorf("%s:%s is not a Design: it has no map", project, base)
	}
	co, err := claimlint.CheckoutAt(cwd)
	if err != nil {
		return target{}, err
	}
	specs := filepath.Join("docs", "specs")
	return target{
		co: co, projectDir: projectDir, project: project, design: base,
		planRel: filepath.ToSlash(filepath.Join(specs, base+".tickets.yaml")),
		specRel: filepath.ToSlash(filepath.Join(specs, base+".md")),
	}, nil
}

// readPlan reads the stored plan without judging its content.
func (t target) readPlan() (ticketspec.DraftPlan, []byte, error) {
	data, err := os.ReadFile(t.plan())
	if err != nil {
		return ticketspec.DraftPlan{}, nil, fmt.Errorf("no ticket plan (%s): %w", t.planRel, err)
	}
	plan, err := ticketspec.DecodeDraftPlan(data)
	return plan, data, err
}
