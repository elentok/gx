package evolve

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

func inputsFixture(t *testing.T) *evolveFixture {
	t.Helper()
	f := newEvolveFixture(t, config.EvolveContributor, false, "")
	issues := filepath.Join(f.epic, "issues")
	write := func(name, fm string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(issues, name), []byte("---\n"+fm+"---\nBody.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 01 (from the base fixture) has no metrics and is the slow-baseline-free one.
	write("01-a.md", "id: \"01\"\nstatus: done\ntype: implement\nexpected_context_window: 40000\nactual_context_window: 150000\nelapsed_time: 100\nactual_cost: 1.5\nsession_ids: [s1]\n")
	write("02-b.md", "id: \"02\"\nstatus: done\ntype: implement\nexpected_context_window: 40000\nactual_context_window: 30000\nelapsed_time: 100\nactual_cost: 1\nsession_ids: [s2]\n")
	write("03-c.md", "id: \"03\"\nstatus: paused\npause_reason: merge-error\ntype: implement\nexpected_context_window: 40000\nactual_context_window: 30000\nelapsed_time: 900\nactual_cost: 2\nsession_ids: [s3]\n")
	write("04-d.md", "id: \"04\"\nstatus: done\ntype: implement\nactual_context_window: 1\nelapsed_time: 100\nactual_cost: 1\n")
	write("05-review.md", "id: \"05\"\nstatus: done\ntype: code-review\nactual_context_window: 1\nelapsed_time: 100\nactual_cost: 1\n")
	write("06-fix.md", "id: \"06\"\nstatus: done\ntype: implement\nparent: \"05\"\nactual_context_window: 1\nelapsed_time: 100\nactual_cost: 1\n")
	write("07-nometrics.md", "id: \"07\"\nstatus: done\ntype: implement\n")

	scratch := filepath.Dir(f.epic)
	for _, ev := range []runlog.Event{
		{Type: "iteration-started", Ticket: "02", AgentSession: "s2"},
		{Type: "iteration-started", Ticket: "02", AgentSession: "s2b"},
		{Type: "nudged", Ticket: "02"},
		{Type: "conflict-hit", Ticket: "04", AgentSession: "merge-1"},
		{Type: "conflict-resolved", Ticket: "04", AgentSession: "res-1"},
		{Type: "recovery-applied", Ticket: "07", Kind: "zero-commit"},
		{Type: "deadlocked", Kind: "all-paused"},
	} {
		if err := runlog.AppendEvent(scratch, "epic", ev); err != nil {
			t.Fatal(err)
		}
	}
	f.env.merged = func(string, tickets.Epic) (map[string]bool, error) { return map[string]bool{"01": true}, nil }
	return f
}

func TestEvolveInputs_MergedColumnOfARenamedEpic(t *testing.T) {
	t.Parallel()
	f := newEvolveFixture(t, config.EvolveContributor, false, "branch_name: old\n")
	repo := testutil.TempRepo(t)
	testutil.MustGitExported(t, repo, "checkout", "-q", "-b", "old")
	testutil.WriteFile(t, repo, "a.txt", "a\n")
	testutil.CommitAll(t, repo, "work\n\nRalph-Loop-Ticket: old/01")
	pj := fmt.Sprintf(`{"repo": %q}`, repo)
	if err := os.WriteFile(filepath.Join(f.env.storePath, "proj", "project.json"), []byte(pj), 0o644); err != nil {
		t.Fatal(err)
	}
	f.env.merged = defaultMerged(f.env.storePath)

	var out bytes.Buffer
	if err := runEvolveInputs(f.env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 1 || !table.Rows[0].Merged {
		t.Errorf("rows = %+v, want ticket 01 merged", table.Rows)
	}
}

func TestEvolveInputs_MapTableIgnoresMarkedRecords(t *testing.T) {
	t.Parallel()
	f := mapFixture(t)
	f.env.convDir = t.TempDir()
	saveConv(t, f.env.convDir, "c5", "proj:epic/05", rounds(1), "q1?", "q2?")
	// Rows of equal severity come out in no fixed order, and DigestDir is per run.
	run := func() InputsTable {
		table := runMapInputs(t, f)
		slices.SortFunc(table.Rows, func(a, b InputsRow) int { return strings.Compare(a.ID, b.ID) })
		table.DigestDir = ""
		return table
	}
	without := run()

	// Read as a normal record, this one would add rounds, a many-rounds flag and Huh items.
	marked := conversations.Record{ID: "cm", Ticket: "proj:epic/01", Kind: conversations.KindSession, Grilling: rounds(5)}
	if err := conversations.Save(f.env.convDir, marked); err != nil {
		t.Fatal(err)
	}
	if err := conversations.AppendHuh(f.env.convDir, "cm", []conversations.HuhItem{{Question: "q9?", MessageID: "cma", At: time.Now()}}); err != nil {
		t.Fatal(err)
	}

	if with := run(); !reflect.DeepEqual(with, without) {
		t.Errorf("table with a marked record = %+v, want %+v", with, without)
	}
}

func TestEvolveInputs_FlagsAndSeverityOrder(t *testing.T) {
	t.Parallel()
	f := inputsFixture(t)
	var out bytes.Buffer
	if err := runEvolveInputs(f.env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	rows := map[string]InputsRow{}
	var order []int
	for _, r := range table.Rows {
		rows[r.ID] = r
		order = append(order, r.Severity)
	}
	if len(table.Rows) != 7 {
		t.Fatalf("rows = %d, want 7", len(table.Rows))
	}
	if !slices.IsSortedFunc(order, func(a, b int) int { return b - a }) {
		t.Errorf("severities not descending: %v", order)
	}
	if table.Deadlocks != 1 {
		t.Errorf("deadlocks = %d", table.Deadlocks)
	}

	want := map[string][]string{
		"01": {"context-overrun"},
		"02": {"relaunch", "nudge"},
		"03": {"paused-repair", "slow"},
		"04": {"conflict-hit"},
		"05": {"has-fix-tickets"},
		"06": {},
		"07": {"recovery", "metrics-missing"},
	}
	for id, flags := range want {
		if got := rows[id].Flags; !reflect.DeepEqual(got, flags) {
			t.Errorf("ticket %s flags = %v, want %v", id, got, flags)
		}
	}
	for id, s := range map[string]int{"01": 1, "02": 0, "03": 3, "04": 2, "07": 3} {
		if rows[id].Severity != s {
			t.Errorf("ticket %s severity = %d, want %d", id, rows[id].Severity, s)
		}
	}
	if !rows["01"].Merged || rows["02"].Merged {
		t.Errorf("merged = %v/%v", rows["01"].Merged, rows["02"].Merged)
	}
	if got := rows["04"].ConflictSessions; !reflect.DeepEqual(got, []string{"merge-1", "res-1"}) {
		t.Errorf("conflict sessions = %v", got)
	}
	if got := rows["02"].Sessions; !reflect.DeepEqual(got, []string{"s2", "s2b"}) {
		t.Errorf("sessions = %v", got)
	}
	if rows["06"].Parent != "05" || !reflect.DeepEqual(rows["05"].FixTickets, []string{"06"}) {
		t.Errorf("parent/fix edges wrong: %+v %+v", rows["06"], rows["05"])
	}
}

func TestEvolveInputs_HuhAnswerFlagsAndCounts(t *testing.T) {
	t.Parallel()
	f := inputsFixture(t)
	log := `{"seq":1,"ts":"2026-01-01T00:00:00Z","type":"pause.question","by":"agent","handoff":"h","summary":"Which one?"}` + "\n" +
		`{"seq":2,"ts":"2026-01-01T00:00:01Z","type":"pause.answer","question":1,"huh":true}` + "\n"
	if err := os.WriteFile(ticketlog.LogPath(filepath.Join(f.epic, "issues", "02-b.md")), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runEvolveInputs(f.env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	for _, r := range table.Rows {
		switch r.ID {
		case "02":
			if r.Events["huh"] != 1 || !slices.Contains(r.Flags, "huh") {
				t.Errorf("ticket 02 huh count/flags = %d/%v", r.Events["huh"], r.Flags)
			}
		default:
			if _, ok := r.Events["huh"]; ok || slices.Contains(r.Flags, "huh") {
				t.Errorf("ticket %s carries huh: %v %v", r.ID, r.Events, r.Flags)
			}
		}
	}
}

func TestEvolveInputs_RateLimitWaitLeavesTheSlowFlag(t *testing.T) {
	t.Parallel()
	f := inputsFixture(t)
	for id, sessions := range map[string]string{"09": "[s9]", "10": "[s10]", "11": "[s11a, s11b]", "12": "[s12]"} {
		body := "---\nid: \"" + id + "\"\nstatus: done\ntype: implement\nactual_context_window: 1\nelapsed_time: 5000\nactual_cost: 1\nsession_ids: " + sessions + "\n---\nBody.\n"
		if err := os.WriteFile(filepath.Join(f.epic, "issues", id+"-w.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scratch := filepath.Dir(f.epic)
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, ev := range []runlog.Event{
		// Covers the excess: not slow.
		{Type: "resumed", Ticket: "09", AgentSession: "s9", WaitedSeconds: 4900},
		// Still over twice the median after the subtraction.
		{Type: "resumed", Ticket: "10", AgentSession: "s10", WaitedSeconds: 1000},
		// A wait of an earlier session is ignored.
		{Type: "resumed", Ticket: "11", AgentSession: "s11a", WaitedSeconds: 4900},
		// A hold cut off before it logged resumed: the span to the next pause.
		{Time: at, Type: "paused-rate-limit", Ticket: "12", AgentSession: "s12"},
		{Time: at.Add(4900 * time.Second), Type: "paused-rate-limit", Ticket: "12", AgentSession: "s12"},
	} {
		if err := runlog.AppendEvent(scratch, "epic", ev); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := runEvolveInputs(f.env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	// The median counts adjusted values: raw ones would give 500.
	if table.MedianElapsedSeconds != 100 {
		t.Errorf("median = %d, want 100", table.MedianElapsedSeconds)
	}
	type want struct {
		slow bool
		wait int
	}
	for id, w := range map[string]want{"09": {false, 4900}, "10": {true, 1000}, "11": {true, 0}, "12": {false, 4900}} {
		for _, r := range table.Rows {
			if r.ID != id {
				continue
			}
			if got := slices.Contains(r.Flags, "slow"); got != w.slow {
				t.Errorf("ticket %s slow = %v, want %v", id, got, w.slow)
			}
			if r.RateLimitWaitSeconds != w.wait || r.ElapsedSeconds != 5000 {
				t.Errorf("ticket %s wait/elapsed = %d/%d, want %d/5000", id, r.RateLimitWaitSeconds, r.ElapsedSeconds, w.wait)
			}
		}
	}
}

func TestEvolveInputs_SmallEstimateBelowBaselineNotOverrun(t *testing.T) {
	t.Parallel()
	f := inputsFixture(t)
	body := "---\nid: \"08\"\nstatus: done\ntype: implement\nexpected_context_window: 15000\nactual_context_window: 53974\nelapsed_time: 100\nactual_cost: 1\n---\nBody.\n"
	if err := os.WriteFile(filepath.Join(f.epic, "issues", "08-small.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runEvolveInputs(f.env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	for _, r := range table.Rows {
		if r.ID == "08" && slices.Contains(r.Flags, "context-overrun") {
			t.Errorf("ticket 08 flagged: %v", r.Flags)
		}
	}
}

func TestEvolveInputs_OverrunUsesWorkNotPeak(t *testing.T) {
	t.Parallel()
	f := inputsFixture(t)
	// Estimate 20K: work 50K (2.5x) overruns, work 30K (1.5x) does not.
	// 09 has a stamped 40K prefix, 10 and 11 use the 48K fallback.
	for name, fm := range map[string]string{
		"09-stamped.md":      "id: \"09\"\nstatus: done\ntype: implement\nexpected_context_window: 20000\nprefix_tokens: 40000\nactual_context_window: 90000\nelapsed_time: 100\nactual_cost: 1\n",
		"10-fallback.md":     "id: \"10\"\nstatus: done\ntype: implement\nexpected_context_window: 20000\nactual_context_window: 98000\nelapsed_time: 100\nactual_cost: 1\n",
		"11-under.md":        "id: \"11\"\nstatus: done\ntype: implement\nexpected_context_window: 20000\nactual_context_window: 78000\nelapsed_time: 100\nactual_cost: 1\n",
		"12-prefix-under.md": "id: \"12\"\nstatus: done\ntype: implement\nexpected_context_window: 20000\nprefix_tokens: 40000\nactual_context_window: 70000\nelapsed_time: 100\nactual_cost: 1\n",
	} {
		if err := os.WriteFile(filepath.Join(f.epic, "issues", name), []byte("---\n"+fm+"---\nBody.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := runEvolveInputs(f.env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"09": true, "10": true, "11": false, "12": false}
	for _, r := range table.Rows {
		if exp, ok := want[r.ID]; ok && slices.Contains(r.Flags, "context-overrun") != exp {
			t.Errorf("ticket %s flags = %v, overrun want %v", r.ID, r.Flags, exp)
		}
	}
}

func TestEvolveInputs_TableOutput(t *testing.T) {
	t.Parallel()
	f := inputsFixture(t)
	var out bytes.Buffer
	if err := runEvolveInputs(f.env, &out, "proj:epic", false); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), []byte("context-overrun")) || !bytes.HasPrefix(out.Bytes(), []byte("ID")) {
		t.Errorf("unexpected table:\n%s", out.String())
	}
}

func TestEvolveInputs_RoundsAndWordsColumnsAreMapOnly(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		fixture func(*testing.T) *evolveFixture
		want    bool
	}{
		"map":   {mapFixture, true},
		"queue": {inputsFixture, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := tc.fixture(t)
			var out bytes.Buffer
			if err := runEvolveInputs(f.env, &out, "proj:epic", false); err != nil {
				t.Fatal(err)
			}
			first, _, _ := strings.Cut(out.String(), "\n")
			header := strings.Fields(first)
			for _, col := range []string{"ROUNDS", "WORDS"} {
				if got := slices.Contains(header, col); got != tc.want {
					t.Errorf("header %v has %s = %v, want %v", header, col, got, tc.want)
				}
			}
		})
	}
}

func TestEvolveInputs_TableShowsWorkNextToAct(t *testing.T) {
	t.Parallel()
	f := inputsFixture(t)
	for name, fm := range map[string]string{
		"09-stamped.md":  "id: \"09\"\nstatus: done\ntype: implement\nexpected_context_window: 20000\nprefix_tokens: 40000\nactual_context_window: 90000\nelapsed_time: 100\nactual_cost: 1\n",
		"10-fallback.md": "id: \"10\"\nstatus: done\ntype: implement\nexpected_context_window: 20000\nactual_context_window: 98000\nelapsed_time: 100\nactual_cost: 1\n",
	} {
		if err := os.WriteFile(filepath.Join(f.epic, "issues", name), []byte("---\n"+fm+"---\nBody.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := runEvolveInputs(f.env, &out, "proj:epic", false); err != nil {
		t.Fatal(err)
	}
	cells := map[string][]string{}
	var header []string
	for line := range strings.SplitSeq(out.String(), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "ID" {
			header = fields
		}
		cells[fields[0]] = fields
	}
	col := slices.Index(header, "WORK")
	if col < 0 || slices.Index(header, "ACT") != col-1 {
		t.Fatalf("header = %v, want WORK right after ACT", header)
	}
	if got := cells["09"][col]; got != "50000" {
		t.Errorf("09 WORK = %q, want 50000", got)
	}
	if got := cells["10"][col]; got != "~50000" {
		t.Errorf("10 WORK = %q, want ~50000 (fallback prefix)", got)
	}
}

func TestEvolveInputs_UnreadableSessionIsMissingWithWarning(t *testing.T) {
	t.Parallel()
	fx := inputsFixture(t)
	root := t.TempDir()
	// A directory where the transcript should be makes the read fail.
	if err := os.MkdirAll(filepath.Join(root, ".claude/projects/p/s1.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := fx.env
	env.homeDir = root
	var stderr bytes.Buffer
	env.stderr = &stderr

	var out bytes.Buffer
	if err := runEvolveInputs(env, &out, "proj:epic", true); err != nil {
		t.Fatalf("one unreadable session failed the verb: %v", err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	for _, r := range table.Rows {
		if r.ID != "01" {
			continue
		}
		if len(r.Digests) == 0 || r.Digests[0].Session != "s1" || r.Digests[0].Source != "missing" {
			t.Errorf("ticket 01 digests = %+v, want s1 missing", r.Digests)
		}
	}
	if !strings.Contains(stderr.String(), "ticket 01 session s1") {
		t.Errorf("stderr = %q, want a warning naming ticket 01 session s1", stderr.String())
	}
}

func TestEvolveInputs_DigestsRedactConfigSecrets(t *testing.T) {
	t.Parallel()
	fx := inputsFixture(t)
	const token = "123456:fake-bot-token"
	const webhook = "https://hooks.slack.example/services/T0/B0/fake"
	root := t.TempDir()
	for path, text := range map[string]string{
		".claude/projects/p/s1.jsonl":                   "main " + token + " and " + webhook + " chat 42",
		".claude/projects/p/s1/subagents/agent-a.jsonl": "sub " + webhook + " and " + token,
	} {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		turn := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"` + text + `"}]}}` + "\n"
		if err := os.WriteFile(path, []byte(turn), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := fx.env
	env.homeDir = root
	env.cfg.Notifications.Telegram.BotToken = token
	// Too short to replace without mangling the text.
	env.cfg.Notifications.Telegram.ChatID = "42"
	env.cfg.Notifications.Slack.WebhookURL = webhook

	var out bytes.Buffer
	if err := runEvolveInputs(env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	var bodies []string
	for _, r := range table.Rows {
		for _, d := range r.Digests {
			if d.File == "" {
				continue
			}
			b, err := os.ReadFile(filepath.Join(table.DigestDir, d.File))
			if err != nil {
				t.Fatal(err)
			}
			bodies = append(bodies, string(b))
		}
	}
	if len(bodies) != 2 {
		t.Fatalf("digest files = %d, want the main and the subagent one", len(bodies))
	}
	for _, body := range bodies {
		if !strings.Contains(body, "[redacted]") || strings.Contains(body, token) || strings.Contains(body, webhook) {
			t.Errorf("digest = %q, want both secrets redacted", body)
		}
	}
	if !strings.Contains(strings.Join(bodies, "\n"), "chat 42") {
		t.Errorf("digests = %q, want the short value kept", bodies)
	}
}

func TestEvolveInputs_WritesDigests(t *testing.T) {
	t.Parallel()
	fx := inputsFixture(t)
	// The conflict resolver runs as a fork of 04, so res-1 is the fork's own session.
	fork := "---\nid: \"09\"\nstatus: done\ntype: conflict-resolution\nparent: \"04\"\nactual_context_window: 1\nelapsed_time: 100\nactual_cost: 1\nsession_ids: [res-1]\n---\nBody.\n"
	if err := os.WriteFile(filepath.Join(fx.epic, "issues", "09-fork.md"), []byte(fork), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	put := func(path, content string) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	turn := func(text string) string {
		return `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"` + text + `"}]}}` + "\n"
	}
	put(".claude/projects/p/s1.jsonl", turn("main-s1"))
	put(".claude/projects/p/s1/subagents/agent-a.jsonl", turn("sub-s1"))
	put(".claude/projects/p/res-1.jsonl", turn("resolved"))
	label, _, _ := worktree.IterationIdentity("epic", "02", "")
	put("state/agents/proj/"+label+"/meta.json", `{"runner":"headless","session_id":"s2","label":"`+label+`"}`)
	put("state/agents/proj/"+label+"/out.jsonl", turn("native-s2"))
	put("codex/sessions/2026/rollout-s3.jsonl",
		`{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"codex-s3"}]}}`+"\n"+
			`{"type":"response_item","payload":{"type":"function_call_output","output":"tool noise"}}`+"\n")

	env := fx.env
	env.homeDir = root
	env.stateDir = filepath.Join(root, "state")
	env.codexHome = filepath.Join(root, "codex")

	var out bytes.Buffer
	if err := runEvolveInputs(env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	if table.DigestDir == "" {
		t.Fatal("no digest dir")
	}
	digests := map[string][]InputsDigest{}
	for _, r := range table.Rows {
		digests[r.ID] = r.Digests
	}
	check := func(id string, i int, session, kind, source, contains string) {
		t.Helper()
		if i >= len(digests[id]) {
			t.Fatalf("ticket %s has %d digests, want index %d", id, len(digests[id]), i)
		}
		d := digests[id][i]
		if d.Session != session || d.Kind != kind || d.Source != source {
			t.Errorf("ticket %s digest %d = %+v", id, i, d)
		}
		if source == "missing" {
			if d.File != "" {
				t.Errorf("missing digest has file %q", d.File)
			}
			return
		}
		b, err := os.ReadFile(filepath.Join(table.DigestDir, d.File))
		if err != nil {
			t.Fatal(err)
		}
		if body := string(b); !strings.Contains(body, contains) {
			t.Errorf("ticket %s digest %d body = %q", id, i, body)
		}
	}
	check("01", 0, "s1", "main", "claude", "main-s1")
	check("01", 1, "s1", "subagent", "claude", "sub-s1")
	check("02", 0, "s2", "main", "native", "native-s2")
	check("02", 1, "s2b", "main", "missing", "")
	check("03", 0, "s3", "main", "codex", "codex-s3")
	check("04", 0, "merge-1", "conflict", "missing", "")
	if len(digests["04"]) != 1 {
		t.Errorf("ticket 04 digests = %+v, want only merge-1: res-1 belongs to its fork", digests["04"])
	}
	check("09", 0, "res-1", "main", "claude", "resolved")
	files := 0
	for _, ds := range digests {
		for _, d := range ds {
			if d.Session == "res-1" {
				files++
			}
		}
	}
	if files != 1 {
		t.Errorf("res-1 digested %d times, want once", files)
	}
}
