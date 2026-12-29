package ticketsflow

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

type verifyPartsPlan struct {
	Scenario string            `yaml:"scenario"`
	Stories  []verifyPartStory `yaml:"stories"`
}

type verifyPartStory struct {
	ticketspec.PlanStory     `yaml:",inline"`
	ticketspec.VerifyRecheck `yaml:",inline"`
}

var fixCommitRE = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

type verifyPartDraft struct {
	Slug                  string   `yaml:"slug"`
	Type                  string   `yaml:"type"`
	ExpectedContextWindow int      `yaml:"expected_context_window"`
	BlockedBy             []string `yaml:"blocked_by,omitempty"`
	Body                  string   `yaml:"body"`
}

func newTicketsVerifyPartsCmd(d Deps) *cobra.Command {
	var planPath, selectionPath, outDir string
	var round int
	var capStop bool
	c := &cobra.Command{
		Use:   "verify-parts <project:epic> (--selection <selection.yaml> | --plan <plan.yaml>) --round <number> [--cap-stop]",
		Short: "print verify part drafts for a fix round or cap-stop leftovers",
		Long: `Pass --selection with a YAML stories list. Give each entry a story number
in its story field. gx takes the scenario, counts, groups, and mock states
from the Slice's retained round-one plan. --plan accepts a full plan with
those fields supplied directly, including for a lone epic. gx uses the first
spec that exists: (1) docs/specs in the cwd for the Design (or the epic when it
has no Design); (2) spec.md in the Design's tracker directory, for a Slice;
(3) spec.md in the epic's tracker directory; (4) the same docs/specs file in
any other worktree of the repository. The selected stories need structured
Verification entries.

For a fix round, add finding and exactly one of fix_ticket or fix_commit to each
story and give the next round number. A fix_ticket can be a local ID or an
address in the same epic. A fix_commit is a 7 to 40 character hex sha of an
inline fix: it adds nothing to blocked_by. A story may set scenarios, a list of
fixture scenario names; without it the plan's scenario applies.
For a cap stop, omit these fields, pass --cap-stop, and give the current round.

The output is a YAML list. For each draft, use its slug, type, expected_context_window,
and blocked_by with gx tickets add. Give the collect or lone ticket as --parent
and pass the draft's body to --body.

With --out-dir <dir>, gx creates the directory and writes one body-only file
per draft (<slug>.md) plus index.yaml (slug, type, expected_context_window,
blocked_by, body_file). Stdout then has one line per part: slug, type,
expected_context_window, blocked_by (comma list, or - for none) and the body
file path. Pass that file to --body. It refuses, writing nothing, when a file
of the same name already exists in the directory. A write error removes the
files that run wrote.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if (planPath == "") == (selectionPath == "") {
				return errors.New("verify-parts needs exactly one of --selection or --plan")
			}
			if round < 1 || (!capStop && round == 1) {
				return errors.New("verify-parts needs a positive --round (at least 2 for fix rounds)")
			}
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			return runVerifyParts(d, cwd, args[0], planPath, selectionPath, outDir, round, capStop, c.OutOrStdout())
		},
	}
	c.Flags().StringVar(&planPath, "plan", "", "full YAML plan for the selected stories")
	c.Flags().StringVar(&selectionPath, "selection", "", "YAML story selection from the retained round-one plan")
	c.Flags().IntVar(&round, "round", 0, "round number to write in each part")
	c.Flags().StringVar(&outDir, "out-dir", "", "write one body file per part plus index.yaml into this directory")
	c.Flags().BoolVar(&capStop, "cap-stop", false, "write parts for unchecked stories in the current round")
	return c
}

func runVerifyParts(d Deps, cwd, epicArg, planPath, selectionPath, outDir string, round int, capStop bool, w io.Writer) error {
	target, err := resolveVerifyTarget(d, cwd, epicArg)
	if err != nil {
		return err
	}
	var input verifyPartsPlan
	if selectionPath != "" {
		if target.design == "" {
			return fmt.Errorf("epic %q has no Slice plan; use --plan with a full plan", target.epic)
		}
		input, err = loadVerifyPartSelection(target, selectionPath)
	} else {
		err = readVerifyPartsYAML(planPath, &input)
	}
	if err != nil {
		return err
	}
	plan := ticketspec.VerifyPlan{Scenario: input.Scenario}
	for _, s := range input.Stories {
		plan.Stories = append(plan.Stories, s.PlanStory)
	}
	if err := plan.Validate(); err != nil {
		return err
	}
	if target.position > 0 {
		if err := target.split.CheckSliceStories(target.position, plan, target.project); err != nil {
			return err
		}
	}
	rechecks, ids, err := resolveVerifyRechecks(d, cwd, target, input, capStop)
	if err != nil {
		return err
	}
	spec, specPath, err := readFollowOnSpec(cwd, target)
	if err != nil {
		return err
	}
	parts := ticketspec.PackVerifyParts(plan)
	built, err := ticketspec.BuildVerifyTicketBodies(plan, parts, string(spec), filepath.ToSlash(specPath), round, rechecks)
	if err != nil {
		return err
	}
	kind := "part"
	if capStop {
		kind = "cap-part"
	}
	var drafts []verifyPartDraft
	for _, part := range built {
		draft := verifyPartDraft{
			Slug:                  fmt.Sprintf("verify-r%d-%s-%s", round, kind, part.Stories[0]),
			Type:                  part.Type,
			ExpectedContextWindow: part.ExpectedContextWindow,
			Body:                  fmt.Sprintf("# Verify round %d stories %s\n\n%s", round, strings.Join(part.Stories, ", "), part.Body),
		}
		for _, story := range part.Stories {
			if id := ids[story]; id != "" && !slices.Contains(draft.BlockedBy, id) {
				draft.BlockedBy = append(draft.BlockedBy, id)
			}
		}
		drafts = append(drafts, draft)
	}
	if outDir != "" {
		return writeVerifyPartFiles(outDir, drafts, w)
	}
	return yaml.NewEncoder(w).Encode(drafts)
}

func readVerifyPartsYAML(path string, out any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(out); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	if err := decoder.Decode(new(yaml.Node)); err != io.EOF {
		return errors.New("verify-parts needs a single YAML document")
	}
	return nil
}

func loadVerifyPartSelection(target verifyTarget, path string) (verifyPartsPlan, error) {
	var selection struct {
		Stories []struct {
			Story                    string `yaml:"story"`
			ticketspec.VerifyRecheck `yaml:",inline"`
		} `yaml:"stories"`
	}
	if err := readVerifyPartsYAML(path, &selection); err != nil {
		return verifyPartsPlan{}, err
	}
	selected := make(map[string]ticketspec.VerifyRecheck, len(selection.Stories))
	for _, s := range selection.Stories {
		if _, ok := selected[s.Story]; ok {
			return verifyPartsPlan{}, fmt.Errorf("story %s appears twice", s.Story)
		}
		selected[s.Story] = s.VerifyRecheck
	}
	data, err := os.ReadFile(target.retainedPlanPath())
	if errors.Is(err, os.ErrNotExist) {
		return verifyPartsPlan{}, fmt.Errorf("no retained verify plan for %s:%s; use --plan with a full plan or run verify-plan with --manifest: %w", target.project, target.epic, err)
	}
	if err != nil {
		return verifyPartsPlan{}, err
	}
	saved, err := ticketspec.ParseVerifyPlan(data)
	if err != nil {
		return verifyPartsPlan{}, fmt.Errorf("read retained verify plan: %w", err)
	}
	input := verifyPartsPlan{Scenario: saved.Scenario}
	for _, story := range saved.Stories {
		if recheck, ok := selected[story.Story]; ok {
			input.Stories = append(input.Stories, verifyPartStory{PlanStory: story, VerifyRecheck: recheck})
			delete(selected, story.Story)
		}
	}
	for _, s := range selection.Stories {
		if _, ok := selected[s.Story]; ok {
			return verifyPartsPlan{}, fmt.Errorf("story %q is not in the retained verify plan for %s:%s", s.Story, target.project, target.epic)
		}
	}
	return input, nil
}

func resolveVerifyRechecks(d Deps, cwd string, target verifyTarget, input verifyPartsPlan, capStop bool) (map[string]ticketspec.VerifyRecheck, map[string]string, error) {
	rechecks := make(map[string]ticketspec.VerifyRecheck)
	ids := make(map[string]string)
	context := tickets.AddressContext{Project: target.project, Epic: target.epic}
	for _, s := range input.Stories {
		finding, fix, commit := strings.TrimSpace(s.Finding), strings.TrimSpace(s.FixTicket), strings.TrimSpace(s.FixCommit)
		if capStop {
			if finding != "" || fix != "" || commit != "" {
				return nil, nil, fmt.Errorf("cap-stop story %s cannot have a finding, fix_ticket or fix_commit", s.Story)
			}
			continue
		}
		if finding == "" || (fix == "") == (commit == "") {
			return nil, nil, fmt.Errorf("story %s needs a finding and exactly one of fix_ticket or fix_commit", s.Story)
		}
		if commit != "" {
			if !fixCommitRE.MatchString(commit) {
				return nil, nil, fmt.Errorf("story %s fix_commit %q must be a 7 to 40 character hex sha", s.Story, commit)
			}
			rechecks[s.Story] = ticketspec.VerifyRecheck{Finding: finding, FixCommit: commit}
			continue
		}
		addr, err := tickets.ParseAddress(fix, context)
		if err != nil {
			return nil, nil, fmt.Errorf("story %s fix_ticket: %w", s.Story, err)
		}
		addr, _, err = ticketref.FindTicket(d.dirs(), cwd, addr.String())
		if err != nil {
			return nil, nil, fmt.Errorf("story %s fix_ticket: %w", s.Story, err)
		}
		if addr.Project != target.project || addr.Epic != target.epic {
			return nil, nil, fmt.Errorf("story %s fix_ticket %s must be in %s:%s", s.Story, addr, target.project, target.epic)
		}
		ids[s.Story] = addr.ID
		rechecks[s.Story] = ticketspec.VerifyRecheck{Finding: finding, FixTicket: addr.String()}
	}
	return rechecks, ids, nil
}
