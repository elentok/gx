package servertest

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/tickets/schema"
)

// WriteConfig writes fields as a config.json at path. The ticket-store path
// is set to store unless fields names one, so a reload sees no startup-only
// change by default. server.watch-config is off unless fields sets it, so a
// command reload never starts a watcher behind a test's back.
func WriteConfig(t *testing.T, path, store string, fields map[string]any) {
	t.Helper()
	// runner-wait is the harness's own 100ms, so a file that leaves it out
	// does not read as a startup-only change.
	// The marker makes the file a new install, so Load writes no kind lists.
	all := map[string]any{"ticket-store": map[string]any{"path": store}, "runner-wait": "100ms", "notification-kinds-migrated": true}
	for k, v := range fields {
		all[k] = v
	}
	srv := map[string]any{"watch-config": false}
	if given, ok := all["server"].(map[string]any); ok {
		maps.Copy(srv, given)
	}
	// The harness starts with the web UI off, so a file that leaves the address
	// out must not read as the default one.
	web := map[string]any{"listen": ""}
	if given, ok := srv["web"].(map[string]any); ok {
		maps.Copy(web, given)
	}
	srv["web"] = web
	all["server"] = srv
	data, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// WriteTicket creates <store>/<project>/<epic>/issues/<id>-<slug>.md (and the
// project's project.json) with minimal valid frontmatter. Call it before Start.
func WriteTicket(t *testing.T, store, project, epic, id, slug, blockedBy string) {
	t.Helper()
	opts := TicketOpts{}
	if blockedBy != "" {
		opts.BlockedBy = []string{blockedBy}
	}
	WriteTicketWith(t, store, project, epic, id, slug, opts)
}

// TicketOpts are the frontmatter fields WriteTicketWith can set beyond the minimum.
type TicketOpts struct {
	Type      string // default "implement"
	Parent    string
	BlockedBy []string
	Base      string
	Status    string // default "open"
	Agent     string // the ticket's agent: frontmatter field, omitted when empty
	// PauseReason writes status: paused with this pause_reason; Status is ignored.
	PauseReason string
	// ModelRan and ModelExpected are the model_ran and model_expected fields of a
	// model-mismatch pause, omitted when empty.
	ModelRan, ModelExpected string
	// Category is the ticket's category: frontmatter field ("bug", "idea"), omitted when empty.
	Category string
	// OriginalAddress is the original_address stamp that survives a move, omitted when empty.
	OriginalAddress string
	// Unique is the ticket's unique: frontmatter field (a one-off's dedupe key), omitted when empty.
	Unique string
	// ScheduledFor and CreatedAt are RFC 3339 stamps, omitted when empty.
	ScheduledFor, CreatedAt string
	// ClaimedAt, DoneAt and CancelledAt are RFC 3339 stamps, omitted when empty.
	ClaimedAt, DoneAt, CancelledAt string
	// ElapsedTime is the elapsed_time run time in seconds, omitted when 0.
	ElapsedTime int
	// LongTicketTurns is the turn count the long-ticket alert marked the ticket with; omitted when 0.
	LongTicketTurns int
	// TotalTokens and ActualCost are the ticket's total_tokens and actual_cost
	// stamps; both are omitted when TotalTokens is 0.
	TotalTokens int64
	ActualCost  float64
	// SessionIDs is the session_ids field, omitted when empty.
	SessionIDs []string
	// Launch is the ticket's launch: stamps, omitted when empty.
	Launch []schema.LaunchStamp
	// Result is the body of a "## Result" section, omitted when empty.
	Result string
	// Commitless writes commitless: true, a ticket that makes no commit.
	Commitless bool
	// Verified writes a "## Verified" section with these entries, omitted when empty.
	Verified []schema.VerifiedEntry
	// Stories writes a "## Stories" section listing these unit keys, omitted when empty.
	Stories []string
	// ActualContextWindow and PrefixTokens are the finish-time stamps of the same
	// names, omitted when 0.
	ActualContextWindow, PrefixTokens int
	// ExpectedContextWindow is the ticket's estimate, omitted when 0.
	ExpectedContextWindow int
	// PlainEstimate and JudgeHarness are the judge fields of a made ticket,
	// omitted when empty.
	PlainEstimate int
	JudgeHarness  string
	// SourceEpics is the source_epics (project:epic) list of a follow-up, omitted when empty.
	SourceEpics []string
	// Title is the H1 of the body; the slug is used when empty.
	Title string
	// CurrentJudge, JudgeState and JudgeResult are the follow-up judge fields;
	// UrgentMark is urgent_mark as a YAML flow mapping. All omitted when empty.
	CurrentJudge, JudgeState, JudgeResult, UrgentMark string
	// Sections is raw markdown appended to the body, for sections such as Resolution.
	Sections string
}

// WriteTicketWith is WriteTicket with a type, a parent and several blockers. Unlike
// WriteTicket it may also run after Start: that is how an agent's turn splits its ticket.
func WriteTicketWith(t *testing.T, store, project, epic, id, slug string, opts TicketOpts) {
	t.Helper()
	if err := WriteTicketFile(store, project, epic, id, slug, opts); err != nil {
		t.Fatal(err)
	}
}

// WriteEpicBlockedBy makes the epic wait on whole epics: it creates the epic if
// needed and writes its ticket.md with the blockers on the epic's blocked_by.
// A ticket may only be blocked by tickets of its own epic, so a fixture that
// needs cross-epic ordering blocks the dependent epic instead.
func WriteEpicBlockedBy(t *testing.T, store, project, epic string, blockers ...string) {
	t.Helper()
	if err := WriteEpic(store, project, epic); err != nil {
		t.Fatal(err)
	}
	md := "---\nstatus: open\nblocked_by: [" + strings.Join(blockers, ", ") + "]\n---\n"
	if err := os.WriteFile(filepath.Join(store, project, epic, "ticket.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
}

// WriteEpic creates an epic with no tickets, and the project it lives in.
// An empty epic name creates only the project.
func WriteEpic(store, project, epic string) error {
	projectDir := filepath.Join(store, project)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		return err
	}
	// Keep an existing project.json: SetProjectRepo's repo must survive a mid-run write.
	if _, err := os.Stat(filepath.Join(projectDir, "project.json")); os.IsNotExist(err) {
		if err := os.WriteFile(filepath.Join(projectDir, "project.json"), []byte(`{"name":"`+project+`"}`), 0o644); err != nil {
			return err
		}
	}
	if epic == "" {
		return nil
	}
	epicDir := filepath.Join(projectDir, epic)
	if err := os.MkdirAll(filepath.Join(epicDir, "issues"), 0o755); err != nil {
		return err
	}
	path := filepath.Join(epicDir, "ticket.md")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return os.WriteFile(path, []byte("---\nstatus: open\n---\n"), 0o644)
}

// WriteTicketFile is WriteTicketWith for a caller with no *testing.T.
func WriteTicketFile(store, project, epic, id, slug string, opts TicketOpts) error {
	if err := WriteEpic(store, project, epic); err != nil {
		return err
	}
	issues := filepath.Join(store, project, epic, "issues")
	title := slug
	if opts.Title != "" {
		title = opts.Title
	}
	fm := TicketFrontMatter(id, opts) + "\n# " + title + "\n"
	if opts.Result != "" {
		fm += "\n## Result\n\n" + opts.Result + "\n"
	}
	if opts.Sections != "" {
		fm += "\n" + opts.Sections
	}
	if len(opts.Stories) > 0 {
		fm = schema.SetSection(fm, schema.StoriesHeading, schema.StoriesSection(opts.Stories))
	}
	for _, e := range opts.Verified {
		fm = schema.AppendVerified(fm, e)
	}
	return os.WriteFile(filepath.Join(issues, id+"-"+slug+".md"), []byte(fm), 0o644)
}

// TicketFrontMatter builds the front-matter block, fences included, and
// writes nothing.
func TicketFrontMatter(id string, opts TicketOpts) string {
	if opts.Type == "" {
		opts.Type = "implement"
	}
	if opts.Status == "" {
		opts.Status = "open"
	}
	fm := "---\nid: \"" + id + "\"\nstatus: " + opts.Status + "\ntype: " + opts.Type + "\n"
	if opts.PauseReason != "" {
		fm = "---\nid: \"" + id + "\"\nstatus: paused\npause_reason: " + opts.PauseReason + "\ntype: " + opts.Type + "\n"
	}
	if opts.ModelRan != "" {
		fm += "model_ran: " + opts.ModelRan + "\n"
	}
	if opts.ModelExpected != "" {
		fm += "model_expected: " + opts.ModelExpected + "\n"
	}
	if opts.Parent != "" {
		fm += "parent: \"" + opts.Parent + "\"\n"
	}
	if len(opts.BlockedBy) > 0 {
		fm += "blocked_by: [\"" + strings.Join(opts.BlockedBy, "\", \"") + "\"]\n"
	}
	if opts.Base != "" {
		fm += "base: " + opts.Base + "\n"
	}
	if opts.Agent != "" {
		fm += "agent: " + opts.Agent + "\n"
	}
	if opts.Category != "" {
		fm += "category: " + opts.Category + "\n"
	}
	if opts.OriginalAddress != "" {
		fm += "original_address: " + opts.OriginalAddress + "\n"
	}
	if opts.Unique != "" {
		fm += "unique: " + opts.Unique + "\n"
	}
	for _, stamp := range [][2]string{{"claimed_at", opts.ClaimedAt}, {"done_at", opts.DoneAt}, {"cancelled_at", opts.CancelledAt}, {"created_at", opts.CreatedAt}, {"scheduled_for", opts.ScheduledFor}} {
		if stamp[1] != "" {
			fm += stamp[0] + ": " + stamp[1] + "\n"
		}
	}
	if opts.ElapsedTime > 0 {
		fm += "elapsed_time: " + strconv.Itoa(opts.ElapsedTime) + "\n"
	}
	if opts.Commitless {
		fm += "commitless: true\n"
	}
	for _, n := range []struct {
		key string
		val int
	}{{"actual_context_window", opts.ActualContextWindow}, {"prefix_tokens", opts.PrefixTokens}, {"expected_context_window", opts.ExpectedContextWindow}, {"plain_estimate", opts.PlainEstimate}} {
		if n.val > 0 {
			fm += n.key + ": " + strconv.Itoa(n.val) + "\n"
		}
	}
	if opts.JudgeHarness != "" {
		fm += "judge_harness: " + opts.JudgeHarness + "\n"
	}
	if len(opts.SourceEpics) > 0 {
		fm += "source_epics: [" + strings.Join(opts.SourceEpics, ", ") + "]\n"
	}
	if opts.LongTicketTurns > 0 {
		fm += "long_ticket_turns: " + strconv.Itoa(opts.LongTicketTurns) + "\n"
	}
	if opts.TotalTokens > 0 {
		fm += "total_tokens: " + strconv.FormatInt(opts.TotalTokens, 10) + "\nactual_cost: " + strconv.FormatFloat(opts.ActualCost, 'f', -1, 64) + "\n"
	}
	if len(opts.SessionIDs) > 0 {
		fm += "session_ids: [" + strings.Join(opts.SessionIDs, ", ") + "]\n"
	}
	if len(opts.Launch) > 0 {
		fm += "launch:\n"
		for _, s := range opts.Launch {
			fm += fmt.Sprintf("  - claimed_at: %s\n    total_ms: %d\n    worktree_ms: %d\n    deps_ms: %d\n    agent_ms: %d\n    prompt_ms: %d\n",
				s.ClaimedAt.Format(time.RFC3339), s.TotalMs, s.WorktreeMs, s.DepsMs, s.AgentMs, s.PromptMs)
		}
	}
	for _, f := range [][2]string{{"current_judge", opts.CurrentJudge}, {"judge_state", opts.JudgeState}, {"judge_result", opts.JudgeResult}, {"urgent_mark", opts.UrgentMark}} {
		if f[1] != "" {
			fm += f[0] + ": " + f[1] + "\n"
		}
	}
	return fm + "---\n"
}
