package claudehistory

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/elentok/gx/digestcut"
)

const (
	toolResultLineLimit  = 50
	errorResultLineLimit = 100
)

// ExportMarkdown reads the transcript at path and renders it as readable Markdown.
// Noise records (system, isMeta, command wrappers) are stripped.
// Sidechain turns are included and marked.
func ExportMarkdown(path string) (string, error) {
	return export(path, nil)
}

// ExportDigest is ExportMarkdown with tool results cut to digest size, and with
// repeated and file-edit results replaced by markers. redact hides secrets in a
// result before it is cut.
func ExportDigest(path string, redact *strings.Replacer) (string, error) {
	return export(path, &digest{redact: redact, calls: map[string]toolCall{}})
}

// digest is the state of one digest file.
type digest struct {
	redact *strings.Replacer
	seen   digestcut.Seen
	// calls is keyed by tool_use id: a result names only its call's id.
	calls map[string]toolCall
}

type toolCall struct{ name, path string }

func (d *digest) addCall(b exportBlock) {
	var input struct {
		FilePath string `json:"file_path"`
	}
	// Only file tools have a path; any other input leaves it empty.
	_ = json.Unmarshal(b.Input, &input)
	d.calls[b.ID] = toolCall{b.Name, input.FilePath}
}

func (d *digest) result(b exportBlock, full string) string {
	call := d.calls[b.ToolUseID]
	isEdit := call.name == "Edit" || call.name == "Write"
	if isEdit && !b.IsError {
		return "(file changed)"
	}
	if call.name == "Read" && !b.IsError {
		if marker, ok := d.seen.RepeatRead(call.path, full); ok {
			return marker
		}
	}
	shown := digestcut.Result(d.redact.Replace(full))
	// A failed edit always shows why it failed.
	if marker, ok := d.seen.Repeat(full, shown); ok && !isEdit {
		return marker
	}
	return shown
}

// export renders a digest when d is set.
func export(path string, d *digest) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var parts []string

	// A Scanner caps the line length; transcripts hold lines of any size.
	reader := bufio.NewReader(f)
	for {
		line, readErr := reader.ReadBytes('\n')
		if readErr != nil && readErr != io.EOF {
			return "", readErr
		}
		if len(line) == 0 && readErr == io.EOF {
			break
		}
		var rec exportLine
		if err := json.Unmarshal(line, &rec); err != nil {
			continue
		}

		switch rec.Type {
		case "user", "assistant":
		default:
			continue
		}

		if rec.IsMeta {
			continue
		}

		if len(rec.RawMessage) == 0 {
			continue
		}

		var msg exportMessage
		if err := json.Unmarshal(rec.RawMessage, &msg); err != nil {
			continue
		}

		rendered := renderTurn(rec, msg, d)
		if rendered == "" {
			continue
		}
		parts = append(parts, rendered)
	}

	if len(parts) == 0 {
		return "", nil
	}

	return strings.Join(parts, "\n\n---\n\n") + "\n", nil
}

type exportLine struct {
	Type             string          `json:"type"`
	IsMeta           bool            `json:"isMeta"`
	IsSidechain      bool            `json:"isSidechain"`
	IsCompactSummary bool            `json:"isCompactSummary"`
	RawMessage       json.RawMessage `json:"message"`
}

type exportMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type exportBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
	Source    ImageSource     `json:"source"`
}

func renderTurn(rec exportLine, msg exportMessage, d *digest) string {
	role := msg.Role
	if role == "" {
		role = rec.Type
	}

	var heading string
	switch role {
	case "user":
		if rec.IsSidechain {
			heading = "## User (subagent)"
		} else {
			heading = "## User"
		}
	case "assistant":
		if rec.IsSidechain {
			heading = "## Assistant (subagent)"
		} else {
			heading = "## Assistant"
		}
	default:
		return ""
	}

	var rendered []string

	var s string
	if err := json.Unmarshal(msg.Content, &s); err == nil {
		var text string
		switch {
		case role == "assistant":
			text = strings.TrimSpace(s)
		// Written by the harness, not by a person: the first line is enough.
		case rec.IsCompactSummary || strings.HasPrefix(strings.TrimSpace(s), "<task-notification>"):
			text = cleanUserText(s)
		default:
			text = exportUserText(s)
		}
		if text == "" {
			return ""
		}
		rendered = append(rendered, text)
	} else {
		var blocks []exportBlock
		if err := json.Unmarshal(msg.Content, &blocks); err != nil {
			return ""
		}
		for _, b := range blocks {
			r := renderBlock(b, d)
			if r != "" {
				rendered = append(rendered, r)
			}
		}
	}

	if len(rendered) == 0 {
		return ""
	}

	return heading + "\n\n" + strings.Join(rendered, "\n\n")
}

// harnessTagRE matches the opening tag of a block the harness writes around a
// person's input. Any other tag, such as pasted_content, is part of the reply.
var harnessTagRE = regexp.MustCompile(`^<(command-name|command-message|command-args|local-command-caveat|local-command-stdout|local-command-stderr|bash-input|bash-stdout|bash-stderr|system-reminder)>`)

// exportUserText returns everything a person typed in a turn. Only leading
// harness blocks are removed. A slash command with args is kept as
// "name args", because the args are the person's words.
func exportUserText(s string) string {
	var name, args string
	s = strings.TrimSpace(s)
	for {
		open := harnessTagRE.FindStringSubmatch(s)
		if open == nil {
			break
		}
		// The closing tag is searched for as plain text, so a body may span
		// lines or hold "<".
		body, rest, found := strings.Cut(s[len(open[0]):], "</"+open[1]+">")
		if !found {
			break
		}
		switch open[1] {
		case "command-name":
			name = strings.TrimSpace(body)
		case "command-args":
			args = strings.TrimSpace(body)
		}
		s = strings.TrimSpace(rest)
	}
	if args == "" {
		return s
	}
	return strings.TrimSpace(strings.TrimSpace(name+" "+args) + "\n\n" + s)
}

func renderBlock(b exportBlock, d *digest) string {
	switch b.Type {
	case "text":
		return strings.TrimSpace(b.Text)

	case "thinking":
		if b.Thinking == "" {
			return ""
		}
		return "<details>\n<summary>Thinking</summary>\n\n" + strings.TrimSpace(b.Thinking) + "\n</details>"

	case "tool_use":
		if d != nil {
			d.addCall(b)
		}
		return renderToolUse(b)

	case "tool_result":
		return renderToolResult(b, d)

	case "image":
		return b.Source.Placeholder()

	default:
		return ""
	}
}

func renderToolUse(b exportBlock) string {
	inputJSON := "{}"
	if len(b.Input) > 0 {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		var v any
		if err := json.Unmarshal(b.Input, &v); err == nil {
			_ = enc.Encode(v)
			inputJSON = strings.TrimSpace(buf.String())
		} else {
			inputJSON = string(b.Input)
		}
	}
	return fmt.Sprintf("**%s**\n```json\n%s\n```", b.Name, inputJSON)
}

func renderToolResult(b exportBlock, d *digest) string {
	text := extractToolResultText(b.Content)

	prefix := "**Result:**"
	limit := toolResultLineLimit
	if b.IsError {
		prefix = "**Result (error):**"
		limit = errorResultLineLimit
	}

	if d != nil {
		text = d.result(b, text)
	} else {
		text = digestcut.HeadAndTail(text, limit)
	}

	return fmt.Sprintf("%s\n```\n%s\n```", prefix, text)
}

func extractToolResultText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var blocks []exportBlock
	if err := json.Unmarshal(raw, &blocks); err == nil {
		var parts []string
		for _, block := range blocks {
			switch block.Type {
			case "text":
				parts = append(parts, block.Text)
			case "image":
				parts = append(parts, block.Source.Placeholder())
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}
