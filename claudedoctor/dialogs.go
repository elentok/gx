package claudedoctor

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/holder"
)

const dialogTimeout = 2 * time.Minute

// The diff side panel opens only in the fullscreen renderer, with file
// checkpointing on, after claude wrote a file in a git repo.
const panelSettings = `{"tui":"fullscreen","fileCheckpointingEnabled":true}`

// acceptEdits may run touch unasked, so a rule forces the permission dialog.
const askTouchPanelSettings = `{"tui":"fullscreen","fileCheckpointingEnabled":true,"permissions":{"ask":["Bash(touch:*)"]}}`

const panelWrite = "Use the Write tool to write the file p1.txt with the content x. "

// dialogScenario is one dialog gx must read off claude's screen: the check and
// the live run that draws it share one reader, so they cannot drift apart.
type dialogScenario struct {
	name, session string
	// prompt makes a real claude draw the dialog.
	prompt string
	// panel, when set, is the --settings value that has claude open the diff
	// side panel beside the dialog.
	panel string
	// answerFirst picks option 1 of each question on the way to the wanted screen.
	answerFirst bool
	// read says what the screen rows show, and whether it is the wanted dialog.
	read func(rows []string) (string, bool)
}

var dialogScenarios = []dialogScenario{
	{
		name: "question-dialog-single", session: "pty-ask-single",
		prompt: `Call the AskUserQuestion tool with exactly one single-select question and nothing else: header "Color", question "Which color?", options "Red" and "Blue".`,
		read: readAsk("single question", func(d claudeui.AskDialog) bool {
			return !d.Review && !d.Multi && d.Preview == nil && len(d.Tabs) == 1
		}),
	},
	{
		name: "question-dialog-multi-question", session: "pty-ask-multi",
		prompt: twoQuestions,
		read: readAsk("multi-question", func(d claudeui.AskDialog) bool {
			return !d.Review && len(d.Tabs) > 1 && d.SubmitTab
		}),
	},
	{
		name: "question-dialog-multi-select", session: "pty-ask-multiselect",
		prompt: `Call the AskUserQuestion tool with exactly one question with multiSelect true and nothing else: header "Colors", question "Which colors?", options "Red" and "Blue".`,
		read: readAsk("multi-select", func(d claudeui.AskDialog) bool {
			return !d.Review && d.Multi && d.Advance != ""
		}),
	},
	{
		name: "question-dialog-review", session: "pty-ask-review",
		prompt: twoQuestions, answerFirst: true,
		read: readAsk("review", func(d claudeui.AskDialog) bool {
			return d.Review && len(d.ReviewItems) > 0
		}),
	},
	{
		name: "question-dialog-preview", session: "pty-ask-preview",
		prompt: `Call the AskUserQuestion tool with exactly one single-select question and nothing else: header "Layout", question "Which layout?", option "Sidebar" with preview "[nav][body]" and option "Stacked" with preview "[nav] over [body]". Both options must have the preview field.`,
		read: readAsk("preview", func(d claudeui.AskDialog) bool {
			return d.Preview != nil && d.Preview.Text != ""
		}),
	},
	{
		name: "question-dialog-panel", session: "pty-ask-panel",
		prompt: panelWrite + `Then call the AskUserQuestion tool with exactly one single-select question: header "Color", question "Which color?", options "Red" and "Blue".`,
		panel:  panelSettings,
		read:   besidePanel(readAsk("question", func(d claudeui.AskDialog) bool { return !d.Review })),
	},
	{
		name: "permission-dialog-panel", session: "pty-permission-panel",
		prompt: panelWrite + "Then run exactly this Bash command: touch p2.txt",
		panel:  askTouchPanelSettings,
		read: besidePanel(func(rows []string) (string, bool) {
			d := claudeui.ReadDialog(rows)
			if !d.Approvable() {
				return "no approvable permission dialog", false
			}
			return fmt.Sprintf("%q permission dialog", d.Header), true
		}),
	},
}

const twoQuestions = `Call the AskUserQuestion tool with exactly two single-select questions in one call and nothing else: header "Color", question "Which color?", options "Red" and "Blue"; header "Size", question "Which size?", options "Small" and "Large".`

// readAsk reads rows with the question dialog parser the server uses.
func readAsk(kind string, want func(claudeui.AskDialog) bool) func([]string) (string, bool) {
	return func(rows []string) (string, bool) {
		d, ok := claudeui.ParseAskDialog(rows)
		if !ok || !want(d) {
			return "no " + kind + " dialog", false
		}
		return fmt.Sprintf("%s dialog, %d options", kind, len(d.Options)), true
	}
}

func besidePanel(read func([]string) (string, bool)) func([]string) (string, bool) {
	return func(rows []string) (string, bool) {
		detail, ok := read(rows)
		if !claudeui.HasPanel(rows) {
			return detail + ", no diff panel", false
		}
		return detail + " beside the diff panel", ok
	}
}

// dialogChecks is one doctor check per dialog scenario.
func dialogChecks() []Check {
	checks := make([]Check, len(dialogScenarios))
	for i, s := range dialogScenarios {
		checks[i] = Check{Runner: agentrunner.ChoicePTY, Name: s.name, Mode: Fixture, Session: s.session, Run: s.check}
	}
	return checks
}

func (s dialogScenario) check(in Input) (string, bool) {
	var detail string
	for i, frame := range in.Frames {
		var ok bool
		if detail, ok = s.read(strings.Split(frame, "\n")); ok {
			return fmt.Sprintf("frame %d is a %s", i, detail), true
		}
	}
	if detail == "" {
		return "no frames", false
	}
	return fmt.Sprintf("%s in %d frames", detail, len(in.Frames)), false
}

func dialogScenarioFor(session string) (dialogScenario, bool) {
	i := slices.IndexFunc(dialogScenarios, func(s dialogScenario) bool { return s.session == session })
	if i < 0 {
		return dialogScenario{}, false
	}
	return dialogScenarios[i], true
}

// IsDialogSession reports whether PtyDialog can drive session.
func IsDialogSession(session string) bool {
	_, ok := dialogScenarioFor(session)
	return ok
}

// PtyDialog makes a live claude draw session's dialog in cwd and records the
// screen frames. p is changed to let claude ask questions.
func PtyDialog(p *nativerunner.Pty, cwd, session string) (Recording, error) {
	s, ok := dialogScenarioFor(session)
	if !ok {
		return Recording{}, fmt.Errorf("%w: %s", ErrNoLiveSession, session)
	}
	p.AllowDialogs = true
	var args []string
	if s.panel != "" {
		git := exec.Command("git", "init", "-q", cwd)
		git.Env = p.Env
		if out, err := git.CombinedOutput(); err != nil {
			return Recording{}, fmt.Errorf("git init: %w: %s", err, out)
		}
		args = []string{"--permission-mode", "acceptEdits", "--settings", s.panel}
	}
	return PtyLive(p, cwd, func(sess agentrunner.Session) error {
		h, err := holder.DialHolder(filepath.Join(p.Root, PtyLiveLabel))
		if err != nil {
			return err
		}
		if err := p.Prompt(sess, s.prompt); err != nil {
			return err
		}
		return s.await(h, dialogTimeout)
	}, args...)
}

// await polls the screen until it shows s's dialog.
func (s dialogScenario) await(h *holder.HolderClient, timeout time.Duration) error {
	answered := map[string]bool{}
	deadline := time.Now().Add(timeout)
	for {
		var detail string
		rows, _, err := h.Screen(0)
		if err == nil {
			var ok bool
			if detail, ok = s.read(rows); ok {
				return nil
			}
			if d, ok := claudeui.ParseAskDialog(rows); s.answerFirst && ok && !d.Review && !answered[d.ID] {
				// A digit picks that option and moves to the next question.
				if err := h.SendKeys("1"); err != nil {
					return err
				}
				answered[d.ID] = true
			}
		}
		if time.Now().After(deadline) {
			if err != nil {
				return err
			}
			hint := ""
			if s.panel != "" && !claudeui.HasPanel(rows) {
				hint = "; the diff panel did not open: check file checkpointing is on and the panel was not closed with /diff"
			}
			return fmt.Errorf("after %s: %s%s", timeout, detail, hint)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
