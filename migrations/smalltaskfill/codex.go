package smalltaskfill

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/smalltaskpass/smalltaskmeasure"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/transcript"
)

var codexCommand = harness.SkillCommand(string(harness.Codex), "gx-small-task", "")

// planPatchRE finds a patch that writes a plan file, in a patch or in a script
// that holds one.
var planPatchRE = regexp.MustCompile(`\*\*\* (?:Add|Update) File: [^\n"\\]*docs/plans/`)

type codexLine struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Payload   struct {
		Type         string          `json:"type"`
		ThreadSource string          `json:"thread_source"`
		Cwd          string          `json:"cwd"`
		Name         string          `json:"name"`
		CallID       string          `json:"call_id"`
		Arguments    string          `json:"arguments"`
		Input        string          `json:"input"`
		Output       json.RawMessage `json:"output"`
		Item         json.RawMessage `json:"item"`
	} `json:"payload"`
}

// deed is one thing the agent did: a tool call, or a command that ran.
type deed struct {
	at time.Time
	// tool and input are a tool call's, empty for a command.
	tool, input    string
	script, output string
	outputAt       time.Time
}

// toolCall is a shell tool call whose commands may have no item of their own.
type toolCall struct {
	at, outputAt time.Time
	output       string
	// commands are those no item has taken yet.
	commands []string
}

type codexReader struct {
	thread, cwd   string
	deeds         []deed
	calls         []*toolCall
	openByID      map[string]*toolCall
	personAndText []transcript.ChatMessage
}

// readCodexCalls reads the calls of the rollout at path. A subagent's rollout
// has none.
func readCodexCalls(path string) ([]*call, error) {
	f, err := codexsession.OpenRollout(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := codexReader{openByID: map[string]*toolCall{}}
	if err := transcript.ForEachLine(f, r.add); err != nil {
		return nil, err
	}
	if r.thread != "user" {
		return nil, nil
	}
	again, err := codexsession.OpenRollout(path)
	if err != nil {
		return nil, err
	}
	defer again.Close()
	chat, err := codexsession.ReadChat(again, "")
	if err != nil {
		return nil, err
	}
	r.personAndText = chat.Messages
	return r.split(), nil
}

func (r *codexReader) add(raw []byte) {
	var l codexLine
	if json.Unmarshal(raw, &l) != nil || l.Timestamp.IsZero() {
		return
	}
	p := l.Payload
	switch {
	case l.Type == "session_meta":
		r.thread, r.cwd = p.ThreadSource, p.Cwd
	case p.Type == "function_call" || p.Type == "custom_tool_call":
		input := p.Input + p.Arguments
		r.deeds = append(r.deeds, deed{at: l.Timestamp, tool: p.Name, input: input})
		if commands := shellCommands(p.Name, input); len(commands) > 0 {
			c := &toolCall{at: l.Timestamp, commands: commands}
			r.calls = append(r.calls, c)
			r.openByID[p.CallID] = c
		}
	case p.Type == "function_call_output" || p.Type == "custom_tool_call_output":
		if c := r.openByID[p.CallID]; c != nil {
			c.output, c.outputAt = codexsession.ToolOutputText(p.Output), l.Timestamp
		}
	case p.Type == "item_completed":
		r.item(p.Item, l.Timestamp)
	}
}

// shellCommands is the scripts that a call of a shell tool runs.
func shellCommands(tool, input string) []string {
	switch tool {
	case "exec":
		return codexsession.ExecCommands(input)
	case "exec_command", "shell", "shell_command":
		var args struct {
			Cmd     string          `json:"cmd"`
			Command json.RawMessage `json:"command"`
		}
		_ = json.Unmarshal([]byte(input), &args)
		var argv []string
		if json.Unmarshal(args.Command, &argv) == nil && len(argv) > 0 {
			return argv[len(argv)-1:]
		}
		script := args.Cmd
		if script == "" {
			_ = json.Unmarshal(args.Command, &script)
		}
		if script != "" {
			return []string{script}
		}
	}
	return nil
}

// item reads a command's own record, and takes it from the call that ran it so
// that the command counts once.
func (r *codexReader) item(raw json.RawMessage, at time.Time) {
	var item struct {
		Type    string   `json:"type"`
		Command []string `json:"command"`
		Output  string   `json:"aggregated_output"`
	}
	// Another kind of item may give a field another shape.
	if json.Unmarshal(raw, &item) != nil || item.Type != "CommandExecution" || len(item.Command) == 0 {
		return
	}
	d := deed{at: at, script: item.Command[len(item.Command)-1], output: item.Output, outputAt: at}
	for _, c := range slices.Backward(r.calls) {
		if i := slices.Index(c.commands, d.script); i >= 0 {
			c.commands = slices.Delete(c.commands, i, i+1)
			d.at = c.at
			break
		}
	}
	r.deeds = append(r.deeds, d)
}

// split is the parts of the calls, with everything the rollout shows of each.
func (r *codexReader) split() []*call {
	var calls []*call
	for _, m := range r.personAndText {
		switch {
		case m.Role == transcript.ChatRolePerson && !strings.HasPrefix(m.Text, smalltaskmeasure.CodexSkillPrefix):
			if isCodexCall(m.Text) {
				calls = append(calls, newCall(m.Text, r.cwd, m.At))
			}
		case m.Kind == transcript.ChatKindText:
			r.deeds = append(r.deeds, deed{at: m.At, input: m.Text})
		}
	}
	for _, c := range r.calls {
		for _, script := range c.commands {
			r.deeds = append(r.deeds, deed{at: c.at, script: script, output: c.output, outputAt: c.outputAt})
		}
	}
	slices.SortStableFunc(r.deeds, func(a, b deed) int { return a.at.Compare(b.at) })

	shells := reader{pending: map[string]string{}}
	for i, c := range calls {
		var next time.Time
		if i+1 < len(calls) {
			next = calls[i+1].start
		}
		in := func(t time.Time) bool { return t.After(c.start) && (next.IsZero() || t.Before(next)) }
		for n, d := range r.deeds {
			if in(d.at) {
				shells.did(c, strconv.Itoa(n), d)
			}
		}
	}
	return calls
}

func (r *reader) did(c *call, id string, d deed) {
	switch {
	case d.script != "":
		r.shell(c, id, d.script, d.at)
		r.result(c, id, d.output, d.outputAt)
	case d.tool == "":
		if strings.Contains(d.input, planQuestion) {
			c.sign(spendstore.SmallTaskStepPlan, d.at)
		}
	case d.tool == "spawn_agent":
		if c.seen[spendstore.SmallTaskStepWorktree] {
			c.sign(spendstore.SmallTaskStepBuild, d.at)
		}
	case planPatchRE.MatchString(d.input):
		c.sign(spendstore.SmallTaskStepPlan, d.at)
	}
}

// isCodexCall reports whether a message of the Person's starts with the skill's
// command. A mention further in loads the skill too, and is not a call.
func isCodexCall(text string) bool {
	rest, ok := strings.CutPrefix(text, codexCommand)
	return ok && (rest == "" || unicode.IsSpace([]rune(rest)[0]))
}
