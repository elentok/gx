package codexsession

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/digestcut"
)

var skillNameRE = regexp.MustCompile(`<name>([^<]+)</name>`)

// digest is the state of one digest file.
type digest struct {
	redact *strings.Replacer
	seen   digestcut.Seen
}

// ExportDigestIn is ExportMarkdownIn plus each tool call with its input and its
// result, cut to digest size, and with a loaded skill reduced to its name.
// redact hides secrets in a result before it is cut.
func ExportDigestIn(home, sessionID string, redact *strings.Replacer) (md string, ok bool, err error) {
	return exportIn(home, sessionID, &digest{redact: redact})
}

// item renders a line the default render drops, or shortens. handled is false
// for a line it leaves to the default render.
func (d *digest) item(line rolloutLine) (part string, handled bool) {
	p := line.Payload
	switch p.Type {
	case "custom_tool_call":
		return renderCall(p.Name, p.Input), true
	case "function_call":
		return renderCall(p.Name, p.Arguments), true
	case "custom_tool_call_output", "function_call_output":
		return d.result(p.Output), true
	case "message":
		text := line.text()
		if p.Role != "user" || !strings.HasPrefix(text, "<skill>") {
			return "", false
		}
		m := skillNameRE.FindStringSubmatch(text)
		if m == nil {
			return "", false
		}
		return "## User\n\n(loaded skill: " + strings.TrimSpace(m[1]) + ")", true
	}
	return "", false
}

// renderCall keeps the input whole.
func renderCall(name string, input json.RawMessage) string {
	var text string
	if json.Unmarshal(input, &text) != nil {
		text = string(input)
	}
	return fmt.Sprintf("**%s**\n```\n%s\n```", name, text)
}

// result puts the script status and exit codes in the heading, so that no cut
// drops them and the line cap counts output lines only. Chunk ids and wall times
// are left out: they change on every run, and no repeat would ever match.
func (d *digest) result(raw json.RawMessage) string {
	var status, texts []string
	for i, item := range outputItems(raw) {
		if item.Type != "" && !strings.HasSuffix(item.Type, "text") {
			texts = append(texts, "("+item.Type+" omitted)")
			continue
		}
		text := item.Text
		if i == 0 {
			if head, rest, ok := cutScriptHeader(text); ok {
				status = append(status, head)
				text = rest
			}
		}
		if code, output, ok := execResult(text); ok {
			if code != nil {
				status = append(status, fmt.Sprintf("exit code %d", *code))
			}
			text = output
		}
		if text = strings.TrimRight(text, "\n"); text != "" {
			texts = append(texts, text)
		}
	}

	heading := "**Result:**"
	if len(status) > 0 {
		heading = "**Result (" + strings.Join(status, ", ") + "):**"
	}
	body := strings.Join(texts, "\n")
	shown := digestcut.Result(d.redact.Replace(body))
	// A result with no output has nothing for a marker to save.
	if body != "" {
		full := strings.Join(slices.Concat(status, []string{body}), "\n")
		if marker, ok := d.seen.Repeat(full, shown); ok {
			shown = marker
		}
	}
	return heading + "\n```\n" + shown + "\n```"
}

// cutScriptHeader splits "Script <status>\nWall time …\nOutput:\n<rest>".
func cutScriptHeader(text string) (status, rest string, ok bool) {
	head, rest, found := strings.Cut(text, "\nOutput:")
	status, wall, _ := strings.Cut(head, "\n")
	if !found || !strings.HasPrefix(status, "Script ") || !strings.HasPrefix(wall, "Wall time") {
		return "", "", false
	}
	return status, strings.TrimPrefix(rest, "\n"), true
}

// execResult decodes the JSON object an exec script prints for one command. The
// run-specific fields tell it from a command whose own output is JSON.
func execResult(text string) (code *int, output string, ok bool) {
	var r struct {
		ChunkID  *string  `json:"chunk_id"`
		WallTime *float64 `json:"wall_time_seconds"`
		ExitCode *int     `json:"exit_code"`
		Output   *string  `json:"output"`
	}
	if json.Unmarshal([]byte(text), &r) != nil || r.Output == nil || (r.ChunkID == nil && r.WallTime == nil) {
		return nil, "", false
	}
	return r.ExitCode, *r.Output, true
}
