// Package launchnotes_test holds launch-note tests apart from server/recovery,
// which is at its test-line limit.
package launchnotes_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

func TestNoAnswerNote(t *testing.T) {
	t.Parallel()
	question := func(block string) ticketlog.LogEvent {
		return ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "Keep the route?", Handoff: "h", Block: block}
	}
	resumed := ticketlog.LogEvent{Type: ticketlog.EventPauseClosed, Question: 1, Reason: "resumed"}
	options := "type: options\nrecommended: server\noptions:\n  - id: close\n    label: Close it\n  - id: server\n    label: Test at server level\n"
	for name, tc := range map[string]struct {
		events []ticketlog.LogEvent
		want   []string
		not    string
	}{
		"recommended option": {
			events: []ticketlog.LogEvent{question(options), resumed},
			want:   []string{"Keep the route?", "no answer", "`server` (Test at server level)", "default"},
			not:    "gx tickets ask",
		},
		"recommended yes-no": {
			events: []ticketlog.LogEvent{question("type: yes-no\nrecommended: no\nno: I leave it.\n"), resumed},
			want:   []string{"no answer", "`no` (I leave it.)"},
			not:    "gx tickets ask",
		},
		"no recommended": {
			events: []ticketlog.LogEvent{question(""), resumed},
			want:   []string{"Keep the route?", "no answer", "gx tickets ask"},
		},
		"answered": {
			events: []ticketlog.LogEvent{question(options), {Type: ticketlog.EventPauseAnswer, Question: 1, Choice: "close"}},
		},
		"closed for another reason": {
			events: []ticketlog.LogEvent{question(options), {Type: ticketlog.EventPauseClosed, Question: 1, Reason: "adopted"}},
		},
		"resumed gx pause": {
			events: []ticketlog.LogEvent{{Type: ticketlog.EventPauseQuestion, By: "gx", Summary: "zero commit"}, resumed},
		},
		"open":        {events: []ticketlog.LogEvent{question(options)}},
		"no question": {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "01-t.md")
			if err := os.WriteFile(path, []byte("---\nid: \"01\"\n---\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, ev := range tc.events {
				if _, err := ticketlog.AppendLog(path, ev); err != nil {
					t.Fatal(err)
				}
			}
			got := recovery.NoAnswerNote(tickets.Ticket{Path: path})
			if len(tc.want) == 0 && got != "" {
				t.Errorf("note = %q, want none", got)
			}
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("note lacks %q:\n%s", want, got)
				}
			}
			if tc.not != "" && strings.Contains(got, tc.not) {
				t.Errorf("note has %q:\n%s", tc.not, got)
			}
		})
	}
}
