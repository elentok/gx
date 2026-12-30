package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"os"
	"strings"
	"testing"
)

func TestTUIClaude_ChatKnobMakesAPlainPromptAChatTurn(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	path := f.transcriptPath()
	f.writeWorkerConfig(WorkerConfig{Chat: true})

	f.typeLine("hello there")
	f.waitStatus(StatusBusy, "")
	f.waitStatus(StatusIdle, "")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"type":"user"`) || !strings.Contains(lines[0], "hello there") ||
		!strings.Contains(lines[1], `"type":"assistant"`) || !strings.Contains(lines[1], chatReply) {
		t.Fatalf("transcript = %q", raw)
	}
}

func TestTUIClaude_ArmedChatTurnWritesThePersonMessageFirst(t *testing.T) {
	cases := []struct {
		name  string
		armed Control
		want  []string
	}{
		{"reply", Control{Reply: "armed reply"}, []string{"hello there", "armed reply"}},
		{"script", Control{Run: "true"}, []string{"hello there"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := startTUIFake(t, tuiLaunchArgs)
			path := f.transcriptPath()
			f.writeWorkerConfig(WorkerConfig{Chat: true})
			c.armed.Action, c.armed.Message = ActionArmPrompt, "hello"
			f.control(c.armed)

			f.typeLine("hello there")
			// An armed turn can be over before a poll sees it busy.
			var raw []byte
			var lines []string
			f.waitFor("the armed turn's transcript lines", func() bool {
				raw, _ = os.ReadFile(path)
				lines = strings.FieldsFunc(string(raw), func(r rune) bool { return r == '\n' })
				return len(lines) >= len(c.want)
			})
			f.waitStatus(StatusIdle, "")
			if len(lines) != len(c.want) || !strings.Contains(lines[0], `"type":"user"`) {
				t.Fatalf("transcript = %q, want the lines %q", raw, c.want)
			}
			for i, want := range c.want {
				if !strings.Contains(lines[i], want) {
					t.Errorf("line %d = %q, want %q", i, lines[i], want)
				}
			}
		})
	}
}
