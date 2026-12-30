package deliver_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript"
)

// withLongFiles is command followed by the block of 10 files whose names are
// 200 bytes long, as a prompt with files is typed.
func withLongFiles(command string) string {
	block := transcript.AttachedFilesHeader
	for i := range 10 {
		block += fmt.Sprintf("\n/sessions/s/files/%d/%d-%s.txt", i, i, strings.Repeat("n", 194))
	}
	return command + "\n\n" + block
}

// firstPrompt is the content of the first user record under home, or "".
func firstPrompt(home, conv string) string {
	paths, _ := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", conv+".jsonl"))
	for _, path := range paths {
		data, _ := os.ReadFile(path)
		for line := range strings.Lines(string(data)) {
			var rec struct {
				Type    string `json:"type"`
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			}
			if json.Unmarshal([]byte(line), &rec) == nil && rec.Type == "user" {
				return rec.Message.Content
			}
		}
	}
	return ""
}

// holdClaude holds the TUI claude fake under a Claude holder, which types a
// command apart from its paste, and returns a Target on it and claude's home.
func holdClaude(t *testing.T, conv string) (*deliver.Target, string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir, home := testutil.ShortDir(t), t.TempDir()
	env := []string{
		"HOME=" + home, "CLAUDE_CONFIG_DIR=", agentfake.TUIEnv + "=1",
		holder.HolderOwnerEnv + "=" + strconv.Itoa(os.Getpid()),
	}
	done := make(chan error, 1)
	go func() {
		done <- holder.RunHarnessHolder(dir, harness.Claude, holder.HolderOptions{Env: env},
			[]string{exe, "--session-id", conv, "--permission-mode", "auto", "--settings", `{"tui":"default"}`})
	}()
	var c *holder.HolderClient
	waitFor(t, "holder.sock", func() bool { c, err = holder.DialHolder(dir); return err == nil })
	t.Cleanup(func() {
		_ = c.Stop()
		<-done
	})
	typing := harness.ClaudeTypingIn(env)
	waitFor(t, "an empty input box", func() bool {
		rows, err := c.StyledScreen()
		return err == nil && typing.InputIsEmpty(rows) == harness.InputEmpty
	})
	return &deliver.Target{
		C: c, Typing: typing,
		IO: harness.TypingIO{
			Rows:     func() ([]string, error) { rows, _, err := c.Screen(0); return rows, err },
			SendKeys: c.SendKeys,
			Session:  conv,
		},
		Start: func(timeout time.Duration) (bool, error) {
			return polled(timeout, func() bool { return firstPrompt(home, conv) != "" }), nil
		},
	}, home
}

// polled reports whether cond held within timeout.
func polled(timeout time.Duration, cond func() bool) bool {
	tick, end := time.NewTicker(10*time.Millisecond), time.After(timeout)
	defer tick.Stop()
	for !cond() {
		select {
		case <-end:
			return false
		case <-tick.C:
		}
	}
	return true
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	if !polled(10*time.Second, cond) {
		t.Fatalf("timed out waiting for %s", what)
	}
}

func TestSlashHolder_ClaudeCommandWithLongFileNamesArrivesAsACommand(t *testing.T) {
	for name, args := range map[string]string{"with arguments": "gx:epic/01", "without arguments": ""} {
		t.Run(name, func(t *testing.T) {
			conv := agentfake.NewConversationID(t)
			target, home := holdClaude(t, conv)
			text := withLongFiles(strings.TrimSpace("/my-skill " + args))
			if err := deliver.Deliver(target, text, deliver.PolicyFor(text)); err != nil {
				t.Fatal(err)
			}
			got := firstPrompt(home, conv)
			if !strings.Contains(got, "<command-name>/my-skill</command-name>") || strings.Contains(got, "<pasted_content>") {
				t.Errorf("record = %q, want a command record", got)
			}
			// The name, and the space before arguments, are keys; the rest is one paste.
			head := "/my-skill"
			if args != "" {
				head += " "
			}
			typed, err := os.ReadFile(agentfake.TUIInputPath(home, conv))
			if err != nil {
				t.Fatal(err)
			}
			rest := strings.TrimPrefix(text, head)
			keys, pasted, _ := strings.Cut(string(typed), agentfake.PasteStart)
			pasted, after, _ := strings.Cut(pasted, agentfake.PasteEnd)
			if keys != head || strings.ReplaceAll(pasted, "\r", "\n") != rest || after != "\r" {
				t.Errorf("typed keys %q, paste %q, then %q", keys, pasted, after)
			}
		})
	}
}

func TestSlashHolder_CodexSkillWithLongFileNamesIsOnePaste(t *testing.T) {
	for name, args := range map[string]string{"with arguments": "gx:epic/01", "without arguments": ""} {
		t.Run(name, func(t *testing.T) {
			h := holdInput(t)
			typing, err := harness.LookupTyping(harness.Codex)
			if err != nil {
				t.Fatal(err)
			}
			text := withLongFiles(strings.TrimSpace("$my-skill " + args))
			if err := deliver.Deliver(h.target(t, typing), text, deliver.PolicyFor(text)); err != nil {
				t.Fatal(err)
			}
			h.waitSubmitted(fmt.Sprintf("%q\n", agentfake.PasteStart+text+agentfake.PasteEnd))
		})
	}
}

func slashPolicy(text string, extra *[]claudeui.NudgeDecision) deliver.Policy {
	p := deliver.PolicyFor(text)
	p.Slash.Settle = 300 * time.Millisecond
	p.Slash.Gap = 300 * time.Millisecond
	p.Report = func(d claudeui.NudgeDecision) { *extra = append(*extra, d) }
	return p
}

func TestSlashHolder_SwallowedFirstEnterLandsWithOneExtraEnter(t *testing.T) {
	h := holdInput(t)
	h.Control(agentfake.Control{Action: agentfake.ActionSwallowEnter})
	var extra []claudeui.NudgeDecision
	if err := deliver.Deliver(h.target(t, harness.ClaudeTyping()), "/local", slashPolicy("/local", &extra)); err != nil {
		t.Fatal(err)
	}
	h.waitSubmitted("\"/local\"\n")
	if len(extra) != 1 {
		t.Errorf("extra Enters = %v, want one", extra)
	}
}

func TestSlashHolder_TurnStartEndsTheSendAtOnce(t *testing.T) {
	h := holdInput(t)
	var extra []claudeui.NudgeDecision
	if err := deliver.Deliver(h.target(t, harness.ClaudeTyping()), "/clear", slashPolicy("/clear", &extra)); err != nil {
		t.Fatal(err)
	}
	h.waitSubmitted("\"/clear\"\n")
	if len(extra) != 0 {
		t.Errorf("extra Enters = %v, want none", extra)
	}
}
