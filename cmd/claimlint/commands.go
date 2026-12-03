package claimlint

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/tickets/ticketspec"
)

// verbName is the hidden verb an installed gx asks a checkout's build with.
const verbName = "claim-commands"

// A build that hangs must not hang the lint.
const answerTimeout = 30 * time.Second

type claim struct {
	Words []string `json:"words"`
	Flags []string `json:"flags,omitempty"`
}

type answer struct {
	// Problems is never null in a real answer, which tells it from other JSON.
	Problems []ticketspec.CommandProblem `json:"problems"`
}

// NewVerb builds the hidden `gx claim-commands`. It judges one quoted command
// by this gx's own tree and touches no ticket store, so unmerged code can run
// it safely.
func NewVerb(env cmdbase.Env, tree func() *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:    verbName,
		Short:  "check a quoted gx command, read as JSON on stdin (used by the claim lint)",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			var c claim
			if err := json.NewDecoder(env.Stdin).Decode(&c); err != nil {
				return fmt.Errorf("reading the command from stdin: %w", err)
			}
			problems := CommandChecker(tree())(c.Words, c.Flags)
			if problems == nil {
				problems = []ticketspec.CommandProblem{}
			}
			return json.NewEncoder(env.Stdout).Encode(answer{problems})
		},
	}
}

// Commands judges the quoted gx commands of one lint run: inside a gx checkout
// by that checkout's build, as the running gx may lack the branch's new verbs,
// and otherwise by the running gx's tree. Close it when the run ends.
type Commands struct {
	running    func(words, flags []string) []ticketspec.CommandProblem
	env        cmdbase.Env
	delegation *selfbuild.Delegation
	dir        string

	// build is made at the first quoted command.
	build   *selfbuild.Prepared
	answers map[string][]ticketspec.CommandProblem
	// fallback says why the running gx judges inside a gx checkout.
	fallback string
}

// NewCommands is the checker for a run started in dir. A nil delegation always
// uses tree.
func NewCommands(tree *cobra.Command, env cmdbase.Env, delegation *selfbuild.Delegation, dir string) *Commands {
	return &Commands{
		running: CommandChecker(tree), env: env, delegation: delegation, dir: dir,
		answers: map[string][]ticketspec.CommandProblem{},
	}
}

func (c *Commands) Check(words, flags []string) []ticketspec.CommandProblem {
	if c.delegation == nil {
		return c.running(words, flags)
	}
	if c.build == nil {
		c.prepare()
	}
	if c.build.Binary == "" || c.fallback != "" {
		return c.running(words, flags)
	}
	in, err := json.Marshal(claim{words, flags})
	if err != nil {
		return c.running(words, flags)
	}
	if got, ok := c.answers[string(in)]; ok {
		return got
	}
	problems, err := c.ask(in)
	if err != nil {
		c.fallback = "the checkout build could not answer: " + selfbuild.OneLine(err.Error())
		return c.running(words, flags)
	}
	c.answers[string(in)] = problems
	return problems
}

func (c *Commands) prepare() {
	stateDir, err := c.env.Dirs().StateDir()
	if err != nil {
		c.build = &selfbuild.Prepared{InCheckout: true}
		c.fallback = "no state directory: " + selfbuild.OneLine(err.Error())
		return
	}
	p := c.delegation.Prepare(c.dir, stateDir, c.env.Env)
	c.build = &p
	if p.Err != nil {
		c.fallback = "the checkout build failed: " + selfbuild.OneLine(p.Err.Error())
	}
}

func (c *Commands) ask(in []byte) ([]ticketspec.CommandProblem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), answerTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.build.Binary, verbName)
	cmd.Dir, cmd.Env = c.dir, c.build.Env
	var stdout, stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(in), &stdout, &stderr
	// A grandchild holding the pipes must not outlive the timeout.
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%w: %s", err, msg)
		}
		return nil, err
	}
	var a answer
	if err := json.Unmarshal(stdout.Bytes(), &a); err != nil {
		return nil, err
	}
	if a.Problems == nil {
		return nil, errors.New("its answer has no problems list")
	}
	return a.Problems, nil
}

// judgedBy is the report's line on which tree judged the commands, or "" when
// there is nothing to say: no gx checkout, or no quoted command.
func (c *Commands) judgedBy() string {
	switch {
	case c.build == nil || !c.build.InCheckout:
		return ""
	case c.fallback != "":
		return "lint-claims: quoted gx commands judged by the running gx: " + c.fallback
	default:
		return "lint-claims: quoted gx commands judged by the checkout's build"
	}
}

// Close removes what the run built for itself.
func (c *Commands) Close() {
	if c.build != nil {
		c.build.Close()
	}
}
