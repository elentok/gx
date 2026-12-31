package smalltaskfill_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/migrations/smalltaskfill"
	"github.com/elentok/gx/server/smalltaskpass/smalltaskmeasure"
	"github.com/elentok/gx/spendstore"
)

var base = time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)

func at(seconds int) time.Time { return base.Add(time.Duration(seconds) * time.Second) }

// chat builds the lines of one Claude transcript.
type chat struct {
	lines []string
	calls int
}

func (c *chat) add(seconds int, kind string, extra map[string]any) *chat {
	line := map[string]any{
		"type": kind, "uuid": "u" + strconv.Itoa(len(c.lines)),
		"timestamp": at(seconds).UTC().Format(time.RFC3339Nano), "cwd": "/work/gx",
	}
	for k, v := range extra {
		line[k] = v
	}
	data, err := json.Marshal(line)
	if err != nil {
		panic(err)
	}
	c.lines = append(c.lines, string(data))
	return c
}

func message(content any) map[string]any {
	return map[string]any{"message": map[string]any{"content": content}}
}

const commandText = "<command-message>gx-small-task</command-message>\n<command-name>/gx-small-task</command-name>"

func (c *chat) call(seconds int) *chat { return c.add(seconds, "user", message(commandText)) }

func (c *chat) said(seconds int, text string) *chat { return c.add(seconds, "user", message(text)) }

func (c *chat) wrote(seconds int, text string) *chat {
	return c.add(seconds, "assistant", message([]any{map[string]any{"type": "text", "text": text}}))
}

func (c *chat) tool(seconds int, name string, input map[string]any, output string) *chat {
	c.calls++
	id := "t" + strconv.Itoa(c.calls)
	c.add(seconds, "assistant", message([]any{map[string]any{"type": "tool_use", "id": id, "name": name, "input": input}}))
	return c.add(seconds+1, "user", message([]any{map[string]any{
		"type": "tool_result", "tool_use_id": id,
		"content": []any{map[string]any{"type": "text", "text": output}},
	}}))
}

func (c *chat) sh(seconds int, command, output string) *chat {
	return c.tool(seconds, "Bash", map[string]any{"command": command}, output)
}

func (c *chat) turnEnd(seconds int) *chat {
	return c.add(seconds, "system", map[string]any{"subtype": "turn_duration"})
}

const (
	mergedJSON = "{\n  \"status\": \"merged\",\n  \"target\": \"main\"\n}"
	prURL      = "https://github.com/o/r/pull/12"
)

type fixture struct {
	t     *testing.T
	home  string
	state string
	logs  bytes.Buffer
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return &fixture{t: t, home: t.TempDir(), state: t.TempDir()}
}

func (f *fixture) dirs() config.Dirs { return config.DirsFrom([]string{"HOME=" + f.home}) }

func (f *fixture) path(conversation string) string {
	return filepath.Join(f.home, ".claude", "projects", "-work-gx", conversation+".jsonl")
}

func (f *fixture) write(conversation string, c *chat) {
	f.t.Helper()
	path := f.path(conversation)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(c.lines, "\n")+"\n"), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) fill(dryRun bool) {
	f.t.Helper()
	if _, err := smalltaskfill.Fill(f.options(dryRun)); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) options(dryRun bool) smalltaskfill.Options {
	return smalltaskfill.Options{
		Dirs: f.dirs(), StateDir: f.state, DryRun: dryRun,
		Log: slog.New(slog.NewTextHandler(&f.logs, nil)),
		Project: func(cwd string) string {
			if cwd == "/work/gx" {
				return "gx"
			}
			return ""
		},
	}
}

func (f *fixture) store() *spendstore.SmallTasks {
	f.t.Helper()
	s, err := spendstore.Open(filepath.Join(f.state, spendstore.FileName))
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { s.Close() })
	return spendstore.SmallTasksOf(s)
}

func (f *fixture) runs() []spendstore.SmallTaskRun {
	f.t.Helper()
	runs, err := f.store().SmallTaskRuns()
	if err != nil {
		f.t.Fatal(err)
	}
	return runs
}

// outcomes is each run's outcome under its conversation.
func (f *fixture) outcomes() map[string][]string {
	f.t.Helper()
	store := f.store()
	got := map[string][]string{}
	for _, r := range f.runs() {
		convs, err := store.SmallTaskConversations(r.ID)
		if err != nil {
			f.t.Fatal(err)
		}
		key := strings.Join(convs, ",")
		got[key] = append(got[key], r.Outcome)
	}
	return got
}

func (f *fixture) marked() bool {
	matches, err := filepath.Glob(filepath.Join(f.state, "small-task-*"))
	if err != nil {
		f.t.Fatal(err)
	}
	return len(matches) == 1
}

func delivered(command, output string) *chat {
	return (&chat{}).call(0).sh(10, command, output).turnEnd(30)
}

func TestSmallTaskFillOutcomes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	chats := map[string]*chat{
		"gx-merge":     delivered("cd /work/task && gx merge task --json 2>&1", mergedJSON),
		"merged-onto":  delivered("gx merge task | tail -3", "task merged onto main"),
		"fast-forward": delivered("git -C /work/gx merge --ff-only task", "Updating a..b\nFast-forward"),
		"pr":           delivered("git push origin task; gh pr create --title x --body y", "Creating\n"+prURL+"\n"),
		"pr-exists": delivered("gh pr create --fill",
			"a pull request for branch \"task\" already exists:\n"+prURL),
		"stopped": delivered("gx agent progress stop \"too big\"", "ok"),
		"merge-after-stop": (&chat{}).call(0).sh(10, "gx agent progress stop \"refused\"", "ok").
			sh(20, "gx merge task", mergedJSON).turnEnd(30),
		"waiting":       (&chat{}).call(0).sh(10, "gx agent progress step Plan", "ok").wrote(20, "Start?").turnEnd(30),
		"refused":       (&chat{}).call(0).wrote(10, "run it in a plain gx chat").turnEnd(20),
		"failed-exit-0": delivered("gx merge task | cat", "{\n  \"status\": \"conflicts\"\n}"),
		"quoted":        delivered("echo \"gx merge\" 'gh pr create'", "Fast-forward\n"+prURL),
		"stop-then-step": (&chat{}).call(0).sh(10, "gx agent progress stop x", "ok").
			sh(20, "gx agent progress step Build", "ok").turnEnd(30),
	}
	for name, c := range chats {
		f.write(name, c)
	}

	f.fill(false)

	want := map[string]string{
		"gx-merge": "merged", "merged-onto": "merged", "fast-forward": "merged", "pr": "pr",
		"stopped": "stopped", "merge-after-stop": "merged",
	}
	got := f.outcomes()
	for name := range chats {
		wanted := []string(nil)
		if o := want[name]; o != "" {
			wanted = []string{o}
		}
		if !slices.Equal(got[name], wanted) {
			t.Errorf("%s: outcomes %v, want %v", name, got[name], wanted)
		}
	}
}

func TestSmallTaskFillCalls(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.write("mention", (&chat{}).said(0, "what does "+commandText+" do?").wrote(5, commandText).
		sh(10, "cat skill.md", commandText).sh(20, "gx merge task", mergedJSON))
	sidechain := (&chat{}).add(0, "user", map[string]any{
		"isSidechain": true, "message": map[string]any{"content": commandText},
	}).sh(10, "gx merge task", mergedJSON)
	f.write("sidechain", sidechain)
	f.write("old", (&chat{}).add(0, "user", map[string]any{
		"timestamp": time.Date(2026, 12, 23, 23, 59, 0, 0, time.Local).Format(time.RFC3339),
		"message":   map[string]any{"content": commandText},
	}).sh(10, "gx merge task", mergedJSON))
	f.write("live", (&chat{}).call(0).
		sh(10, "gx agent progress start Grilling Merge --small-task merge --replace", "ok").
		sh(20, "gx merge task", mergedJSON))
	f.write("two", (&chat{}).call(0).sh(10, "gx merge a", mergedJSON).turnEnd(20).
		call(100).sh(110, "gx agent progress stop off", "ok").turnEnd(120))

	f.fill(false)

	got := f.outcomes()
	if len(got) != 1 || !slices.Equal(got["two"], []string{"merged", "stopped"}) {
		t.Fatalf("outcomes %v, want only two: merged, stopped", got)
	}
	runs := f.runs()
	if !runs[0].Start.Equal(at(0)) || !runs[0].End.Equal(at(20)) ||
		!runs[1].Start.Equal(at(100)) || !runs[1].End.Equal(at(120)) {
		t.Errorf("runs %+v", runs)
	}
}

func TestSmallTaskFillASecondCallInTheSameTurnSharesNoTime(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.write("conv", (&chat{}).call(0).sh(10, "gx merge a", mergedJSON).
		call(20).sh(30, "gx agent progress stop off", "ok").turnEnd(40))

	f.fill(false)

	runs := f.runs()
	if len(runs) != 2 || !runs[0].End.Before(runs[1].Start) {
		t.Errorf("runs %+v, want two with the first over before the second starts", runs)
	}
}

func TestSmallTaskFillValuesAndStretches(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := (&chat{}).call(0).
		wrote(10, "❓ **Q1 — Name?**\n\n➡️ a").
		turnEnd(15).said(20, "a").
		sh(30, "gx worktrees add task --project gx --json", "{}").
		tool(40, "Write", map[string]any{"file_path": "/work/task/docs/plans/task.md"}, "ok").
		sh(50, "gx agent progress stop blocked", "ok").
		tool(70, "Agent", map[string]any{"prompt": "build"}, "done").
		sh(80, "gx check --since main", "ok").
		sh(90, "cd /work/task && gx merge task --json", mergedJSON).
		sh(95, "gx agents link-worktree --clear", "").
		turnEnd(100).
		said(200, "thanks").wrote(210, "❓ **Q9 — Later?**\n\n➡️ no")
	f.write("conv", c)
	if err := conversations.Save(f.conversationsDir(), conversations.Record{ID: "conv", ChatID: "chat-1", Dir: "/work/gx", Harness: "claude"}); err != nil {
		t.Fatal(err)
	}

	f.fill(false)

	runs := f.runs()
	if len(runs) != 1 {
		t.Fatalf("runs %+v", runs)
	}
	r := runs[0]
	if r.Project != "gx" || r.ChatID != "chat-1" || r.Harness != "claude" || r.Delivery != "merge" ||
		r.Outcome != "merged" || !r.Start.Equal(at(0)) || !r.End.Equal(at(100)) || !r.Measured || !r.EndReported {
		t.Errorf("run %+v", r)
	}
	seconds, questions, err := smalltaskmeasure.Measure(
		smalltaskmeasure.Transcripts{Claude: []string{f.path("conv")}}, at(0), at(100))
	if err != nil {
		t.Fatal(err)
	}
	if r.AgentSeconds == nil || r.Questions == nil || *r.AgentSeconds != *seconds || *r.Questions != *questions || *questions != 1 {
		t.Errorf("agent time %v questions %v, want %d and 1", r.AgentSeconds, r.Questions, *seconds)
	}
	stretches, err := f.store().SmallTaskStretches(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range stretches {
		got = append(got, s.Step+" "+strconv.Itoa(int(s.From.Sub(base).Seconds()))+"-"+strconv.Itoa(int(s.To.Sub(base).Seconds())))
	}
	want := []string{"Grilling 0-30", "Worktree 30-40", "Plan 40-50", "Build 70-80", "Check 80-90", "Merge 90-100"}
	if !slices.Equal(got, want) {
		t.Errorf("stretches %q, want %q", got, want)
	}
}

func (f *fixture) conversationsDir() string {
	f.t.Helper()
	dir, err := conversations.DirIn(f.dirs())
	if err != nil {
		f.t.Fatal(err)
	}
	return dir
}

func TestSmallTaskFillOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.write("conv", delivered("gh pr create --fill", prURL))
	// A folder in a transcript's place cannot be read.
	if err := os.MkdirAll(f.path("broken"), 0o755); err != nil {
		t.Fatal(err)
	}

	f.fill(true)
	if f.marked() {
		t.Error("a dry run wrote the marker")
	}
	if runs := f.runs(); len(runs) != 0 {
		t.Errorf("a dry run stored %+v", runs)
	}

	f.fill(false)
	first := f.runs()
	if len(first) != 1 || first[0].ChatID != "" || first[0].Delivery != "pr" {
		t.Fatalf("runs %+v", first)
	}
	if !f.marked() {
		t.Error("no marker")
	}
	if !strings.Contains(f.logs.String(), "broken.jsonl") {
		t.Errorf("log %q does not name the unreadable file", f.logs.String())
	}

	// A later line would move the end if the run were written again.
	f.write("conv", (&chat{}).call(0).sh(10, "gh pr create --fill", prURL).turnEnd(60))
	f.write("late", delivered("gx merge a", mergedJSON))
	f.fill(false)
	if got := f.runs(); len(got) != 1 {
		t.Errorf("with the marker: runs %+v", got)
	}
	matches, _ := filepath.Glob(filepath.Join(f.state, "small-task-*"))
	for _, m := range matches {
		if err := os.Remove(m); err != nil {
			t.Fatal(err)
		}
	}
	f.fill(false)
	got := f.runs()
	if len(got) != 2 || !slices.ContainsFunc(got, func(r spendstore.SmallTaskRun) bool {
		return r.ID == first[0].ID && r.End.Equal(first[0].End)
	}) {
		t.Errorf("without the marker: runs %+v, want %+v unchanged", got, first[0])
	}
}

func TestSmallTaskFillStoreError(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.write("conv", delivered("gx merge a", mergedJSON))
	f.store() // creates the table the trigger is on
	db, err := sql.Open("sqlite", "file:"+filepath.Join(f.state, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TRIGGER refuse BEFORE INSERT ON small_task_run BEGIN SELECT RAISE(ABORT, 'refused'); END`)

	if _, err := smalltaskfill.Fill(f.options(false)); err == nil {
		t.Error("a refused write: Fill returned no error")
	}
	if f.marked() {
		t.Error("a refused write left the marker")
	}

	exec(`DROP TRIGGER refuse`)
	f.fill(false)
	if got := f.outcomes(); !slices.Equal(got["conv"], []string{"merged"}) || !f.marked() {
		t.Errorf("after the retry: outcomes %v, marked %v", got, f.marked())
	}
}

func TestSmallTaskFillStep(t *testing.T) {
	t.Parallel()
	names := migrations.Default.Names()
	want := []string{"small-task-claude-fill", "spend-history-fill"}
	if last := names[len(names)-2:]; !slices.Equal(last, want) {
		t.Errorf("last steps %q, want %q", last, want)
	}
}
