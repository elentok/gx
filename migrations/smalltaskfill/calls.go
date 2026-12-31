package smalltaskfill

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/cmdrules"
	"github.com/elentok/gx/server/smalltaskpass/smalltaskmeasure"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/transcript"
)

var (
	commandNameRE = regexp.MustCompile(`<command-name>\s*/?([^<\s]*)\s*</command-name>`)
	prURLRE       = regexp.MustCompile(`^https://[^/\s]+/[^/\s]+/[^/\s]+/pull/\d+$`)
)

// call is what one call's part of a chat shows, from its command line up to the
// next call.
type call struct {
	start time.Time
	cwd   string
	// prFlag says the call asked for a PR.
	prFlag bool
	// live says the run was recorded as it happened.
	live bool
	// events are the step signs and stops, as the chat orders them.
	events []event
	seen   map[string]bool
	// delivered is the outcome of the first delivery, "" for none.
	delivered  string
	deliveryAt time.Time
	// lastReport is the last progress command and reportedAt its time.
	lastReport string
	reportedAt time.Time
}

// event is the first sign of a step, or a stop when step is "".
type event struct {
	step string
	at   time.Time
}

type line struct {
	Type        string    `json:"type"`
	Subtype     string    `json:"subtype"`
	Timestamp   time.Time `json:"timestamp"`
	Cwd         string    `json:"cwd"`
	IsSidechain bool      `json:"isSidechain"`
	IsMeta      bool      `json:"isMeta"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
}

// blocksOf reads a content that is a string or a list of blocks.
func blocksOf(content json.RawMessage) []block {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return []block{{Type: "text", Text: text}}
	}
	var blocks []block
	_ = json.Unmarshal(content, &blocks)
	return blocks
}

func textOf(content json.RawMessage) string {
	var texts []string
	for _, b := range blocksOf(content) {
		if b.Type == "text" {
			texts = append(texts, b.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// planQuestion is what the skill asks once it has a plan.
const planQuestion = "Start the build with this plan?"

// newCall is the part that the call message text, written at at, starts.
func newCall(text, cwd string, at time.Time) *call {
	return &call{
		start: at, cwd: cwd, prFlag: strings.Contains(text, "--pr"),
		events: []event{{spendstore.SmallTaskStepGrilling, at}},
		seen:   map[string]bool{spendstore.SmallTaskStepGrilling: true},
	}
}

// reader splits a transcript into the parts of its calls.
type reader struct {
	calls []*call
	// pending is, per shell call that may deliver, the outcome its output can
	// show.
	pending map[string]string
}

func readCalls(path string) ([]*call, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := reader{pending: map[string]string{}}
	if err := transcript.ForEachLine(f, r.add); err != nil {
		return nil, err
	}
	return r.calls, nil
}

func (r *reader) add(raw []byte) {
	var l line
	if json.Unmarshal(raw, &l) != nil || l.IsSidechain || l.Timestamp.IsZero() {
		return
	}
	if l.Type == "user" {
		if text := textOf(l.Message.Content); isCall(text) {
			r.calls = append(r.calls, newCall(text, l.Cwd, l.Timestamp))
			return
		}
	}
	if len(r.calls) == 0 {
		return
	}
	c := r.calls[len(r.calls)-1]
	switch {
	case l.Type == "assistant":
		for _, b := range blocksOf(l.Message.Content) {
			r.said(c, b, l.Timestamp)
		}
	case l.Type == "user":
		for _, b := range blocksOf(l.Message.Content) {
			if b.Type == "tool_result" {
				r.result(c, b.ToolUseID, textOf(b.Content), l.Timestamp)
			}
		}
	}
}

// isCall reports whether a user line's text is a call of the skill, and not a
// mention of it.
func isCall(text string) bool {
	if !strings.HasPrefix(text, "<command-message>") && !strings.HasPrefix(text, "<command-name>") {
		return false
	}
	name := commandNameRE.FindStringSubmatch(text)
	return name != nil && name[1] == "gx-small-task"
}

// sign keeps the first sign of step.
func (c *call) sign(step string, at time.Time) {
	if !c.seen[step] {
		c.seen[step] = true
		c.events = append(c.events, event{step, at})
	}
}

// said reads one block of the agent's.
func (r *reader) said(c *call, b block, at time.Time) {
	var input struct {
		Command  string `json:"command"`
		FilePath string `json:"file_path"`
	}
	_ = json.Unmarshal(b.Input, &input)
	switch {
	case b.Type == "text" && strings.Contains(b.Text, planQuestion):
		c.sign(spendstore.SmallTaskStepPlan, at)
	case b.Type != "tool_use":
	case (b.Name == "Write" || b.Name == "Edit") && strings.Contains(input.FilePath, "docs/plans/"):
		c.sign(spendstore.SmallTaskStepPlan, at)
	case (b.Name == "Agent" || b.Name == "Task") && c.seen[spendstore.SmallTaskStepWorktree]:
		c.sign(spendstore.SmallTaskStepBuild, at)
	case b.Name == "Bash":
		r.shell(c, b.ID, input.Command, at)
	}
}

// shell reads the script of the shell call id.
func (r *reader) shell(c *call, id, script string, at time.Time) {
	for _, words := range cmdrules.SimpleCommands(cmdrules.WithoutHeredocBodies(script)) {
		r.ran(c, id, cmdrules.WithoutCommandPrefixes(words), at)
	}
}

// ran reads one simple command of the shell call id.
func (r *reader) ran(c *call, id string, words []string, at time.Time) {
	if len(words) < 2 {
		return
	}
	name, args := words[0], words[1:]
	// git's own options stand before its subcommand.
	for name == "git" && len(args) > 2 && (args[0] == "-C" || args[0] == "-c") {
		args = args[2:]
	}
	two := args[0]
	if len(args) > 1 {
		two += " " + args[1]
	}
	switch {
	case name == "gx" && two == "agent progress" && len(args) > 2:
		c.lastReport, c.reportedAt = args[2], at
		switch args[2] {
		case "start":
			c.live = c.live || slices.ContainsFunc(args, func(a string) bool {
				return a == "--small-task" || strings.HasPrefix(a, "--small-task=")
			})
		case "stop":
			c.events = append(c.events, event{"", at})
		}
	case name == "gx" && (two == "worktrees add" || two == "agents link-worktree"),
		name == "git" && two == "worktree add":
		c.sign(spendstore.SmallTaskStepWorktree, at)
	case name == "gx" && args[0] == "check":
		if c.seen[spendstore.SmallTaskStepBuild] {
			c.sign(spendstore.SmallTaskStepCheck, at)
		}
	case (name == "gx" || name == "git") && args[0] == "merge":
		c.sign(spendstore.SmallTaskStepMerge, at)
		r.pending[id] = spendstore.SmallTaskMerged
	case name == "gh" && two == "pr create":
		c.sign(spendstore.SmallTaskStepOpenPR, at)
		r.pending[id] = spendstore.SmallTaskPR
	}
}

// result judges a delivery by its output: an exit status says nothing, as a
// pipe hides a failure and gh can fail after it made the PR.
func (r *reader) result(c *call, id, output string, at time.Time) {
	outcome, ok := r.pending[id]
	if !ok || c.delivered != "" {
		return
	}
	shown := false
	switch outcome {
	case spendstore.SmallTaskMerged:
		shown = strings.Contains(output, `"status": "merged"`) || strings.Contains(output, "merged onto") ||
			strings.Contains(output, "Fast-forward")
	case spendstore.SmallTaskPR:
		previous := ""
		for l := range strings.SplitSeq(output, "\n") {
			l = strings.TrimSpace(l)
			shown = shown || prURLRE.MatchString(l) && !strings.HasSuffix(previous, "already exists:")
			previous = l
		}
	}
	if shown {
		c.delivered, c.deliveryAt = outcome, at
	}
}

// run is the call's run and its stretches; ok is false when its end is not
// clear, or it was recorded live. part is the chat up to the next call.
func (c *call) run(runHarness string, part smalltaskmeasure.ChatLog) (run spendstore.SmallTaskRun, stretches []spendstore.SmallTaskStretch, ok bool) {
	run = spendstore.SmallTaskRun{Start: c.start, Outcome: c.delivered, Delivery: spendstore.SmallTaskDeliveryMerge}
	at := c.deliveryAt
	switch {
	case c.live:
		return run, nil, false
	case c.delivered == spendstore.SmallTaskPR:
		run.Delivery = spendstore.SmallTaskDeliveryPR
	case c.delivered == "" && c.lastReport != "stop":
		return run, nil, false
	case c.delivered == "":
		run.Outcome, at = spendstore.SmallTaskStopped, c.reportedAt
		if c.prFlag {
			run.Delivery = spendstore.SmallTaskDeliveryPR
		}
	}
	run.End = part.EndAfter(runHarness, at)
	open := false
	closeAt := func(t time.Time) {
		if open {
			stretches[len(stretches)-1].To, open = t, false
		}
	}
	for _, e := range c.events {
		if e.at.After(run.End) {
			break
		}
		closeAt(e.at)
		if e.step != "" {
			stretches, open = append(stretches, spendstore.SmallTaskStretch{Step: e.step, From: e.at}), true
		}
	}
	closeAt(run.End)
	return run, stretches, true
}
