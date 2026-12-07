package evolve

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/elentok/gx/ralphloop/worktree"
)

const cutsToken = "123456:fake-bot-token"

// cutDigests runs the verb over testdata/digest-cuts.jsonl read as a main
// transcript, a subagent transcript and a native agent log.
func cutDigests(t *testing.T, fixture []byte) map[string]string {
	t.Helper()
	fx := inputsFixture(t)
	root := t.TempDir()
	put := func(path string, content []byte) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(".claude/projects/p/s1.jsonl", fixture)
	put(".claude/projects/p/s1/subagents/agent-a.jsonl", fixture)
	label, _, _ := worktree.IterationIdentity("epic", "02", "")
	put("state/agents/proj/"+label+"/meta.json", []byte(`{"runner":"headless","session_id":"s2","label":"`+label+`"}`))
	put("state/agents/proj/"+label+"/out.jsonl", fixture)

	env := fx.env
	env.homeDir = root
	env.stateDir = filepath.Join(root, "state")
	env.cfg.Notifications.Telegram.BotToken = cutsToken

	var out bytes.Buffer
	if err := runEvolveInputs(env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	digests := map[string]string{}
	for _, r := range table.Rows {
		for _, d := range r.Digests {
			if d.File == "" {
				continue
			}
			b, err := os.ReadFile(filepath.Join(table.DigestDir, d.File))
			if err != nil {
				t.Fatal(err)
			}
			digests[d.Source+"/"+d.Kind] = string(b)
		}
	}
	return digests
}

// rawResult is the text of the fixture's result that starts with prefix.
func rawResult(t *testing.T, fixture []byte, prefix string) string {
	t.Helper()
	for line := range strings.Lines(string(fixture)) {
		var rec struct {
			Message struct {
				Content []struct{ Content any }
			}
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatal(err)
		}
		for _, b := range rec.Message.Content {
			if s, ok := b.Content.(string); ok && strings.HasPrefix(s, prefix) {
				return s
			}
		}
	}
	t.Fatalf("no result starts with %q", prefix)
	return ""
}

func numberedLines(prefix string, from, to int) string {
	var lines []string
	for i := from; i <= to; i++ {
		lines = append(lines, fmt.Sprintf("%s-%03d", prefix, i))
	}
	return strings.Join(lines, "\n")
}

func TestEvolveDigests_MarksRepeatedResults(t *testing.T) {
	t.Parallel()
	fixture, err := os.ReadFile(filepath.Join("testdata", "digest-cuts.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	digests := cutDigests(t, fixture)
	for _, key := range []string{"claude/main", "claude/subagent", "native/main"} {
		body := digests[key]
		count := func(want string, n int) {
			t.Helper()
			if got := strings.Count(body, want); got != n {
				t.Errorf("%s: %q appears %d times, want %d", key, want, got, n)
			}
		}
		result := func(text string) string { return "**Result:**\n```\n" + text + "\n```" }

		count(result("SAME-READ-BODY\nsecond line"), 1)
		count(result("(same body as the earlier read of /src/same.go)"), 1)

		// The two reads differ only in the line the cap drops.
		count(result(numberedLines("mid", 1, 15)+"\n... (1 lines omitted)\n"+numberedLines("mid", 17, 31)), 2)

		// The two Edit/Write successes, and the Write from the cap cases.
		count(result("(file changed)"), 3)
		count("WRITE-OK-BODY", 0)
		count("EDIT-OLD", 1)
		count("EDIT-NEW", 1)
		count("WRITE-INPUT", 1)
		count("**Result (error):**\n```\nEDIT-FAILED: string not found\n```", 1)
		// A marked Edit body was never shown, so the same text later is.
		count(result("EDIT-OK-BODY"), 1)

		count(result("TWICE-HEAD\nTWICE-TAIL"), 1)
		count(result("(same output as an earlier result that starts: TWICE-HEAD)"), 1)
	}
}

func TestEvolveDigests_ShowsCodexCommands(t *testing.T) {
	t.Parallel()
	fixture, err := os.ReadFile(filepath.Join("testdata", "digest-codex-rollout.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	fx := inputsFixture(t)
	env := fx.env
	env.codexHome = t.TempDir()
	env.cfg.Notifications.Telegram.BotToken = cutsToken
	rollout := filepath.Join(env.codexHome, "sessions", "2026", "rollout-s3.jsonl")
	if err := os.MkdirAll(filepath.Dir(rollout), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rollout, fixture, 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runEvolveInputs(env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	var body string
	for _, r := range table.Rows {
		for _, d := range r.Digests {
			if d.Source != "codex" {
				continue
			}
			b, err := os.ReadFile(filepath.Join(table.DigestDir, d.File))
			if err != nil {
				t.Fatal(err)
			}
			body = string(b)
		}
	}

	count := func(want string, n int) {
		t.Helper()
		if got := strings.Count(body, want); got != n {
			t.Errorf("%q appears %d times, want %d", want, got, n)
		}
	}
	block := func(head, text string) string { return head + "\n```\n" + text + "\n```" }
	long := numberedLines("out", 1, 15) + "\n... (70 lines omitted)\n" + numberedLines("out", 86, 100)

	count(block("**exec**", `const r = await tools.exec_command({cmd:"seq 100 # run"}); text(JSON.stringify(r));`), 3)
	count(block("**Result (Script completed, exit code 0):**", long), 1)
	count(block("**Result (Script completed, exit code 0):**", "(same output as an earlier result that starts: out-001)"), 1)
	// The same output with another exit code is not a repeat.
	count(block("**Result (Script completed, exit code 1):**", long), 1)
	count(block("**wait**", `{"cell_id":7}`), 1)
	count(block("**Result:**", "plain text"), 1)
	count(block("**Result (Script failed):**", "(input_image omitted)"), 1)
	count("## User\n\n(loaded skill: gx-grilling)\n", 1)
	for _, drop := range []string{"Skill body", "SKILL.md", "123456:fake", "chunk_id", "Wall time", "wall_time", "QkFTRTY0"} {
		count(drop, 0)
	}
}

func TestEvolveDigests_CutsToolResults(t *testing.T) {
	t.Parallel()
	fixture, err := os.ReadFile(filepath.Join("testdata", "digest-cuts.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	// The straddle case only proves something while the secret crosses the
	// head's end.
	const headRunes = 2000
	raw := []rune(rawResult(t, fixture, "STRADDLE-HEAD"))
	start := utf8.RuneCountInString(string(raw)[:strings.Index(string(raw), cutsToken)])
	if start >= headRunes || start+len(cutsToken) <= headRunes {
		t.Fatalf("secret spans %d..%d, want it across %d", start, start+len(cutsToken), headRunes)
	}

	digests := cutDigests(t, fixture)
	for _, key := range []string{"claude/main", "claude/subagent", "native/main"} {
		body := digests[key]
		has := func(want string) {
			t.Helper()
			if !strings.Contains(body, want) {
				t.Errorf("%s: missing %q", key, want)
			}
		}
		lacks := func(drop string) {
			t.Helper()
			if strings.Contains(body, drop) {
				t.Errorf("%s: should not hold %q", key, drop)
			}
		}

		has(numberedLines("over", 1, 15) + "\n... (1 lines omitted)\n" + numberedLines("over", 17, 31))
		has(numberedLines("edge", 1, 30))
		has("big-015\n... (70 lines omitted)\nbig-086")
		has("**Result (error):**\n```\n" + numberedLines("fail", 1, 15) + "\n... (30 lines omitted)\n" + numberedLines("fail", 46, 60) + "\n```")

		has("WIDE-HEAD " + strings.Repeat("é", 1990) + "\n... (1000 characters omitted)\n" + strings.Repeat("é", 1990) + " WIDE-TAIL")
		if !utf8.ValidString(body) {
			t.Errorf("%s: a character was split", key)
		}

		// Tool inputs stay whole.
		for line := range strings.SplitSeq(numberedLines("input", 1, 40), "\n") {
			has(line)
		}
		has(strings.Repeat("w", 4500))

		has("kept [redacted]")
		has("STRADDLE-HEAD")
		has("STRADDLE-TAIL")
		lacks("123456:fake")
		lacks("-bot-token")
	}
}
