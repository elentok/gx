package tickets

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

func TestTicketsSchemaText_HasTicketAndEpicSections(t *testing.T) {
	t.Parallel()
	if !strings.Contains(ticketsSchemaText, "Ticket frontmatter fields:") {
		t.Error("schema text missing \"Ticket frontmatter fields:\" section")
	}
	if !strings.Contains(ticketsSchemaText, "Epic frontmatter fields:") {
		t.Error("schema text missing \"Epic frontmatter fields:\" section")
	}
	if !strings.Contains(ticketsSchemaText, "started_at") {
		t.Error("schema text missing started_at")
	}
	if !strings.Contains(ticketsSchemaText, "completed_at") {
		t.Error("schema text missing completed_at")
	}
	for _, field := range []string{"claimed_at", "done_at", "created_at", "original_address", "cancelled_at", "total_tokens", "had_codex", "friction"} {
		if !strings.Contains(ticketsSchemaText, field) {
			t.Errorf("schema text missing %s", field)
		}
	}
	if !strings.Contains(ticketsSchemaText, "parent") {
		t.Error("schema text missing parent")
	}
	if strings.Contains(ticketsSchemaText, "children") {
		t.Error("schema text still describes the retired children field")
	}
	for _, retired := range []string{"needs-triage", "ready-for-agent", "ready-for-human"} {
		if strings.Contains(ticketsSchemaText, retired) {
			t.Errorf("schema text still lists retired status %q", retired)
		}
	}
	if !strings.Contains(ticketsSchemaText, "code-review") {
		t.Error("schema text missing code-review type")
	}
	if strings.Contains(ticketsSchemaText, "split_from") || strings.Contains(ticketsSchemaText, "--split") || strings.Contains(ticketsSchemaText, "code_review_fixes") {
		t.Error("schema text should no longer describe split/split_from/code_review_fixes as settable")
	}
}

func TestExecute_TicketsSet_MultiFieldSuccess(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), cmdtest.NonAgentGetwd(t))

	err := execute(t, []string{"tickets", "set", path, "--status=draft", "--blocked-by=01,03"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}
	if !strings.Contains(stdout.String(), "updated (status=draft, blocked_by=01,03)") {
		t.Errorf("stdout = %q, want it to list the changed fields", stdout.String())
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "status: draft") {
		t.Errorf("ticket file = %q, want status: draft", string(raw))
	}
	if !strings.Contains(string(raw), `blocked_by:`) {
		t.Errorf("ticket file = %q, want blocked_by written", string(raw))
	}
}

func TestExecute_TicketsSet_ModelFields(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n")

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), cmdtest.NonAgentGetwd(t))
	if err := execute(t, []string{"tickets", "set", path, "--model-ran=opus", "--model-expected=sonnet"}, d); err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}
	got, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.ModelRan != "opus" || got.ModelExpected != "sonnet" {
		t.Errorf("model fields = %q, %q; want opus, sonnet", got.ModelRan, got.ModelExpected)
	}
}

func TestExecute_TicketsSet_Parent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--parent=04"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}
	if !strings.Contains(stdout.String(), "parent=04") {
		t.Errorf("stdout = %q, want it to list parent", stdout.String())
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "parent: \"04\"") {
		t.Errorf("ticket file = %q, want parent: \"04\"", string(raw))
	}
}

func TestExecute_TicketsSet_OpeningImplementChildNeedsEstimate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		fields  string
		flags   []string
		refused bool
	}{
		{name: "draft child", fields: "status: draft\nparent: \"04\"\n", refused: true},
		{name: "parent set in the same call", fields: "status: draft\n", flags: []string{"--parent=04"}, refused: true},
		{name: "estimate in the same call", fields: "status: draft\nparent: \"04\"\n", flags: []string{"--expected-context-window=30000"}},
		{name: "already estimated", fields: "status: draft\nparent: \"04\"\nexpected_context_window: 30000\n"},
		{name: "paused child", fields: "status: paused\npause_reason: manual\nparent: \"04\"\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// The parent has to exist for the --parent case to validate.
			dir := t.TempDir()
			cmdtest.WriteTicket(t, filepath.Join(dir, "04-parent.md"), "04", "done", "implement")
			path := filepath.Join(dir, "04b-ticket.md")
			before := "---\nid: \"04b\"\ntype: implement\n" + c.fields + "---\nBody.\n"
			cmdtest.WriteTicketFile(t, path, before)
			d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), cmdtest.NonAgentGetwd(t))

			err := execute(t, append([]string{"tickets", "set", path, "--status=open"}, c.flags...), d)

			if c.refused {
				if err == nil || !strings.Contains(err.Error(), "--expected-context-window") {
					t.Errorf("err = %v, want a refusal naming --expected-context-window", err)
				}
				if raw, _ := os.ReadFile(path); string(raw) != before {
					t.Errorf("refused set changed the ticket:\n%s", raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("execute tickets set: %v", err)
			}
			got, err := schema.ParseTicket(path)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != schema.StatusOpen {
				t.Errorf("status = %q, want open", got.Status)
			}
		})
	}
}

func TestExecute_TicketsSet_SplitAliasFlagsRemoved(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--split-from=04", "--split=04c,04d"}, d)
	if err == nil {
		t.Fatal("expected an unknown-flag error, got nil")
	}
	if !strings.Contains(err.Error(), "unknown flag") {
		t.Errorf("error = %q, want it to mention unknown flag", err.Error())
	}
}

func TestExecute_TicketsSet_CodeReviewFixesFlagRemoved(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--code-review-fixes=none"}, d)
	if err == nil {
		t.Fatal("expected an unknown-flag error, got nil")
	}
	if !strings.Contains(err.Error(), "unknown flag") {
		t.Errorf("error = %q, want it to mention unknown flag", err.Error())
	}
}

func TestExecute_TicketsSet_RefusedFieldUnknownFlag(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--actual-context-window=100"}, d)
	if err == nil {
		t.Fatal("expected an unknown-flag error, got nil")
	}
	if !strings.Contains(err.Error(), "unknown flag") {
		t.Errorf("error = %q, want it to mention unknown flag", err.Error())
	}
}

func TestExecute_TicketsSet_ValidationFailureWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	original := "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n"
	cmdtest.WriteTicketFile(t, path, original)

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), cmdtest.NonAgentGetwd(t))

	err := execute(t, []string{"tickets", "set", path, "--status=bogus-status"}, d)
	if err == nil {
		t.Fatal("expected a validation error, got nil")
	}
	if !strings.Contains(err.Error(), "status") {
		t.Errorf("error = %q, want it to mention the invalid status field", err.Error())
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if string(raw) != original {
		t.Errorf("ticket file changed on validation failure: got %q, want unchanged %q", string(raw), original)
	}
}

func TestExecute_TicketsSet_Commitless(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), cmdtest.NonAgentGetwd(t))

	err := execute(t, []string{"tickets", "set", path, "--commitless=true"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "commitless: true") {
		t.Errorf("ticket file = %q, want commitless: true written", string(raw))
	}
}

// Seam C: with no server running, the direct verbs still work and the
// orchestration statuses are refused without touching the file.
func TestExecute_TicketsSet_OrchestrationStatusesRefused(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"claimed", "done", "paused", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "04b-ticket.md")
			original := "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n"
			cmdtest.WriteTicketFile(t, path, original)

			d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), cmdtest.NonAgentGetwd(t))
			err := execute(t, []string{"tickets", "set", path, "--status=" + status}, d)
			if err == nil || !strings.Contains(err.Error(), "orchestration status") {
				t.Fatalf("error = %v, want an orchestration-status refusal", err)
			}
			raw, _ := os.ReadFile(path)
			if string(raw) != original {
				t.Errorf("ticket changed despite refusal: %q", raw)
			}
		})
	}
}

// The --status done refusal names the verb for the ticket's kind.
func TestExecute_TicketsSet_DoneRefusalNamesVerb(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ epic, want string }{
		"follow-up":    {tickets.FollowUpsEpic, "gx tickets close"},
		"other ticket": {"some-epic", "closes it after you report finished"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(t.TempDir(), tc.epic, "issues")
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "04b-ticket.md")
			cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n")
			d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), cmdtest.NonAgentGetwd(t))
			err := execute(t, []string{"tickets", "set", path, "--status=done"}, d)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

// A map epic's decision tickets are hand-driven: set claims and closes them.
// Statuses outside claimed/done stay refused even there.
func TestExecute_TicketsSet_MapEpicClaimsAndCloses(t *testing.T) {
	t.Parallel()
	epic := filepath.Join(t.TempDir(), "map-epic")
	if err := os.MkdirAll(epic, 0755); err != nil {
		t.Fatal(err)
	}
	cmdtest.WriteTicketFile(t, filepath.Join(epic, "ticket.md"), "---\nkind: map\nstatus: open\n---\n# Map\n")
	if err := os.MkdirAll(filepath.Join(epic, "issues"), 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(epic, "issues", "04-pick.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04\"\nstatus: open\ntype: grilling\n---\nBody.\n")
	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), cmdtest.NonAgentGetwd(t))

	for _, args := range [][]string{{"--status=claimed"}, {"--status=done", "--commitless=true"}} {
		if err := execute(t, append([]string{"tickets", "set", path}, args...), d); err != nil {
			t.Fatalf("set %v: %v", args, err)
		}
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "status: done") || !strings.Contains(string(raw), "commitless: true") {
		t.Errorf("ticket = %q, want done + commitless", raw)
	}
	if !strings.Contains(string(raw), "\nclaimed_at: ") || !strings.Contains(string(raw), "\ndone_at: ") {
		t.Errorf("ticket = %q, want claimed_at and done_at stamped", raw)
	}

	err := execute(t, []string{"tickets", "set", path, "--status=paused"}, d)
	if err == nil || !strings.Contains(err.Error(), "orchestration status") {
		t.Errorf("paused in a map epic: error = %v, want refusal", err)
	}
}

func TestExecute_TicketsSet_StatusOpenRefusedWithEmptyBody(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: draft\ntype: implement\n---\n")

	var stdout, stderr bytes.Buffer
	d := testDeps(t, &stdout, &stderr, cmdtest.NonAgentGetwd(t))

	err := execute(t, []string{"tickets", "set", path, "--status=open"}, d)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "empty body") {
		t.Errorf("error = %q, want it to mention the empty body", err.Error())
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "status: draft") {
		t.Errorf("ticket file changed despite refused write: %q", string(raw))
	}
}

func TestExecute_TicketsSet_StatusOpenAcceptedWithBody(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: draft\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), cmdtest.NonAgentGetwd(t))

	err := execute(t, []string{"tickets", "set", path, "--status=open"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "status: open") {
		t.Errorf("ticket file = %q, want status: open", string(raw))
	}
}

func TestExecute_TicketsSet_RepairPausedToOpenAccepted(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: paused\npause_reason: merge-error\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), cmdtest.NonAgentGetwd(t))

	err := execute(t, []string{"tickets", "set", path, "--status=open"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v, want a repair pause -> open to be accepted", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "status: open") {
		t.Errorf("ticket file = %q, want status: open", string(raw))
	}
}

func TestExecute_TicketsValidate_AcceptsBodylessDraft(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: draft\ntype: implement\n---\n")

	// `tickets validate` lives in root until the next ticket; check the
	// per-file schema rule it applies directly.
	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatalf("parse ticket: %v", err)
	}
	if err := schema.Validate(tk); err != nil {
		t.Fatalf("schema.Validate: %v, want a body-less draft accepted", err)
	}
}

func TestExecute_TicketsSet_IterationStatusWorkingAccepted(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: claimed\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--iteration-status=working"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "iteration_status: working") {
		t.Errorf("ticket file = %q, want iteration_status: working written", string(raw))
	}
}

func TestExecute_TicketsSet_IterationStatusBlockedNamesTheBlockVerb(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: claimed\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--iteration-status=blocked"}, d)
	if err == nil || !strings.Contains(err.Error(), "gx tickets block") {
		t.Fatalf("error = %v, want a refusal naming gx tickets block", err)
	}
	tk, perr := schema.ParseTicket(path)
	if perr != nil || tk.IterationStatus != "" {
		t.Errorf("iteration_status = %q, %v; want unchanged", tk.IterationStatus, perr)
	}
}

func TestExecute_TicketsSet_IterationStatusInvalidRejected(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: claimed\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--iteration-status=bogus"}, d)
	if err == nil {
		t.Fatal("expected a validation error, got nil")
	}
	if !strings.Contains(err.Error(), "iteration-status") {
		t.Errorf("error = %q, want it to mention --iteration-status", err.Error())
	}
}

func TestExecute_TicketsSet_IterationStatusFinishedBareAccepted(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: claimed\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--iteration-status=finished"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v, want a bare finished report accepted — the zero-commit check belongs to ralphloop's merge path, not this CLI guard", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "iteration_status: finished") {
		t.Errorf("ticket file = %q, want iteration_status: finished written", string(raw))
	}
}

// Late-finish adoption compares iteration_finished_at with the pause time, so only a
// finished report stamps it and any other report clears it.
func TestExecute_TicketsSet_IterationStatusStampsIterationFinishedAt(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: claimed\ntype: implement\n---\nBody.\n")
	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)

	before := time.Now().Add(-time.Second)
	if err := execute(t, []string{"tickets", "set", path, "--iteration-status=finished"}, d); err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}
	got, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.IterationFinishedAt.Before(before) {
		t.Errorf("IterationFinishedAt = %v, want stamped now", got.IterationFinishedAt)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "\niteration_finished_at: ") {
		t.Errorf("ticket file = %q, want an iteration_finished_at key", raw)
	}

	if err := execute(t, []string{"tickets", "set", path, "--iteration-status=working"}, d); err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}
	if got, _ = schema.ParseTicket(path); !got.IterationFinishedAt.IsZero() {
		t.Errorf("IterationFinishedAt = %v after working, want cleared", got.IterationFinishedAt)
	}
}

func TestExecute_TicketsSet_IterationStatusFinishedWithCommitlessAccepted(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: claimed\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--iteration-status=finished", "--commitless=true"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "iteration_status: finished") {
		t.Errorf("ticket file = %q, want iteration_status: finished written", string(raw))
	}
}

func TestExecute_TicketsSet_CommitlessTransitionClearsBase(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: claimed\ntype: implement\nbase: \"02\"\n---\nBody.\n")

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
	err := execute(t, []string{"tickets", "set", path, "--iteration-status=finished", "--commitless=true"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}

	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatalf("ParseTicket: %v", err)
	}
	if !tk.Commitless || tk.Base != "" {
		t.Errorf("commitless=%v base=%q, want commitless true and base cleared", tk.Commitless, tk.Base)
	}
}

func TestExecute_TicketsSet_NonCommitlessWriteKeepsBase(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: claimed\ntype: implement\nbase: \"02\"\n---\nBody.\n")

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
	if err := execute(t, []string{"tickets", "set", path, "--iteration-status=working"}, d); err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}

	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatalf("ParseTicket: %v", err)
	}
	if tk.Base != "02" {
		t.Errorf("base = %q, want 02 kept", tk.Base)
	}
}

func TestExecute_TicketsSet_IterationStatusFinishedAlreadyCommitlessOnDiskAccepted(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: claimed\ncommitless: true\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--iteration-status=finished"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v, want already-commitless-on-disk to satisfy the guard", err)
	}
}

// Seam 1: the two `set` writes that need an open question refuse without one
// and name the verb to use.
func TestExecute_TicketsSet_RefusesWithoutOpenQuestionNamingVerb(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, frontmatter, flag, verb string
	}{
		{"iteration-status", "status: claimed", "--iteration-status=asking", "ask"},
		{"status-open", "status: paused\npause_reason: self-reported", "--status=open", "answer"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "04b-ticket.md")
			cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\n"+c.frontmatter+"\ntype: implement\n---\nBody.\n")

			d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
			err := execute(t, []string{"tickets", "set", path, c.flag}, d)
			if err == nil || !strings.Contains(err.Error(), "gx tickets "+c.verb) {
				t.Fatalf("err = %v, want a refusal naming `gx tickets %s`", err, c.verb)
			}
		})
	}
}

func TestExecute_TicketsSet_IterationStatusAskingAcceptedWithOpenQuestion(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: claimed\ntype: implement\n---\nBody.\n")
	q := ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "Which?", Text: "Which?", Handoff: "Resume after the answer."}
	if _, err := ticketlog.AppendLog(path, q); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--iteration-status=asking"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v, want asking accepted with an open question", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "iteration_status: asking") {
		t.Errorf("ticket file = %q, want iteration_status: asking written", string(raw))
	}
}

func TestExecute_TicketsSet_ClearingListField(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\nblocked_by: [\"01\", \"03\"]\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), nil)

	err := execute(t, []string{"tickets", "set", path, "--blocked-by="}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if strings.Contains(string(raw), "blocked_by") {
		t.Errorf("ticket file = %q, want blocked_by cleared entirely (omitempty)", string(raw))
	}
}

func TestExecute_TicketsSet_AgentBranch_NonPromotionStatusRefused(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"draft"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "04b-ticket.md")
			cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n")

			var stdout, stderr bytes.Buffer
			d := testDeps(t, &stdout, &stderr, cmdtest.AgentGetwd(t, "ralph-loop/widget-item-04b"))

			err := execute(t, []string{"tickets", "set", path, "--status=" + status}, d)
			if err == nil {
				t.Fatalf("expected --status=%s to be refused on a ralph-loop/* branch, got nil", status)
			}
			if !strings.Contains(err.Error(), "ralph-loop/") {
				t.Errorf("error = %q, want it to name the ralph-loop/* branch", err.Error())
			}
			if !strings.Contains(err.Error(), status) {
				t.Errorf("error = %q, want it to name the refused status %q", err.Error(), status)
			}

			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("reading ticket back: %v", err)
			}
			if !strings.Contains(string(raw), "status: open") {
				t.Errorf("ticket file changed despite refused write: %q", string(raw))
			}
		})
	}
}

func TestExecute_TicketsSet_AgentBranch_DraftToOpenAccepted(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: draft\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), cmdtest.AgentGetwd(t, "ralph-loop/widget-item-04b"))

	err := execute(t, []string{"tickets", "set", path, "--status=open"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v, want draft -> open accepted on a ralph-loop/* branch", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "status: open") {
		t.Errorf("ticket file = %q, want status: open", string(raw))
	}
}

func TestExecute_TicketsSet_AgentBranch_AlreadyOpenIsNoOp(t *testing.T) {
	t.Parallel()
	getwd := cmdtest.AgentGetwd(t, "ralph-loop/widget-item-04b")
	set := func(t *testing.T, status string, flags ...string) (stdout, file, before string, err error) {
		t.Helper()
		// The dangling --blocked-by check needs the tracker layout.
		issues := filepath.Join(t.TempDir(), "epic", "issues")
		if err := os.MkdirAll(issues, 0755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(issues, "04b-ticket.md")
		before = "---\nid: \"04b\"\nstatus: " + status + "\ntype: implement\n---\nBody.\n"
		cmdtest.WriteTicketFile(t, path, before)
		var out bytes.Buffer
		d := testDeps(t, &out, bytes.NewBuffer(nil), getwd)
		err = execute(t, append([]string{"tickets", "set", path, "--status=open"}, flags...), d)
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("reading ticket back: %v", readErr)
		}
		return out.String(), string(raw), before, err
	}

	t.Run("status only", func(t *testing.T) {
		t.Parallel()
		stdout, file, _, err := set(t, "open")
		if err != nil {
			t.Fatalf("set: %v", err)
		}
		if !strings.Contains(stdout, ": already open, status unchanged\n") || strings.Contains(stdout, "updated") {
			t.Errorf("stdout = %q, want only the already-open line", stdout)
		}
		if !strings.Contains(file, "status: open") {
			t.Errorf("ticket file = %q, want status: open", file)
		}
	})

	t.Run("with another flag", func(t *testing.T) {
		t.Parallel()
		stdout, file, _, err := set(t, "open", "--expected-context-window=30000")
		if err != nil {
			t.Fatalf("set: %v", err)
		}
		if !strings.Contains(stdout, ": already open, status unchanged\n") ||
			!strings.Contains(stdout, ": updated (expected_context_window=30000)\n") {
			t.Errorf("stdout = %q, want the already-open line and an update without status", stdout)
		}
		if !strings.Contains(file, "status: open") || !strings.Contains(file, "expected_context_window: 30000") {
			t.Errorf("ticket file = %q, want status: open and the estimate", file)
		}
	})

	t.Run("json", func(t *testing.T) {
		t.Parallel()
		stdout, _, _, err := set(t, "open", "--json")
		if err != nil {
			t.Fatalf("set: %v", err)
		}
		updated, ok := cmdtest.DecodeJSON(t, []byte(stdout))["updated"].([]any)
		if !ok || len(updated) != 0 {
			t.Errorf("stdout = %q, want updated: []", stdout)
		}
	})

	t.Run("claimed is refused", func(t *testing.T) {
		t.Parallel()
		_, file, before, err := set(t, "claimed")
		if err == nil || !strings.Contains(err.Error(), "ralph-loop/") {
			t.Errorf("err = %v, want the ralph-loop/* refusal", err)
		}
		if file != before {
			t.Errorf("refused set changed the ticket:\n%s", file)
		}
	})

	t.Run("invalid other flag", func(t *testing.T) {
		t.Parallel()
		_, file, before, err := set(t, "open", "--blocked-by=99")
		if err == nil || !strings.Contains(err.Error(), "--blocked-by") {
			t.Errorf("err = %v, want the dangling --blocked-by refusal", err)
		}
		if file != before {
			t.Errorf("refused set changed the ticket:\n%s", file)
		}
	})
}

func TestExecute_TicketsSet_ChildEstimateWarning(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		child    string
		flags    []string
		warnings int
		refused  bool
	}{
		{name: "lower from the flag", child: "status: draft\nparent: \"04\"\n", flags: []string{"--expected-context-window=30000"}, warnings: 1},
		{name: "lower in the draft", child: "status: draft\nparent: \"04\"\nexpected_context_window: 30000\n", warnings: 1},
		{name: "parent set in the same call", child: "status: draft\nexpected_context_window: 30000\n", flags: []string{"--parent=04"}, warnings: 1},
		{name: "equal", child: "status: draft\nparent: \"04\"\nexpected_context_window: 45000\n"},
		{name: "paused", child: "status: paused\npause_reason: manual\nparent: \"04\"\nexpected_context_window: 30000\n"},
		{name: "already open", child: "status: open\nparent: \"04\"\nexpected_context_window: 30000\n"},
		{name: "parent not found", child: "status: draft\nparent: \"09\"\nexpected_context_window: 30000\n"},
		{name: "refused write", child: "status: draft\nparent: \"04\"\nexpected_context_window: 30000\n", flags: []string{"--blocked-by=99"}, refused: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			issues := filepath.Join(t.TempDir(), "epic", "issues")
			if err := os.MkdirAll(issues, 0755); err != nil {
				t.Fatal(err)
			}
			cmdtest.WriteTicketFile(t, filepath.Join(issues, "04-parent.md"),
				"---\nid: \"04\"\nstatus: done\ntype: implement\nexpected_context_window: 45000\n---\n\n# Parent\n")
			path := filepath.Join(issues, "04b-ticket.md")
			cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\ntype: implement\n"+c.child+"---\nBody.\n")
			var stdout, stderr bytes.Buffer
			d := testDeps(t, &stdout, &stderr, cmdtest.NonAgentGetwd(t))

			err := execute(t, append([]string{"tickets", "set", path, "--status=open"}, c.flags...), d)
			if (err != nil) != c.refused {
				t.Fatalf("set err = %v, want refused = %v", err, c.refused)
			}

			if got := strings.Count(stderr.String(), "warning:"); got != c.warnings {
				t.Fatalf("stderr = %q, want %d warnings", stderr.String(), c.warnings)
			}
			if strings.Contains(stdout.String(), "warning:") {
				t.Errorf("stdout = %q, want no warning", stdout.String())
			}
			if c.warnings == 0 {
				return
			}
			for _, want := range []string{"04b", "30000", "45000", "--expected-context-window <tokens>"} {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr = %q, want %q", stderr.String(), want)
				}
			}
		})
	}
}

func TestExecute_TicketsSet_AgentBranch_PausedRefused(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"paused"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "04b-ticket.md")
			cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n")

			var stdout, stderr bytes.Buffer
			d := testDeps(t, &stdout, &stderr, cmdtest.AgentGetwd(t, "ralph-loop/widget-item-04b"))

			err := execute(t, []string{"tickets", "set", path, "--status=" + status}, d)
			if err == nil {
				t.Fatalf("expected --status=%s to be refused, got nil", status)
			}
		})
	}
}

func TestExecute_TicketsSet_PausedJudgeRefusesStatus(t *testing.T) {
	t.Parallel()
	for typ, refused := range map[string]bool{"judge": true, "implement": false} {
		t.Run(typ, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "04b-ticket.md")
			raw := "---\nid: \"04b\"\nstatus: paused\npause_reason: manual\ntype: " + typ + "\n---\nBody.\n"
			cmdtest.WriteTicketFile(t, path, raw)
			d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), cmdtest.AgentGetwd(t, "widget-hand-driven"))

			err := execute(t, []string{"tickets", "set", path, "--status=open"}, d)
			if !refused {
				if err != nil {
					t.Fatalf("set --status=open: %v, want accepted", err)
				}
				return
			}
			if err == nil || !strings.HasSuffix(err.Error(), "is a paused judge; use retry") {
				t.Fatalf("set --status=open = %v, want the paused judge refusal", err)
			}
			if got, rerr := os.ReadFile(path); rerr != nil || string(got) != raw {
				t.Errorf("ticket changed (%v):\n%s", rerr, got)
			}
		})
	}
}

func TestExecute_TicketsSet_UnrecognisedBranch_StatusAccepted(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "04b-ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nid: \"04b\"\nstatus: open\ntype: implement\n---\nBody.\n")

	var stdout bytes.Buffer
	// "main" isn't a ralph-loop/* branch, so a hand-driven caller working on
	// it must never be caught by the guard, even for a status the guard would
	// otherwise refuse for an iteration agent.
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), cmdtest.AgentGetwd(t, "widget-hand-driven"))

	err := execute(t, []string{"tickets", "set", path, "--status=draft"}, d)
	if err != nil {
		t.Fatalf("execute tickets set: %v, want an unrecognised branch to never be refused", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading ticket back: %v", err)
	}
	if !strings.Contains(string(raw), "status: draft") {
		t.Errorf("ticket file = %q, want status: draft", string(raw))
	}
}
