package tickets

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/tickets/schema"
)

var summaryNow = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

const earlierSummaries = `## Iteration summaries

### old-session — 2026-01-01T00:00:00Z — agent

- Did: first
- Went wrong: Nothing
- Decisions: none
- Left: nothing
- Red-first: yes: first_test.go:1: got 0, want 1

### gx — 2026-01-01T01:00:00Z — gx

- Did: relaunched
- Went wrong: Nothing
- Decisions: none
- Left: nothing`

func newSummaryTicket(t *testing.T, extra string) string {
	t.Helper()
	_, issuesDir := newAddEpic(t)
	path := filepath.Join(issuesDir, "01-work.md")
	cmdtest.WriteTicket(t, path, "01", "claimed", "implement")
	if extra != "" {
		raw := readFile(t, path)
		if err := os.WriteFile(path, []byte(raw+"\n"+extra+"\n"), 0644); err != nil {
			t.Fatalf("write ticket: %v", err)
		}
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func summaryArgs(path string, extra ...string) []string {
	return append([]string{
		"tickets", "summary", "add", path,
		"--did", "- built it", "--went-wrong", "Nothing", "--decisions", "kept it small",
		"--left", "nothing", "--red-first", summaryRedFirst,
	}, extra...)
}

const summaryRedFirst = "yes: work_test.go:12: got 1, want 2"

func summaryDeps(t *testing.T, stdout *bytes.Buffer, env map[string]string) Deps {
	t.Helper()
	d := testDeps(t, stdout, bytes.NewBuffer(nil), nil)
	d.Getenv = func(key string) string { return env[key] }
	d.Now = func() time.Time { return summaryNow }
	return d
}

func TestSummaryAdd_AppendsAfterEarlierEntries(t *testing.T) {
	t.Parallel()
	path := newSummaryTicket(t, earlierSummaries)
	var stdout bytes.Buffer
	d := summaryDeps(t, &stdout, map[string]string{"CLAUDE_CODE_SESSION_ID": "sess-1"})

	if err := execute(t, summaryArgs(path), d); err != nil {
		t.Fatalf("summary add: %v", err)
	}

	raw := readFile(t, path)
	if strings.Contains(raw, "Overrun") {
		t.Errorf("entry without --overrun has the bullet:\n%s", raw)
	}
	// A cause may mention "none" after its first word.
	withCause := newSummaryTicket(t, "")
	if err := execute(t, summaryArgs(withCause, "--overrun", " read the spec, none of it needed "), d); err != nil {
		t.Fatalf("summary add --overrun: %v", err)
	}
	if got := readFile(t, withCause); !strings.Contains(got, "\n- Overrun: read the spec, none of it needed\n") {
		t.Errorf("no Overrun bullet:\n%s", got)
	}
	if !strings.Contains(raw, earlierSummaries+"\n\n### sess-1 — ") {
		t.Fatalf("earlier entries changed:\n%s", raw)
	}
	entries := schema.ParseIterationSummaries(schema.ParseBody(raw))
	if len(entries) != 3 {
		t.Fatalf("entries = %d, want 3:\n%s", len(entries), raw)
	}
	want := schema.IterationSummary{
		SessionID: "sess-1", Time: summaryNow, Label: "agent",
		Did: "- built it", WentWrong: "Nothing", Decisions: "kept it small", Left: "nothing", RedFirst: summaryRedFirst,
	}
	if entries[2] != want {
		t.Errorf("entry = %+v, want %+v", entries[2], want)
	}
	if err := checkNewestRedFirst(path, schema.ParseBody(raw)); err != nil {
		t.Errorf("checkNewestRedFirst: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); !strings.HasSuffix(got, "widget-epic/01") {
		t.Errorf("stdout = %q, want the ticket address", got)
	}
}

func TestSummaryAdd_SessionID(t *testing.T) {
	t.Parallel()
	both := map[string]string{"CLAUDE_CODE_SESSION_ID": "claude-1", "CODEX_THREAD_ID": "codex-1"}
	inGX := map[string]string{"CLAUDE_CODE_SESSION_ID": "claude-1", "CODEX_THREAD_ID": "codex-1", holder.AgentSessionEnv: "gx-1"}
	cases := []struct {
		name string
		env  map[string]string
		args []string
		want string
	}{
		{"claude", map[string]string{"CLAUDE_CODE_SESSION_ID": "claude-1"}, nil, "claude-1"},
		{"codex", map[string]string{"CODEX_THREAD_ID": "codex-1"}, nil, "codex-1"},
		{"both, gx session harness", inGX, nil, "codex-1"},
		{"flag", nil, []string{"--session-id", "mine"}, "mine"},
		{"flag over both", both, []string{"--session-id", "mine"}, "mine"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := newSummaryTicket(t, "")
			d := summaryDeps(t, &bytes.Buffer{}, tc.env)
			d.ReadSessionHarness = func(string) (string, error) { return "codex", nil }

			if err := execute(t, summaryArgs(path, tc.args...), d); err != nil {
				t.Fatalf("summary add: %v", err)
			}

			entries := schema.ParseIterationSummaries(schema.ParseBody(readFile(t, path)))
			if len(entries) != 1 || entries[0].SessionID != tc.want {
				t.Errorf("entries = %+v, want one from %q", entries, tc.want)
			}
		})
	}
}

func TestSummaryAdd_Refusals(t *testing.T) {
	t.Parallel()
	claude := map[string]string{"CLAUDE_CODE_SESSION_ID": "claude-1"}
	// replace returns the full args with flag's value swapped.
	replace := func(flag, value string) func(string) []string {
		return func(path string) []string {
			args := summaryArgs(path)
			args[slices.Index(args, flag)+1] = value
			return args
		}
	}
	plain := func(path string) []string { return summaryArgs(path) }
	// Every refusal of a Red-first value names the accepted forms.
	forms := []string{"--red-first", "yes: <the failing assertion line>", "no: <reason>", "n/a: <reason>"}
	notRed := func(quote string) func(string) []string { return replace("--red-first", "yes: "+quote) }
	overrun := func(value string) func(string) []string {
		return func(p string) []string { return summaryArgs(p, "--overrun", value) }
	}
	noCause := []string{"--overrun", "what cost the extra tokens"}
	cases := []struct {
		name  string
		env   map[string]string
		args  func(string) []string
		wants []string
	}{
		{"blank overrun", claude, overrun("  "), noCause},
		{"overrun nothing", claude, overrun("Nothing beyond the choices"), noCause},
		{"overrun none", claude, overrun("none."), noCause},
		{"overrun n/a", claude, overrun("N/A: small ticket"), noCause},
		{"no session id", nil, plain, []string{"CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID", "--session-id"}},
		{"ambiguous session id", map[string]string{"CLAUDE_CODE_SESSION_ID": "a", "CODEX_THREAD_ID": "b"}, plain,
			[]string{"CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID", "--session-id"}},
		{"blank --session-id", claude, func(p string) []string { return summaryArgs(p, "--session-id", " ") }, []string{"--session-id"}},
		{"unknown red-first", claude, replace("--red-first", "maybe"), forms},
		{"red-first without reason", claude, replace("--red-first", "no: "), forms},
		{"bare yes", claude, replace("--red-first", "yes"), forms},
		{"yes without a quote", claude, replace("--red-first", "yes: "), forms},
		{"blank bullet", claude, replace("--left", "  "), []string{"--left"}},
		{"missing red-first", claude, func(p string) []string {
			args := summaryArgs(p)
			return args[:slices.Index(args, "--red-first")]
		}, []string{"red-first"}},
	}
	for _, quote := range []string{
		"FAIL ./cmd [Build Failed]", "FAIL ./cmd [setup failed]", "a_test.go:3: undefined: foo", "Compile error in a_test.go",
		"no non-test Go files in /x", "panic: test timed out after 1m0s", "Error: Test timed out in 5000ms.",
		"Test timeout of 30000ms exceeded.", "Error: Cannot find module './x'", "Failed to resolve import \"./x\"",
	} {
		cases = append(cases, cases[0])
		cases[len(cases)-1].name, cases[len(cases)-1].args, cases[len(cases)-1].wants = "not red: "+quote, notRed(quote), forms
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := newSummaryTicket(t, earlierSummaries)
			before := readFile(t, path)

			err := execute(t, tc.args(path), summaryDeps(t, &bytes.Buffer{}, tc.env))

			if err == nil {
				t.Fatal("want a refusal")
			}
			for _, want := range tc.wants {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not name %q", err, want)
				}
			}
			if after := readFile(t, path); after != before {
				t.Errorf("ticket changed:\n%s", after)
			}
		})
	}
}

func TestSummaryAdd_RedFirstAccepted(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"yes: mostly", "yes: a_test.go:9: timeout = 0, want 5s", "yes: wait_test.go:41: no ticket.changed event within 30s: context deadline exceeded", "no: docs only", "n/a: no tests"} {
		path := newSummaryTicket(t, "")
		args := summaryArgs(path)
		args[slices.Index(args, "--red-first")+1] = value

		err := execute(t, args, summaryDeps(t, &bytes.Buffer{}, map[string]string{"CODEX_THREAD_ID": "c"}))

		if err := errors.Join(err, checkNewestRedFirst(path, schema.ParseBody(readFile(t, path)))); err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		if got := schema.ParseIterationSummaries(schema.ParseBody(readFile(t, path))); len(got) != 1 || got[0].RedFirst != value {
			t.Errorf("%q: entries = %+v", value, got)
		}
	}
}

func TestSummaryAdd_RedFirstNoNeedsAllowedCase(t *testing.T) {
	t.Parallel()
	seams := "## Test seams\n\n- `runX` in x_test.go"
	for _, c := range []struct{ extra, redFirst string }{
		{seams, "no: code was edited before tests were run"}, {seams, "no: interrupted, not run"}, {seams, "no: Premise rejected: x"},
		{seams, "no: test-only change"}, {seams, "n/a: no code"}, {"## Test seams\n\nNone — docs", "no: ordering"}, {"", "no: ordering"},
	} {
		args := summaryArgs(newSummaryTicket(t, c.extra))
		args[len(args)-1] = c.redFirst
		err := execute(t, args, summaryDeps(t, &bytes.Buffer{}, map[string]string{"CLAUDE_CODE_SESSION_ID": "s"}))
		if refused := strings.Contains(c.redFirst, "edited"); refused != (err != nil && strings.Contains(err.Error(), "gx-tdd")) || !refused && err != nil {
			t.Errorf("%q: err = %v", c.redFirst, err)
		}
	}
}
