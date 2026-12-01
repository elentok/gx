package ticketsplan

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/ticketspec"
)

const (
	claimReportName = "claim-report.md"
	claimSection    = "Claim list"
)

func newClaimsCmd(d Deps) *cobra.Command {
	c := &cobra.Command{
		Use:   "claims",
		Short: "keep the claim list of a Design's ticket plan",
	}
	verb := func(use, short string, args cobra.PositionalArgs, run func(t target, args []string, w io.Writer) error) {
		c.AddCommand(&cobra.Command{
			Use: use, Short: short, Args: args,
			RunE: func(c *cobra.Command, args []string) error {
				t, err := d.resolve(args[0])
				if err != nil {
					return err
				}
				return run(t, args[1:], c.OutOrStdout())
			},
		})
	}
	verb("pending <project:epic>", "print the claims the checker has still to judge, with their proof",
		cobra.ExactArgs(1), func(t target, _ []string, w io.Writer) error { return runPending(t, w) })
	verb("record <project:epic> <results.yaml>", "record one checker pass: a verdict for every pending claim",
		cobra.ExactArgs(2), func(t target, args []string, w io.Writer) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			path := args[0]
			if !filepath.IsAbs(path) {
				path = filepath.Join(cwd, path)
			}
			return d.runRecord(t, path, w)
		})
	verb("report <project:epic>", "write the claim report and the map's claim list, and print what is left to do",
		cobra.ExactArgs(1), func(t target, _ []string, w io.Writer) error {
			plan, _, err := t.readPlan()
			if err != nil {
				return err
			}
			return d.publishClaims(t, plan, w)
		})
	verb("accept <project:epic> <ref>...", "record that the person accepted the fix of a wrong claim",
		cobra.MinimumNArgs(2), func(t target, refs []string, w io.Writer) error { return d.runAccept(t, refs, w) })
	return c
}

// pendingClaim is what the checker sees: the claim and its proof, without the
// writer's own verdict.
type pendingClaim struct {
	ID      string `yaml:"id"`
	Claim   string `yaml:"claim"`
	File    string `yaml:"file,omitempty"`
	Func    string `yaml:"func,omitempty"`
	Command string `yaml:"command,omitempty"`
	Probe   string `yaml:"probe,omitempty"`
	Commit  string `yaml:"commit,omitempty"`
}

func runPending(t target, w io.Writer) error {
	plan, _, err := t.readPlan()
	if err != nil {
		return err
	}
	pending := plan.PendingClaims()
	switch {
	case len(pending) == 0:
		fmt.Fprintln(w, "# no pending claim")
		return nil
	case plan.ClaimPasses >= ticketspec.MaxClaimPasses:
		fmt.Fprintf(w, "# no pending claim: the limit of %d claim passes is reached\n", ticketspec.MaxClaimPasses)
		return nil
	}
	out := make([]pendingClaim, len(pending))
	for i, c := range pending {
		out[i] = pendingClaim{c.ID, c.Claim, c.File, c.Func, c.Command, c.Probe, c.Commit}
	}
	data, err := yaml.Marshal(out)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "# pass %d: %d pending claim(s)\n%s", plan.ClaimPasses+1, len(out), data)
	return nil
}

func (d Deps) runRecord(t target, resultsPath string, w io.Writer) error {
	data, err := os.ReadFile(resultsPath)
	if err != nil {
		return err
	}
	var results []ticketspec.ClaimResult
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&results); err != nil {
		return fmt.Errorf("%s: %w", resultsPath, err)
	}
	return d.changePlan(t, w, func(plan *ticketspec.DraftPlan) error {
		if err := plan.RecordPass(results); err != nil {
			return err
		}
		count := map[ticketspec.ClaimStatus]int{}
		for _, r := range results {
			count[r.Status]++
		}
		fmt.Fprintf(w, "pass %d recorded: %d verified, %d wrong, %d not verified\n", plan.ClaimPasses,
			count[ticketspec.ClaimVerified], count[ticketspec.ClaimWrong], count[ticketspec.ClaimNotVerified])
		return nil
	})
}

func (d Deps) runAccept(t target, refs []string, w io.Writer) error {
	return d.changePlan(t, w, func(plan *ticketspec.DraftPlan) error { return plan.Accept(refs) })
}

// changePlan applies change to the stored plan, writes back what gx owns in it
// and publishes the claim list.
func (d Deps) changePlan(t target, w io.Writer, change func(*ticketspec.DraftPlan) error) error {
	unlock, err := lockPlan(t)
	if err != nil {
		return err
	}
	defer unlock()
	plan, data, err := t.readPlan()
	if err != nil {
		return err
	}
	if err := plan.Problems(); len(err) > 0 {
		return fmt.Errorf("%s: fix the plan first (`gx tickets check-plan`): %v", t.planRel, err[0])
	}
	if err := change(&plan); err != nil {
		return err
	}
	out, err := rewritePlan(data, plan)
	if err != nil {
		return err
	}
	if err := fsutil.WriteFileAtomic(t.plan(), out); err != nil {
		return err
	}
	return d.publishClaims(t, plan, w)
}

// lockPlan serialises the commands that rewrite the plan. The lock file lives in
// the map's drafts folder, out of the checkout.
func lockPlan(t target) (func(), error) {
	path := t.report(claimReportName)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	return ticketspec.LockProgress(path)
}

// publishClaims writes the claim list to the report file and to the map, and
// prints what is left to do.
func (d Deps) publishClaims(t target, plan ticketspec.DraftPlan, w io.Writer) error {
	list := plan.RenderClaimList()
	todo := plan.ClaimToDo(func(addr string) (bool, bool) { return probeState(t, addr) })
	var left strings.Builder
	for _, line := range todo {
		fmt.Fprintf(&left, "- %s\n", line)
	}
	if len(todo) == 0 {
		left.WriteString("nothing\n")
	}
	report := t.report(claimReportName)
	if err := os.MkdirAll(filepath.Dir(report), 0o755); err != nil {
		return err
	}
	text := fmt.Sprintf("# Claim report: %s:%s\n\n## To do\n\n%s\n## Claims\n\n%s", t.project, t.design, left.String(), list)
	if err := fsutil.WriteFileAtomic(report, []byte(text)); err != nil {
		return err
	}
	if err := epicwrite.SetEpicSection(t.mapFile(), claimSection, list); err != nil {
		return err
	}
	ticketscmd.PingServer(d.Env, t.mapFile())
	fmt.Fprintf(w, "report: %s\nto do:\n%s", report, left.String())
	return nil
}

// probeState finds the map ticket a probe address names: "NN", "epic/NN" or
// "project:epic/NN".
func probeState(t target, addr string) (closed, found bool) {
	epic, id := t.design, addr
	if i := strings.LastIndex(addr, "/"); i >= 0 {
		epic, id = addr[:i], addr[i+1:]
		epic = epic[strings.LastIndex(epic, ":")+1:]
	}
	for _, ticket := range tickets.LoadEpic(t.projectDir, epic).Tickets {
		if ticket.DisplayNumber() == id || ticket.Identifier == id {
			return ticket.IsTerminal(), true
		}
	}
	return false, false
}

// rewritePlan sets in the plan file's YAML the keys gx owns (each claim's
// check, the wrong claims and the pass count), keeping the rest as written.
func rewritePlan(data []byte, plan ticketspec.DraftPlan) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("the plan is not a mapping")
	}
	root := doc.Content[0]
	if claims := value(root, "claims"); claims != nil {
		for i, item := range claims.Content {
			c := plan.Claims[i]
			if c.Check == nil {
				continue
			}
			// An alias or merge key would write into a shared node.
			if item.Kind != yaml.MappingNode || value(item, "id") == nil {
				return nil, fmt.Errorf("claim %d is not written as its own mapping", i+1)
			}
			if err := set(item, "check", c.Check); err != nil {
				return nil, err
			}
		}
	}
	if len(plan.WrongClaims) > 0 {
		if err := set(root, "wrong_claims", plan.WrongClaims); err != nil {
			return nil, err
		}
	}
	if err := set(root, "claim_passes", plan.ClaimPasses); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	return out.Bytes(), enc.Close()
}

// value is the value node of key in a mapping node, or nil.
func value(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func set(mapping *yaml.Node, key string, v any) error {
	var node yaml.Node
	if err := node.Encode(v); err != nil {
		return err
	}
	if old := value(mapping, key); old != nil {
		*old = node
		return nil
	}
	mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, &node)
	return nil
}
