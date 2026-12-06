package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/elentok/gx/cmd/agentsession"
	"github.com/elentok/gx/transcript"
	"github.com/spf13/cobra"
)

// contextNoteTokens is the total context at which gx sends the fork note.
const contextNoteTokens = 90_000

var contextNote = fmt.Sprintf("This is an automated note from gx; no person sent it, and it does not stop you. "+
	"Your total context passed %d tokens. If only finishing steps, or named edits of about 10K of work or less, are left, "+
	"finish them in this session. Otherwise fork now, as in \"Forking when the ticket outgrows budget\" in the gx-implement skill: "+
	"finish the current thread to green, commit, and move the rest into child tickets. A red part too big to finish is reverted, "+
	"and its diff goes into the child ticket as a patch. If nothing is left to build, just finish.", contextNoteTokens)

// safeSessionID is a session id that can be a file name.
var safeSessionID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

func newAgentContextNoteCmd(d Deps) *cobra.Command {
	var harnessName string
	cmd := &cobra.Command{
		Use:   "context-note",
		Short: "PostToolUse hook: tell an implement agent once to fork when its context is large",
		Args:  cobra.NoArgs,
		// A hook failure must never get in the way of a tool call.
		RunE: func(c *cobra.Command, _ []string) error {
			writeContextNote(d, harnessName, c.InOrStdin(), c.OutOrStdout())
			return nil
		},
	}
	cmd.Flags().StringVar(&harnessName, "harness", agentsession.Claude, `the harness running the hook: "claude" or "codex"`)
	return cmd
}

// contextPayloadFields is what the note reads of a PostToolUse payload.
type contextPayloadFields struct {
	SessionID      string `json:"session_id"`
	Cwd            string `json:"cwd"`
	TranscriptPath string `json:"transcript_path"`
	// AgentID is set on a subagent's tool call, which in Codex carries the
	// parent's session id.
	AgentID      string          `json:"agent_id"`
	ToolName     string          `json:"tool_name"`
	ToolUseID    string          `json:"tool_use_id"`
	ToolResponse json.RawMessage `json:"tool_response"`
}

// maxResponseBytes caps what one payload response adds to the estimate.
const maxResponseBytes = 50_000

// responseBytes is the size of the current call's result the model will see,
// when the transcript may not hold it yet. Only Bash and Read count: the
// responses of other tools (Edit returns the whole original file) hold text
// the model never sees. A missing or oddly shaped response adds nothing.
func (p contextPayloadFields) responseBytes() int {
	var resp struct {
		Stdout string `json:"stdout"`
		Stderr string `json:"stderr"`
		File   struct {
			Content string `json:"content"`
		} `json:"file"`
	}
	if json.Unmarshal(p.ToolResponse, &resp) != nil {
		return 0
	}
	n := 0
	switch p.ToolName {
	case "Bash":
		n = len(resp.Stdout) + len(resp.Stderr)
	case "Read":
		n = len(resp.File.Content)
	}
	return min(n, maxResponseBytes)
}

// hookContextTotal is the session's total context; 0 when it has none yet.
func hookContextTotal(d Deps, harnessName string, payload contextPayloadFields) (int, error) {
	switch harnessName {
	case agentsession.Codex:
		return readCodexContextWindow(d, payload.Cwd, payload.SessionID)
	case agentsession.Claude:
		total, _, err := transcript.PendingOccupancy(payload.TranscriptPath, payload.ToolUseID, payload.responseBytes())
		return total, err
	}
	return 0, fmt.Errorf("unknown harness %q", harnessName)
}

// writeContextNote prints the hook output when the payload's session first
// reaches contextNoteTokens. Any failure prints nothing.
func writeContextNote(d Deps, harnessName string, in io.Reader, out io.Writer) {
	var payload contextPayloadFields
	if json.NewDecoder(in).Decode(&payload) != nil || payload.AgentID != "" || !safeSessionID.MatchString(payload.SessionID) {
		return
	}
	state, err := d.Dirs().StateDir()
	if err != nil {
		return
	}
	// The marker outlives the process, so a resume or a compaction gets no second note.
	marker := filepath.Join(state, "context-notes", payload.SessionID)
	if _, err := os.Stat(marker); err == nil {
		return
	}
	if total, err := hookContextTotal(d, harnessName, payload); err != nil || total < contextNoteTokens {
		return
	}
	if os.MkdirAll(filepath.Dir(marker), 0o700) != nil {
		return
	}
	// Exclusive create: of several parallel tool calls, one emits.
	f, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil || f.Close() != nil {
		return
	}
	_ = json.NewEncoder(out).Encode(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":     "PostToolUse",
		"additionalContext": contextNote,
	}})
}
