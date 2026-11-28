package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/testutil/agentfake/claudesettings"
)

// askQuestion runs the settings' AskUserQuestion hook with the PreToolUse
// payload and holds the session busy until it exits. Answers the hook returns go
// into the transcript; an answer and a release both end the turn.
func (t *tui) askQuestion(call *AskCall) error {
	if call == nil {
		return errors.New("ActionAskQuestion needs Ask")
	}
	command := claudesettings.HookCommand(t.opts.settings, "PreToolUse", "AskUserQuestion")
	if command == "" {
		return errors.New("no PreToolUse hook for AskUserQuestion in --settings")
	}
	payload, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       "AskUserQuestion",
		"tool_use_id":     call.ToolUseID,
		"tool_input":      map[string]any{"questions": call.Questions},
	})
	if err != nil {
		return err
	}
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = t.pid.Cwd
	cmd.Env = os.Environ()
	cmd.Stdin = bytes.NewReader(payload)
	// A file, not a pipe: Wait would block on a pipe a killed hook's child holds.
	var out *os.File
	if call.OutFile != "" {
		out, err = os.Create(call.OutFile)
	} else {
		out, err = os.CreateTemp("", "ask-hook-*.out")
	}
	if err != nil {
		return err
	}
	cmd.Stdout = out
	if err := cmd.Start(); err != nil {
		return err
	}
	transcript := t.transcript
	t.askHook = cmd
	// The hook blocks, so it is waited on off the input loop; the turn ends
	// through the control channel like any other control.
	if call.TimeoutMs > 0 {
		time.AfterFunc(time.Duration(call.TimeoutMs)*time.Millisecond, func() { _ = cmd.Process.Kill() })
	}
	go func() {
		_ = cmd.Wait()
		// Before the turn ends, so an idle session already shows the answers.
		if data, err := os.ReadFile(out.Name()); err == nil {
			logAnswers(transcript, answersText(data))
		}
		_ = out.Close()
		if call.OutFile == "" {
			_ = os.Remove(out.Name())
		} else {
			_ = os.WriteFile(call.OutFile+AskExitSuffix, []byte(strconv.Itoa(cmd.ProcessState.ExitCode())), 0o644)
		}
		if call.Dialog != nil {
			// A hook that ends with no answer (timeout or release) leaves
			// Claude's own dialog open.
			// claude names the open dialog by its question, not "input needed".
			waitingFor := "answer: " + call.Questions[0].Question
			_ = SendControl(t.ctlPath, Control{Action: ActionBlock, WaitingFor: waitingFor, Dialog: call.Dialog})
			return
		}
		if call.ContinueTurn {
			return
		}
		_ = SendControl(t.ctlPath, Control{Action: ActionFinish})
	}()
	return t.setStatus(StatusBusy, "")
}

// answersText is the answers and notes of an AskUserQuestion hook's output, one
// line each in question order, or "" when it answers nothing.
func answersText(hookOutput []byte) string {
	var got struct {
		Output struct {
			Input struct {
				Questions   []AskQuestion     `json:"questions"`
				Answers     map[string]string `json:"answers"`
				Annotations map[string]struct {
					Notes string `json:"notes"`
				} `json:"annotations"`
			} `json:"updatedInput"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal(hookOutput, &got) != nil {
		return ""
	}
	in := got.Output.Input
	notes := map[string]string{}
	for question, a := range in.Annotations {
		notes[question] = a.Notes
	}
	return answerLines(in.Questions, in.Answers, notes)
}

// answerLines words answers and notes, both keyed by question.
func answerLines(questions []AskQuestion, answers, notes map[string]string) string {
	var lines []string
	for _, q := range questions {
		if a, ok := answers[q.Question]; ok {
			lines = append(lines, q.Question+": "+a)
		}
		if n := notes[q.Question]; n != "" {
			lines = append(lines, "Note: "+n)
		}
	}
	return strings.Join(lines, "\n")
}

// logAnswers puts the answers of a question into the transcript, if there are any.
func logAnswers(transcript, text string) {
	if text != "" {
		_ = AppendMessage(transcript, "assistant", []map[string]any{{"type": "text", "text": text}})
	}
}
