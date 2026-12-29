package tickets

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

func TestLoad_MissingScratchDirReturnsEmpty(t *testing.T) {
	epics, err := Load(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(epics) != 0 {
		t.Fatalf("expected no epics, got %v", epics)
	}
}

func TestLoad_IgnoresSchedulesFolder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".schedules", "nightly.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("---\nversion: 1\nname: Nightly\n---\nDo it.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	epics, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(epics) != 0 {
		t.Fatalf("expected no epics, got %v", epics)
	}
}

func TestLoad_EmptyScratchDirReturnsEmpty(t *testing.T) {
	dir := t.TempDir()
	epics, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(epics) != 0 {
		t.Fatalf("expected no epics, got %v", epics)
	}
}

func TestLoad_DiscoversEpicsAndTickets(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "my-epic", "issues", "01-first-ticket.md"),
		"---\nid: \"01\"\nstatus: done\ntype: implement\n---\nBody.\n")
	writeFile(t, filepath.Join(dir, "my-epic", "issues", "02-second-ticket.md"),
		"---\nid: \"02\"\nstatus: open\ntype: implement\n---\nBody.\n")

	epics, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(epics) != 1 {
		t.Fatalf("expected 1 epic, got %d", len(epics))
	}

	epic := epics[0]
	if epic.Name != "my-epic" {
		t.Errorf("Name = %q, want %q", epic.Name, "my-epic")
	}
	if epic.IsMap {
		t.Error("epic without ticket.md should not be IsMap")
	}
	if epic.TotalCount() != 2 {
		t.Fatalf("expected 2 tickets, got %d", epic.TotalCount())
	}
	if epic.OpenCount() != 1 {
		t.Errorf("OpenCount = %d, want 1 (one done, one open)", epic.OpenCount())
	}

	byNumber := map[int]Ticket{}
	for _, tk := range epic.Tickets {
		byNumber[tk.Number] = tk
	}
	if byNumber[1].Title != "First ticket" {
		t.Errorf("ticket 1 Title = %q, want %q", byNumber[1].Title, "First ticket")
	}
	if byNumber[2].Title != "Second ticket" {
		t.Errorf("ticket 2 Title = %q, want %q", byNumber[2].Title, "Second ticket")
	}
}

func TestLoad_TitleComesFromHeading(t *testing.T) {
	cases := []struct {
		name, id, body, want string
	}{
		{"acronym", "07", "# OS notifier package\n", "OS notifier package"},
		{"em dash id prefix", "07", "# 07 — TUI watch modal\n", "TUI watch modal"},
		{"hyphen id prefix", "07", "# 07 - TUI watch modal\n", "TUI watch modal"},
		{"colon id prefix", "07", "# 07: TUI watch modal\n", "TUI watch modal"},
		{"space-only id prefix", "07", "# 07 TUI watch modal\n", "TUI watch modal"},
		{"id prefix without leading zero", "01", "# 1 — TUI watch modal\n", "TUI watch modal"},
		{"id only falls back to slug", "07", "# 07\n", "Os notifier"},
		{"empty heading falls back to slug", "07", "#  \nBody.\n", "Os notifier"},
		{"no heading falls back to slug", "07", "Body.\n", "Os notifier"},
		{"code fence comment is not a heading", "07", "```sh\n# run it\n```\n", "Os notifier"},
		{"id-like word is kept", "07", "# 07b split ticket\n", "07b split ticket"},
		{"longer number is kept", "01", "# 10 — Foo\n", "10 — Foo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "my-epic", "issues", tc.id+"-os-notifier.md"),
				"---\nid: \""+tc.id+"\"\nstatus: open\ntype: implement\n---\n\n"+tc.body)

			epics, err := Load(dir)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := epics[0].Tickets[0].Title; got != tc.want {
				t.Errorf("Title = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTicketTitle(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"heading", "# OS notifier package\n", "OS notifier package"},
		{"id only falls back to slug", "# 07\n", "Os notifier"},
		{"code fence comment is skipped", "```sh\n# run it\n```\n", "Os notifier"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "07-os-notifier.md")
			writeFile(t, path, "---\nid: \"07\"\nstatus: open\ntype: implement\n---\n\n"+tc.body)
			if got := TicketTitle(path); got != tc.want {
				t.Errorf("TicketTitle = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("missing file is empty", func(t *testing.T) {
		if got := TicketTitle(filepath.Join(t.TempDir(), "07-os-notifier.md")); got != "" {
			t.Errorf("TicketTitle = %q, want empty", got)
		}
	})
}

func TestLoad_MirrorsMutes(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "my-epic", "issues", "01-ticket.md"),
		"---\nid: \"01\"\nstatus: open\ntype: implement\nmutes:\n  - event_type: iteration-stalled\n    tripped_at: 2026-08-13T10:00:00Z\n---\nBody.\n")

	epics, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := epics[0].Tickets[0].Mutes
	want := []schema.MuteRecord{
		{EventType: "iteration-stalled", TrippedAt: time.Date(2026, 8, 13, 10, 0, 0, 0, time.UTC)},
	}
	if len(got) != len(want) || got[0].EventType != want[0].EventType || !got[0].TrippedAt.Equal(want[0].TrippedAt) {
		t.Errorf("Mutes = %+v, want %+v", got, want)
	}
}

func TestLoad_MirrorsModelFields(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "my-epic", "issues", "01-ticket.md"),
		"---\nid: \"01\"\nstatus: open\ntype: implement\nmodel_ran: opus\nmodel_expected: sonnet\n---\nBody.\n")

	epics, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := epics[0].Tickets[0]; got.ModelRan != "opus" || got.ModelExpected != "sonnet" {
		t.Errorf("model fields = %q, %q; want opus, sonnet", got.ModelRan, got.ModelExpected)
	}
}

func TestLoad_MirrorsJudgeResult(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "my-epic", "issues", "01-ticket.md"),
		"---\nid: \"01\"\nstatus: open\ntype: implement\njudge_result: closed-fixed\n---\nBody.\n")

	epics, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := epics[0].Tickets[0].JudgeResult; got != schema.JudgeResultClosedFixed {
		t.Errorf("JudgeResult = %q, want closed-fixed", got)
	}
}

func TestLoad_MirrorsUrgentMark(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "my-epic", "issues", "01-ticket.md"),
		"---\nid: \"01\"\nstatus: open\ntype: implement\nurgent_mark:\n  state: urgent\n  by: agent\n  reason: blocks the release\n---\nBody.\n")

	epics, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := schema.AgentUrgentMark("blocks the release")
	if got := epics[0].Tickets[0].UrgentMark; got != want {
		t.Errorf("UrgentMark = %+v, want %+v", got, want)
	}
}

func TestLoad_StrayMapMdIsNotAMapEpic(t *testing.T) {
	dir := t.TempDir()
	epicPath := filepath.Join(dir, "old-shape-epic")
	writeFile(t, filepath.Join(epicPath, "map.md"), "# Map\n")

	epics, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(epics) != 1 || epics[0].IsMap || epics[0].HasTicketMD {
		t.Fatalf("expected 1 non-map epic without ticket.md, got %+v", epics)
	}
	if IsMapEpic(epicPath) {
		t.Error("IsMapEpic should ignore a stray map.md")
	}
}

func TestLoad_ExcludesDotPrefixedDirectories(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "real-epic", "issues", "01-first-ticket.md"),
		"---\nid: \"01\"\nstatus: open\ntype: implement\n---\nBody.\n")
	writeFile(t, filepath.Join(dir, ".archive", "old-epic", "issues", "01-old-ticket.md"),
		"---\nid: \"01\"\nstatus: done\ntype: implement\n---\nBody.\n")
	writeFile(t, filepath.Join(dir, ".scratch-tmp", "issues", "01-tmp-ticket.md"),
		"---\nid: \"01\"\nstatus: open\ntype: implement\n---\nBody.\n")

	epics, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(epics) != 1 || epics[0].Name != "real-epic" {
		t.Fatalf("expected only real-epic, got %+v", epics)
	}
}

func TestLoad_EpicWithNoIssuesDirHasZeroTickets(t *testing.T) {
	dir := t.TempDir()
	testutil.EnsureEpicTicketMD(t, filepath.Join(dir, "bare-epic"))

	epics, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(epics) != 1 || epics[0].TotalCount() != 0 {
		t.Fatalf("expected 1 zero-ticket epic, got %+v", epics)
	}
}

func TestLoad_UnreadableTicketFileShowsErrorRow(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root: unreadable-file permissions aren't enforced")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "epic", "issues", "01-broken.md")
	writeFile(t, path, "Status: open\n\nBody.\n")
	if err := os.Chmod(path, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0644) })

	epics, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(epics) != 1 || epics[0].TotalCount() != 1 {
		t.Fatalf("expected 1 epic with 1 ticket, got %+v", epics)
	}

	tk := epics[0].Tickets[0]
	if tk.Number != 1 {
		t.Errorf("Number = %d, want 1", tk.Number)
	}
	if tk.Title != "Broken" {
		t.Errorf("Title = %q, want %q", tk.Title, "Broken")
	}
	if tk.ReadErr == "" {
		t.Error("expected ReadErr to be set for an unreadable ticket file")
	}
}

func TestLoad_IgnoresNonTicketFilesInIssuesDir(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "epic", "issues", "01-a-ticket.md"),
		"---\nid: \"01\"\nstatus: open\ntype: implement\n---\n")
	writeFile(t, filepath.Join(dir, "epic", "issues", "README.md"), "not a ticket\n")

	epics, err := Load(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if epics[0].TotalCount() != 1 {
		t.Fatalf("expected 1 ticket (README.md ignored), got %d", epics[0].TotalCount())
	}
}

func TestLoad_SurfacesParent(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "epic", "issues", "03-original.md"),
		"---\nid: \"03\"\nstatus: done\ntype: implement\n---\n")
	writeFile(t, filepath.Join(dir, "epic", "issues", "03a-first-half.md"),
		"---\nid: \"03a\"\nstatus: open\ntype: implement\nparent: \"03\"\n---\n")

	epics, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(epics) != 1 || len(epics[0].Tickets) != 2 {
		t.Fatalf("expected 1 epic with 2 tickets, got %+v", epics)
	}

	byIdentifier := map[string]Ticket{}
	for _, tk := range epics[0].Tickets {
		byIdentifier[tk.Identifier] = tk
	}

	if original := byIdentifier["03"]; original.Parent != nil {
		t.Errorf("original.Parent = %v, want nil", original.Parent)
	}

	child := byIdentifier["03a"]
	if child.Parent == nil || *child.Parent != "03" {
		t.Errorf("child.Parent = %v, want \"03\"", child.Parent)
	}
}

// TestLoad_RejectsPreContractionShape pins that the loader surfaces a
// pre-migration ticket as a read error rather than quietly ignoring the parts
// it no longer understands — the point of the contraction is that the old
// shape can't come back through a compatibility path.
func TestLoad_RejectsPreContractionShape(t *testing.T) {
	cases := map[string]string{
		"01-children.md":    "---\nid: \"01\"\nstatus: open\ntype: implement\nchildren: [\"01a\"]\n---\n",
		"02-no-status.md":   "---\nid: \"02\"\ntype: implement\n---\n",
		"03-dead-status.md": "---\nid: \"03\"\nstatus: ready-for-human\ntype: implement\n---\n",
	}
	dir := t.TempDir()
	for name, content := range cases {
		writeFile(t, filepath.Join(dir, "epic", "issues", name), content)
	}

	epics, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(epics) != 1 || len(epics[0].Tickets) != len(cases) {
		t.Fatalf("expected 1 epic with %d tickets, got %+v", len(cases), epics)
	}
	for _, tk := range epics[0].Tickets {
		if tk.ReadErr == "" {
			t.Errorf("ticket %s loaded cleanly, want a read error", tk.Identifier)
		}
		if got := epics[0].RenderedStatus(tk); got != StatusError {
			t.Errorf("ticket %s rendered status = %v, want error", tk.Identifier, got.Word())
		}
	}
}

func TestLoad_DiscoversAlphabeticallySuffixedTicketNumbers(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"10a-first.md", "10b-second.md", "10c-third.md"} {
		id := name[:3]
		writeFile(t, filepath.Join(dir, "epic", "issues", name),
			"---\nid: \""+id+"\"\nstatus: open\ntype: implement\n---\n")
	}

	epics, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(epics) != 1 || len(epics[0].Tickets) != 3 {
		t.Fatalf("expected 3 suffixed tickets, got %+v", epics)
	}
	got := []string{epics[0].Tickets[0].DisplayNumber(), epics[0].Tickets[1].DisplayNumber(), epics[0].Tickets[2].DisplayNumber()}
	want := []string{"10a", "10b", "10c"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ticket identifiers = %v, want %v", got, want)
	}
}

func TestLoad_TicketMDFrontmatterSuppliesEpicFields(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "new-epic", "ticket.md"),
		"---\nstatus: open\nblocked_by:\n  - other\nbase: main\nstarted_at: 2026-01-02T03:04:05Z\ncompleted_at: 2026-01-03T03:04:05Z\n---\nPlan link.\n")
	writeFile(t, filepath.Join(dir, "new-epic", "issues", "01-first.md"),
		"---\nid: \"01\"\nstatus: open\ntype: implement\n---\nBody.\n")

	epics, err := Load(dir)
	if err != nil || len(epics) != 1 {
		t.Fatalf("Load = %v, %v", epics, err)
	}
	epic := epics[0]
	if !epic.HasTicketMD || epic.Status != "open" || epic.Base != "main" ||
		!reflect.DeepEqual(epic.BlockedBy, []string{"other"}) {
		t.Errorf("ticket.md fields not read: %+v", epic)
	}
	if d, ok := epic.CompletionDuration(); !ok || d != 24*time.Hour {
		t.Errorf("CompletionDuration = %v, %v", d, ok)
	}
	if len(epic.Tickets) != 1 {
		t.Errorf("want 1 child, got %d", len(epic.Tickets))
	}
}

func TestLoad_PRFields(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "with", "ticket.md"), "---\nstatus: open\npr_number: 42\npr_url: https://example.com/pr/42\n---\n# E\n")
	writeFile(t, filepath.Join(dir, "without", "ticket.md"), "---\nstatus: open\n---\n# E\n")

	epics, err := Load(dir)
	if err != nil || len(epics) != 2 {
		t.Fatalf("Load = %v, %v", epics, err)
	}
	for _, e := range epics {
		wantN, wantURL := 0, ""
		if e.Name == "with" {
			wantN, wantURL = 42, "https://example.com/pr/42"
		}
		if e.PRNumber != wantN || e.PRURL != wantURL {
			t.Errorf("%s: PR = %d %q, want %d %q", e.Name, e.PRNumber, e.PRURL, wantN, wantURL)
		}
	}
}

func TestLoad_RebaseFields(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "with", "ticket.md"), "---\nstatus: open\nrebase_state: rebasing\nrebase_reason: Rebasing on main\nrebase_push: pending\n---\n# E\n")
	writeFile(t, filepath.Join(dir, "without", "ticket.md"), "---\nstatus: open\n---\n# E\n")

	epics, err := Load(dir)
	if err != nil || len(epics) != 2 {
		t.Fatalf("Load = %v, %v", epics, err)
	}
	for _, e := range epics {
		want := [3]string{}
		if e.Name == "with" {
			want = [3]string{"rebasing", "Rebasing on main", "pending"}
		}
		if got := [3]string{e.RebaseState, e.RebaseReason, e.RebasePush}; got != want {
			t.Errorf("%s: rebase fields = %q, want %q", e.Name, got, want)
		}
	}
}

func TestLoad_ReadyEpicFields(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "with", "ticket.md"), "---\nstatus: open\nready_follow_ups: true\nremovable_blockers: [one, two]\n---\n# E\n")
	writeFile(t, filepath.Join(dir, "without", "ticket.md"), "---\nstatus: open\n---\n# E\n")

	epics, err := Load(dir)
	if err != nil || len(epics) != 2 {
		t.Fatalf("Load = %v, %v", epics, err)
	}
	for _, e := range epics {
		var wantReady bool
		var wantBlockers []string
		if e.Name == "with" {
			wantReady, wantBlockers = true, []string{"one", "two"}
		}
		if e.ReadyFollowUps != wantReady || !slices.Equal(e.RemovableBlockers, wantBlockers) {
			t.Errorf("%s: ready = %v %q, want %v %q", e.Name, e.ReadyFollowUps, e.RemovableBlockers, wantReady, wantBlockers)
		}
	}
}

func TestLoad_ArchiveAndBranchFields(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "with", "ticket.md"), "---\nstatus: open\narchived_at: 2026-01-02T03:04:05Z\narchived_workspace: w1\nbranch_name: foo\n---\n# E\n")
	writeFile(t, filepath.Join(dir, "without", "ticket.md"), "---\nstatus: open\n---\n# E\n")

	epics, err := Load(dir)
	if err != nil || len(epics) != 2 {
		t.Fatalf("Load = %v, %v", epics, err)
	}
	for _, e := range epics {
		want := Epic{}
		if e.Name == "with" {
			want.ArchivedAt = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			want.ArchivedWorkspace, want.BranchName = "w1", "foo"
		}
		if !e.ArchivedAt.Equal(want.ArchivedAt) || e.ArchivedWorkspace != want.ArchivedWorkspace || e.BranchName != want.BranchName {
			t.Errorf("%s: got %v %q %q", e.Name, e.ArchivedAt, e.ArchivedWorkspace, e.BranchName)
		}
	}
}

func TestLoad_RangeFields(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "with", "ticket.md"), "---\nstatus: open\nrange_base: aaa111\nrange_tip: bbb222\n---\n# E\n")
	writeFile(t, filepath.Join(dir, "without", "ticket.md"), "---\nstatus: open\n---\n# E\n")

	epics, err := Load(dir)
	if err != nil || len(epics) != 2 {
		t.Fatalf("Load = %v, %v", epics, err)
	}
	for _, e := range epics {
		wantBase, wantTip := "", ""
		if e.Name == "with" {
			wantBase, wantTip = "aaa111", "bbb222"
		}
		if e.RangeBase != wantBase || e.RangeTip != wantTip {
			t.Errorf("%s: got %q %q, want %q %q", e.Name, e.RangeBase, e.RangeTip, wantBase, wantTip)
		}
	}
}

func TestBranchHelpers(t *testing.T) {
	tests := []struct {
		name         string
		design       Epic
		branch, dsgn string
	}{
		{"unrenamed", Epic{Name: "foo"}, "foo", "foo-design"},
		{"renamed", Epic{Name: "foo-2", BranchName: "foo"}, "foo", "foo-design"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.design.Branch(); got != tt.branch {
				t.Errorf("Branch = %q, want %q", got, tt.branch)
			}
			if got := DesignBranch(tt.design); got != tt.dsgn {
				t.Errorf("DesignBranch = %q, want %q", got, tt.dsgn)
			}
		})
	}
}

func TestLoad_MergedAtRoundTrips(t *testing.T) {
	dir := t.TempDir()
	epicPath := filepath.Join(dir, "e")
	writeFile(t, filepath.Join(epicPath, "ticket.md"), "---\nstatus: open\n---\n# E\n")
	merged := time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC)
	if err := epicstamp.StampEpicMerged(epicPath, merged); err != nil {
		t.Fatalf("StampEpicMerged: %v", err)
	}

	epics, err := Load(dir)
	if err != nil || len(epics) != 1 {
		t.Fatalf("Load = %v, %v", epics, err)
	}
	if !epics[0].MergedAt.Equal(merged) {
		t.Errorf("MergedAt = %v, want %v", epics[0].MergedAt, merged)
	}
	if !epics[0].CompletedAt.IsZero() {
		t.Errorf("CompletedAt = %v, want zero", epics[0].CompletedAt)
	}
}

func TestLoad_LegacyPauseLoadsAsPausedAndMapEpicsStayUnshimmed(t *testing.T) {
	dir := t.TempDir()
	issue := func(epic, name, front string) {
		writeFile(t, filepath.Join(dir, epic, "issues", name), "---\nid: 01\n"+front+"type: implement\n---\n# T\n\n## Needs Answer\n\n**why** here\n")
	}
	issue("plain", "01-old.md", "status: needs-answer\npark_kind: blocked-pane\n")
	issue("plain", "02-old-repair.md", "status: needs-repair\npark_kind: land-conflict\n")
	issue("plain", "03-new.md", "status: paused\npause_reason: spinning\n")
	writeFile(t, filepath.Join(dir, "mapepic", "ticket.md"), "---\nkind: map\nstatus: open\n---\n# Map\n")
	issue("mapepic", "01-map.md", "status: needs-answer\n")

	epics, err := Load(dir)
	if err != nil || len(epics) != 2 {
		t.Fatalf("Load = %v, %v", epics, err)
	}
	byName := map[string]Epic{epics[0].Name: epics[0], epics[1].Name: epics[1]}
	want := []struct {
		status string
		reason schema.PauseReason
		render RenderedStatus
	}{
		{"paused", schema.PauseBlockedPane, StatusPausedAnswer},
		{"paused", schema.PauseMergeConflict, StatusPausedRepair},
		{"paused", schema.PauseSpinning, StatusPausedRepair},
	}
	for i, w := range want {
		got := byName["plain"].Tickets[i]
		if got.Status != w.status || got.PauseReason != w.reason || got.RawStatus() != w.render {
			t.Errorf("plain[%d] = %q/%q/%v, want %+v", i, got.Status, got.PauseReason, got.RawStatus(), w)
		}
	}
	if got := byName["mapepic"].Tickets[0].Status; got != "needs-answer" {
		t.Errorf("map-epic ticket status = %q, want it never Paused", got)
	}
}

func TestLoad_TicketMDKindMapMakesAMapEpic(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "map-epic", "ticket.md"),
		"---\nkind: map\nstatus: open\n---\n# Map\n\n## Destination\n")
	writeFile(t, filepath.Join(dir, "plain-epic", "ticket.md"), "---\nstatus: open\n---\nPlan link.\n")

	epics, err := Load(dir)
	if err != nil || len(epics) != 2 {
		t.Fatalf("Load = %v, %v", epics, err)
	}
	if m := epics[0]; !m.IsMap || m.Body != "# Map\n\n## Destination\n" {
		t.Errorf("kind: map epic: IsMap=%v Body=%q", m.IsMap, m.Body)
	}
	if p := epics[1]; p.IsMap || p.Body != "Plan link.\n" {
		t.Errorf("plain epic: IsMap=%v Body=%q", p.IsMap, p.Body)
	}
}

func TestLoad_SkipsReadingUnchangedTicketFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache-epic", "issues", "01-first.md")
	writeFile(t, path, "---\nid: \"01\"\nstatus: open\ntype: implement\n---\nBody.\n")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	reads := 0
	orig := readTicketFile
	readTicketFile = func(p string) ([]byte, error) { reads++; return orig(p) }
	t.Cleanup(func() { readTicketFile = orig })

	status := func() string {
		epics, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return epics[0].Tickets[0].Status
	}

	if got := status(); got != "open" || reads != 1 {
		t.Fatalf("first load: status=%q reads=%d, want open/1", got, reads)
	}
	if got := status(); got != "open" || reads != 1 {
		t.Fatalf("unchanged reload: status=%q reads=%d, want open/1", got, reads)
	}

	// "open" -> "done" keeps the size, so only the mtime tells it changed.
	writeFile(t, path, "---\nid: \"01\"\nstatus: done\ntype: implement\n---\nBody.\n")
	changed := old.Add(time.Minute)
	if err := os.Chtimes(path, changed, changed); err != nil {
		t.Fatal(err)
	}
	if got := status(); got != "done" || reads != 2 {
		t.Fatalf("edited reload: status=%q reads=%d, want done/2", got, reads)
	}
}

func TestListAgedOut_SkipsReadingUnchangedTicketFiles(t *testing.T) {
	dir := t.TempDir()
	path := AgedOutPath(dir, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), OneOffsEpic, "01-first.md")
	writeFile(t, path, "---\nid: \"01\"\nstatus: done\ntype: implement\n---\nBody.\n")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	reads := 0
	orig := readTicketFile
	readTicketFile = func(p string) ([]byte, error) { reads++; return orig(p) }
	t.Cleanup(func() { readTicketFile = orig })

	for i := range 2 {
		found, err := ListAgedOut(dir)
		if err != nil || len(found) != 1 || reads != 1 {
			t.Fatalf("listing %d: %d tickets, reads=%d, err %v; want 1 ticket, 1 read", i, len(found), reads, err)
		}
	}
}

func TestLoad_CachedTicketCarriesContentSum(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache-epic", "issues", "01-first.md")
	content := "---\nid: \"01\"\nstatus: open\ntype: implement\n---\nBody.\n"
	writeFile(t, path, content)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	for i := range 2 {
		epics, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := epics[0].Tickets[0].Sum, SumBytes([]byte(content)); got != want || got == "" {
			t.Fatalf("load %d: Sum=%q, want %q", i, got, want)
		}
	}
}

// writeArchivedEntry writes an archived epic's entry file, dated old enough
// for the cache to trust it.
func writeArchivedEntry(t *testing.T, scratch, epic, content string, mtime time.Time) string {
	t.Helper()
	path := filepath.Join(ArchiveDir(scratch), epic, "ticket.md")
	writeFile(t, path, content)
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	return path
}

func loadArchivedMeta(t *testing.T, scratch string) []Epic {
	t.Helper()
	epics, err := LoadArchivedMeta(scratch)
	if err != nil {
		t.Fatal(err)
	}
	return epics
}

func TestLoadArchivedMeta_MatchesLoadArchivedWithoutTickets(t *testing.T) {
	dir := t.TempDir()
	writeArchivedEntry(t, dir, "a-map", "---\nkind: map\ninitiative: big\nmilestone: one\narchived_at: 2026-03-01T00:00:00Z\n---\n# A map\n", time.Now().Add(-time.Hour))
	writeFile(t, filepath.Join(ArchiveDir(dir), "a-map", "issues", "01-first.md"), "---\nid: \"01\"\nstatus: done\ntype: implement\n---\nBody.\n")
	writeFile(t, filepath.Join(ArchiveDir(dir), "b-no-entry", "spec.md"), "Spec.\n")

	want, err := LoadArchived(dir)
	if err != nil {
		t.Fatal(err)
	}

	orig := readTicketFile
	readTicketFile = func(p string) ([]byte, error) {
		t.Errorf("read ticket file %s", p)
		return orig(p)
	}
	t.Cleanup(func() { readTicketFile = orig })

	got := loadArchivedMeta(t, dir)
	for i := range want {
		want[i] = want[i].WithTickets(nil)
		got[i] = got[i].WithTickets(got[i].Tickets)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("LoadArchivedMeta = %+v\nwant %+v", got, want)
	}
}

func TestLoadArchivedMeta_RereadsOnlyAChangedEntryFile(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-time.Hour)
	writeArchivedEntry(t, dir, "done-epic", "---\nstatus: open\n---\n", old)

	reads := 0
	orig := readEpicFile
	readEpicFile = func(p string) ([]byte, error) { reads++; return orig(p) }
	t.Cleanup(func() { readEpicFile = orig })

	check := func(step, status string, wantReads int) {
		t.Helper()
		epics := loadArchivedMeta(t, dir)
		if len(epics) != 1 || epics[0].Status != status || reads != wantReads {
			t.Fatalf("%s: epics=%+v reads=%d, want status %q and %d reads", step, epics, reads, status, wantReads)
		}
	}
	check("first load", "open", 1)
	check("unchanged", "open", 1)
	// Same size, so only the mtime tells it changed.
	writeArchivedEntry(t, dir, "done-epic", "---\nstatus: done\n---\n", old.Add(time.Minute))
	check("new mtime", "done", 2)
	writeArchivedEntry(t, dir, "done-epic", "---\nstatus: draft\n---\n", old.Add(time.Minute))
	check("new size", "draft", 3)

	if err := os.RemoveAll(filepath.Join(ArchiveDir(dir), "done-epic")); err != nil {
		t.Fatal(err)
	}
	if got := loadArchivedMeta(t, dir); len(got) != 0 {
		t.Fatalf("after removal: %+v, want no epics", got)
	}
}

func TestLoadOneOffs_ReadsOnlyTheOneOffEpics(t *testing.T) {
	dir := t.TempDir()
	for _, epic := range []string{OneOffsEpic, ArchivedOneOffsEpic, "alpha", "beta"} {
		writeFile(t, filepath.Join(dir, epic, "ticket.md"), "---\nstatus: open\n---\n")
	}

	var mu sync.Mutex
	var read []string
	orig := readEpicFile
	readEpicFile = func(p string) ([]byte, error) {
		mu.Lock()
		read = append(read, p)
		mu.Unlock()
		return orig(p)
	}
	t.Cleanup(func() { readEpicFile = orig })

	live, archived, err := LoadOneOffs(dir)
	if err != nil || live.Name != OneOffsEpic || archived.Name != ArchivedOneOffsEpic {
		t.Fatalf("LoadOneOffs = %q, %q, %v", live.Name, archived.Name, err)
	}
	want := []string{epicEntryPath(live.Path), epicEntryPath(archived.Path)}
	slices.Sort(want)
	slices.Sort(read)
	if !slices.Equal(read, want) {
		t.Errorf("entry reads = %v, want %v", read, want)
	}
}

func TestLoadOneOffs_AMissingDirectoryGivesTheZeroEpic(t *testing.T) {
	noOneOffs := t.TempDir()
	writeFile(t, filepath.Join(noOneOffs, "alpha", "ticket.md"), "---\nstatus: open\n---\n")
	notDirs := t.TempDir()
	writeFile(t, filepath.Join(notDirs, OneOffsEpic), "a file")
	writeFile(t, filepath.Join(notDirs, ArchivedOneOffsEpic), "a file")

	for name, dir := range map[string]string{
		"no one-off directories": noOneOffs,
		"files of those names":   notDirs,
		"no project directory":   filepath.Join(t.TempDir(), "missing"),
	} {
		live, archived, err := LoadOneOffs(dir)
		if err != nil || !reflect.DeepEqual(live, Epic{}) || !reflect.DeepEqual(archived, Epic{}) {
			t.Errorf("%s: LoadOneOffs = %+v, %+v, %v; want two zero epics", name, live, archived, err)
		}
	}
}

func TestLoadOneOffs_AStatFailureIsAnError(t *testing.T) {
	// A file in place of the project directory fails the stat with ENOTDIR.
	project := filepath.Join(t.TempDir(), "proj")
	writeFile(t, project, "a file")
	if _, _, err := LoadOneOffs(project); err == nil {
		t.Error("LoadOneOffs error = nil, want the stat failure")
	}
}

func TestLoadArchivedMeta_CallerCannotChangeTheCache(t *testing.T) {
	dir := t.TempDir()
	writeArchivedEntry(t, dir, "done-epic", `---
blocked_by: [other]
auto_merge: true
lines_added: 1
lines_removed: 2
total_tokens: 3
land_block_files: [a.go]
trunk_conflict_files: [b.go]
evolved_at: not-a-time
slices: [{epic: a-impl, branch: a-impl, stories: ["1"]}]
friction:
  pauses_by_reason: {stuck: 1}
  run_events: {start: 1}
  pause_endings: {person: 1}
  person_pause_secs: [5]
---
`, time.Now().Add(-time.Hour))

	scribble := func(e Epic) {
		e.BlockedBy[0] = "x"
		*e.AutoMerge = false
		*e.LinesAdded, *e.LinesRemoved, *e.TotalTokens = 9, 9, 9
		e.MergeBlockFiles[0], e.TrunkConflictFiles[0], e.FrontmatterErrs[0] = "x", "x", "x"
		e.Slices[0].Epic, e.Slices[0].Stories[0] = "x", "x"
		f := e.Friction
		f.PausesByReason["stuck"], f.RunEvents["start"], f.PauseEndings["person"] = 9, 9, 9
		f.PersonPauseSecs[0] = 9
		f.TotalPausedSecs = 9
	}
	want, err := LoadArchived(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Once on the value that filled the cache, once on a cached one.
	scribble(loadArchivedMeta(t, dir)[0])
	scribble(loadArchivedMeta(t, dir)[0])
	got := loadArchivedMeta(t, dir)[0]
	if !reflect.DeepEqual(got.WithTickets(nil), want[0].WithTickets(nil)) {
		t.Errorf("cached epic changed: %+v\nwant %+v", got, want[0])
	}
}

func TestLoad_ReadsSlicesInOrderAndKeepsAnEntryWithoutBranch(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "des", "ticket.md"),
		"---\nkind: map\nstatus: open\nslices:\n  - {epic: des-impl, branch: des-impl}\n  - {epic: des-2-impl}\n---\n")
	epics, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []sliceslist.Entry{{Epic: "des-impl", Branch: "des-impl"}, {Epic: "des-2-impl"}}
	if !reflect.DeepEqual(epics[0].Slices, want) {
		t.Errorf("Slices = %+v, want %+v", epics[0].Slices, want)
	}
}

func TestLoad_MalformedSlicesIsAFrontmatterErrorAndKeepsTheRest(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "des", "ticket.md"), "---\nkind: map\nstatus: open\nslices: nope\n---\n")
	epics, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := epics[0]
	if len(e.FrontmatterErrs) != 1 || !strings.HasPrefix(e.FrontmatterErrs[0], "slices:") {
		t.Errorf("FrontmatterErrs = %v, want one error naming slices", e.FrontmatterErrs)
	}
	if !e.IsMap || e.Status != "open" || len(e.Slices) != 0 {
		t.Errorf("kind/status/list = %v/%q/%v, want map/open/empty", e.IsMap, e.Status, e.Slices)
	}
}

func TestSliceIndex_FindsADesignOfAnArchivedDesignWithARenamedDirectory(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "live", "ticket.md"), "---\nkind: map\nstatus: open\nslices: [{epic: live-impl, branch: live-impl}]\n---\n")
	writeFile(t, filepath.Join(dir, ".archive", "two-2", "ticket.md"), "---\nkind: map\nstatus: done\nslices: [{epic: two-2-impl, branch: two-impl}]\n---\n")
	live, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	archived, err := LoadArchivedMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	ix := SliceIndex(live, archived)
	if c, ok := ix.DesignOf("two-2-impl"); !ok || c.Design != "two-2" || !c.Archived {
		t.Errorf("DesignOf(two-2-impl) = %+v %v, want archived two-2", c, ok)
	}
	if c, ok := ix.DesignOf("live-impl"); !ok || c.Design != "live" || c.Archived {
		t.Errorf("DesignOf(live-impl) = %+v %v, want live", c, ok)
	}
}

func TestLoad_DoesNotTrustRecentlyModifiedTicketFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache-epic", "issues", "01-first.md")
	writeFile(t, path, "---\nid: \"01\"\nstatus: open\ntype: implement\n---\nBody.\n")

	reads := 0
	orig := readTicketFile
	readTicketFile = func(p string) ([]byte, error) { reads++; return orig(p) }
	t.Cleanup(func() { readTicketFile = orig })

	for range 2 {
		if _, err := Load(dir); err != nil {
			t.Fatal(err)
		}
	}
	if reads != 2 {
		t.Fatalf("reads = %d, want 2: a file modified moments before caching must be re-read", reads)
	}
}
