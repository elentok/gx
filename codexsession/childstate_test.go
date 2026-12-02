package codexsession

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadChildState(t *testing.T) {
	base := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	at := func(min int) time.Time { return base.Add(time.Duration(min) * time.Minute) }
	line := func(ordinal, min int, kind, payload string) string {
		return fmt.Sprintf(`{"timestamp":%q,"ordinal":%d,"type":%q,"payload":%s}`,
			at(min).Format(time.RFC3339), ordinal, kind, payload)
	}
	event := func(ordinal, min int, payload string) string { return line(ordinal, min, "event_msg", payload) }
	started := func(ordinal, min int) string { return event(ordinal, min, `{"type":"task_started"}`) }
	complete := func(ordinal, min int) string { return event(ordinal, min, `{"type":"task_complete"}`) }
	call := line(11, 2, "response_item", `{"type":"function_call","name":"exec_command","call_id":"c1"}`)

	tests := []struct {
		name  string
		lines []string
		want  ChildState
	}{
		{"running", []string{started(10, 1), call}, ChildState{Turn: ChildTurnRunning, LastCallAt: at(2)}},
		{"ended", []string{started(10, 1), complete(11, 3)}, ChildState{Turn: ChildTurnEnded, EndedAt: at(3)}},
		{
			"stopped",
			[]string{started(10, 1), event(11, 3, `{"type":"turn_aborted","reason":"interrupted"}`)},
			ChildState{Turn: ChildTurnStopped, EndedAt: at(3)},
		},
		{"a later start reopens", []string{started(10, 1), complete(11, 3), started(12, 4)}, ChildState{Turn: ChildTurnRunning}},
		{"inherited lines are ignored", []string{started(1, 1), complete(2, 2)}, ChildState{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "child.jsonl")
			if err := os.WriteFile(path, []byte(strings.Join(tt.lines, "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := ReadChildState(path, 10)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
