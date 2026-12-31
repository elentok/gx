package codexsession

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/transcript"
)

const (
	execCall       = "tools.exec_command("
	writeStdinCall = "tools.write_stdin("
)

var (
	// cmdRE matches both {cmd:"x"} and {"cmd":"x"} and captures the string literal.
	cmdRE      = regexp.MustCompile(`(?:"cmd"|\bcmd)\s*:\s*("(?:[^"\\]|\\.)*")`)
	sessionRE  = regexp.MustCompile(`(?:"session_id"|\bsession_id)\s*:\s*(\d+)`)
	pollListRE = regexp.MustCompile(`\[\s*(\d+(?:\s*,\s*\d+)*)\s*,?\s*\]\.map\(\s*session_id\s*=>\s*tools\.write_stdin\(\s*\{\s*session_id\b`)
)

func pollSessions(input string) []string {
	var ids []string
	for _, m := range sessionRE.FindAllStringSubmatch(input, -1) {
		ids = append(ids, m[1])
	}
	for _, m := range pollListRE.FindAllStringSubmatch(input, -1) {
		for id := range strings.SplitSeq(m[1], ",") {
			ids = append(ids, strings.TrimSpace(id))
		}
	}
	return ids
}

func execTaskCommand(input string) string {
	if count := strings.Count(input, execCall); count > 1 {
		return fmt.Sprintf("Shell command batch (%d calls)", count)
	}
	return execCommand(input)
}

// execCommand is the command an exec cell's script runs: the cmd literal, or
// the script's first line when the script builds the command in JS.
func execCommand(input string) string {
	if m := cmdRE.FindStringSubmatch(input); m != nil {
		var s string
		if json.Unmarshal([]byte(m[1]), &s) == nil && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return firstLine(input)
}

// ExecCommands is every cmd literal of an exec cell's script. A command the
// script builds in JS is not among them.
func ExecCommands(input string) []string {
	var commands []string
	for _, m := range cmdRE.FindAllStringSubmatch(input, -1) {
		var s string
		if json.Unmarshal([]byte(m[1]), &s) == nil {
			commands = append(commands, s)
		}
	}
	return commands
}

// ToolOutputText is what a tool call's output shows, with the object an exec
// script prints for a command reduced to the command's own output.
func ToolOutputText(raw json.RawMessage) string {
	var texts []string
	for _, item := range outputItems(raw) {
		if _, output, ok := execResult(item.Text); ok {
			item.Text = output
		}
		texts = append(texts, item.Text)
	}
	return strings.Join(texts, "\n")
}

// cellOutput is what an exec cell or a wait poll printed.
type cellOutput struct {
	head    string
	results []commandResult
}

type commandResult struct {
	session string
	code    *int
}

// outputItem is one part of a tool output. Type is empty for a plain string.
type outputItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// outputItems reads a custom_tool_call_output (an array of texts, or a JSON
// string holding one) or a function_call_output (a plain string). A string
// counts as holding items only when every item has a type starting with
// "input_"; any other JSON array is a command's own output and stays one text.
func outputItems(raw json.RawMessage) []outputItem {
	var items []outputItem
	if json.Unmarshal(raw, &items) == nil {
		return items
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return nil
	}
	if json.Unmarshal([]byte(s), &items) != nil || len(items) == 0 ||
		slices.ContainsFunc(items, func(it outputItem) bool { return !strings.HasPrefix(it.Type, "input_") }) {
		return []outputItem{{Text: s}}
	}
	return items
}

func parseCellOutput(raw json.RawMessage) cellOutput {
	texts := outputItems(raw)
	if len(texts) == 0 {
		return cellOutput{}
	}
	out := cellOutput{head: strings.TrimSpace(texts[0].Text)}
	for _, t := range texts[1:] {
		var m map[string]json.RawMessage
		if json.Unmarshal([]byte(t.Text), &m) != nil {
			continue
		}
		var session json.Number
		_ = json.Unmarshal(m["session_id"], &session)
		var code *int
		_ = json.Unmarshal(m["exit_code"], &code)
		if session != "" || code != nil {
			out.results = append(out.results, commandResult{session: session.String(), code: code})
		}
	}
	return out
}

// cellID is N of a yielded cell's "Script running with cell ID N".
func (o cellOutput) cellID() (string, bool) {
	id, ok := strings.CutPrefix(firstLine(o.head), "Script running with cell ID ")
	id = strings.TrimSpace(id)
	return id, ok && id != ""
}

// scriptEnd maps a head to the script's end, ok false while it has none.
func (o cellOutput) scriptEnd() (outcome string, ok bool) {
	switch {
	case strings.HasPrefix(o.head, "Script completed"):
		return "", true
	case strings.HasPrefix(o.head, "Script failed"):
		return transcript.TaskOutcomeFailure, true
	case strings.HasPrefix(o.head, "Script terminated"):
		return transcript.TaskOutcomeKilled, true
	}
	return "", false
}

// waitCellID is the cell a wait call polls.
func waitCellID(arguments string) string {
	var a struct {
		CellID json.RawMessage `json:"cell_id"`
	}
	if json.Unmarshal([]byte(arguments), &a) != nil {
		return ""
	}
	return strings.Trim(string(a.CellID), `"`)
}

func parseRolloutTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

// ReadTasks returns one record per exec cell that runs a command and per
// spawn_agent call, oldest first. It reads the whole rollout: a command outlives
// its turn. A row with no matched end keeps a nil End; the assembler's no-end
// rules decide the rest. Ends match exactly, by call id, cell id, session id or
// thread id, except an item_completed line, which has no call id and matches by
// process id, then by command text and time.
func ReadTasks(path string) ([]transcript.TaskRecord, error) {
	r, err := ReadRollout(path, true)
	return r.Records, err
}
