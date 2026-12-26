package ticketsflow

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/ticketlog"
)

func TestFinish_OnlyAnUnreachableStateNeedsNoResult(t *testing.T) {
	for name, tc := range map[string]struct {
		mark    string
		refused bool
	}{
		"unreachable": {mark: ` data-mock-unreachable="true"`},
		"reachable":   {refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newHandOverFixture(t)
			writeTicketFile(t, f.mock, readFile(t, f.mock)+
				`<div data-mock-state="open"><b data-mock-part="pill"></b><i data-mock-part="strip"></i></div>`+
				`<div data-mock-state="open" data-mock-left-out="strip"`+tc.mark+` hidden></div>`)
			writeTicketFile(t, f.orig, strings.Replace(readFile(t, f.orig), "parts: pill, strip",
				"parts: pill\n- `"+f.mock+"`, open, 390px, parts: pill", 1))
			writeTicketFile(t, f.target, readFile(t, f.target)+
				"\n## Mock check\n\n- `"+f.mock+"`, open, 390px, parts: strip\n")
			wt := filepath.Join(t.TempDir(), "wt")
			testutil.GitOutput(t, f.cwd, "worktree", "add", "-b", "ralph-loop/epic-item-02", wt)

			err := f.finish(t)
			refused := err != nil && strings.Contains(err.Error(), "not checked")
			if refused != tc.refused {
				t.Fatalf("finish = %v, want refused %v", err, tc.refused)
			}
		})
	}
}

func TestFinish_WhatThePersonRemovedOnAnotherTicketNeedsNoResult(t *testing.T) {
	for name, tc := range map[string]struct {
		unit    string
		refused bool
	}{
		"the part with no result": {unit: "down | strip"},
		"the whole state":         {unit: "down"},
		"another part":            {unit: "down | badge", refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newHandOverFixture(t)
			q, err := ticketlog.AppendLog(f.target, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "remove?", Handoff: "h", Block: "type: yes-no\nunit: " + tc.unit + "\n"})
			if err != nil {
				t.Fatal(err)
			}
			_, err = ticketlog.AppendLog(f.target, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, By: ticketlog.SourceWeb, Summary: "answer", Question: q.Seq, Source: ticketlog.SourceWeb, Choice: "yes"})
			if err != nil {
				t.Fatal(err)
			}
			wt := filepath.Join(t.TempDir(), "wt")
			testutil.GitOutput(t, f.cwd, "worktree", "add", "-b", "ralph-loop/epic-item-02", wt)

			err = f.finish(t)
			refused := err != nil && strings.Contains(err.Error(), "not checked")
			if refused != tc.refused || (!tc.refused && err != nil) {
				t.Fatalf("finish = %v, want refused %v", err, tc.refused)
			}
		})
	}
}

func TestFinish_TerminalPartTheMockCannotShow(t *testing.T) {
	for name, tc := range map[string]struct {
		part    string // "pill" the mock holds, "badge" it lacks
		flags   []string
		refused bool
	}{
		"broken and marked":  {part: "pill", flags: []string{"--unshowable"}},
		"lacking and marked": {part: "badge", flags: []string{"--unshowable"}},
		"unmarked":           {part: "pill", refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newHandOverFixture(t)
			writeTicketFile(t, f.orig, strings.Replace(readFile(t, f.orig), "parts: pill, strip", "parts: "+tc.part, 1))
			wt := filepath.Join(t.TempDir(), "wt")
			testutil.GitOutput(t, f.cwd, "worktree", "add", "-b", "ralph-loop/epic-item-02", wt)
			args := append([]string{"tickets", "mock", "add", "mine:epic/02", "--terminal", "--mock", f.mock,
				"--state", "down", "--width", "390", "--part", tc.part, "--verdict", "unchecked", "--note", "broken"}, tc.flags...)
			if _, err := runIn(t, wt, args...); err != nil {
				t.Fatalf("mock add: %v", err)
			}

			err := f.finish(t)

			refused := err != nil && strings.Contains(err.Error(), "not checked")
			if refused != tc.refused || (!tc.refused && err != nil) {
				t.Fatalf("finish = %v, want refused %v", err, tc.refused)
			}
		})
	}
}

func TestFinish_EveryStateFailedAndUnapprovedFinishes(t *testing.T) {
	// The fixture's one approval names border-radius, so the gap fail has none.
	for name, tc := range map[string]struct {
		change func(body string) string
		want   string // "" finishes
	}{
		"failed and unapproved": {change: func(b string) string { return b }},
		"unchecked": {
			change: func(b string) string { return strings.Replace(b, "| fail |", "| unchecked |", 1) },
			want:   "down 390px part pill: unchecked",
		},
		"unshowable": {change: func(b string) string {
			for line := range strings.Lines(b) {
				if r, ok := mockresults.ParseLine(line); ok && r.Verdict == "fail" {
					r.Verdict, r.Note = "unchecked", "the mock part is missing"
					return strings.Replace(b, strings.TrimSuffix(line, "\n"), r.Line(), 1)
				}
			}
			return b
		}},
		"stale": {
			change: func(b string) string { return strings.Replace(b, "web:", "web:old", 1) },
			want:   "down 390px part pill: stale result",
		},
		"no result": {
			change: func(b string) string { return strings.Replace(b, "parts: pill", "parts: pill, strip", 1) },
			want:   "down 390px part strip: no result",
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newHandOverFixture(t)
			body := strings.Replace(readFile(t, f.orig), "parts: pill, strip", "parts: pill", 1)
			body = strings.Replace(body, "pill border-radius", "pill gap", 1)
			writeTicketFile(t, f.orig, tc.change(body))
			wt := filepath.Join(t.TempDir(), "wt")
			testutil.GitOutput(t, f.cwd, "worktree", "add", "-b", "ralph-loop/epic-item-02", wt)

			err := f.finish(t)
			if tc.want == "" && err != nil {
				t.Fatalf("finish = %v, want success", err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), "not checked") || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("finish = %v, want a refusal naming %q", err, tc.want)
			}
		})
	}
}
