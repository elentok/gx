package triagecmd_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/triage"
)

// triageAtWrite is a two-row Triage at step write; row 0 carries an answer.
func triageAtWrite(t *testing.T) (repo, project string, s triageShown) {
	t.Helper()
	repo, project = triageProjectDir(t)
	s = triageAtApprove(t, repo, true)
	mustRun(t, repo, "tickets", "triage", "row", "--row", s.Rows[0].Address,
		"--revision", strconv.Itoa(s.Revision), "--answer", "q1=beta")
	s = triageShow(t, repo)
	mustRun(t, repo, "tickets", "triage", "approve", "--revision", strconv.Itoa(s.Revision))
	return repo, project, triageShow(t, repo)
}

type locateOut struct {
	Position     string              `json:"position"`
	Address      string              `json:"address"`
	Path         string              `json:"path"`
	NewAddresses []string            `json:"newAddresses"`
	HasAnswers   bool                `json:"hasAnswers"`
	SeenAgain    bool                `json:"seenAgain"`
	Target       *triage.WriteTarget `json:"target"`
}

func triageLocate(t *testing.T, repo string, args ...string) locateOut {
	t.Helper()
	out, err := runIn(t, repo, append([]string{"tickets", "triage", "locate"}, args...)...)
	if err != nil {
		t.Fatalf("locate: %v", err)
	}
	var l locateOut
	if err := json.Unmarshal([]byte(out), &l); err != nil {
		t.Fatalf("locate json %q: %v", out, err)
	}
	return l
}

func followUpFile(project string) string {
	return filepath.Join(project, tickets.FollowUpsEpic, "issues", "01-f.md")
}

func ticketText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTriageLocate_ReportsEachPosition(t *testing.T) {
	repo, project, s := triageAtWrite(t)
	row := s.Rows[0].Address
	if got := triageLocate(t, repo, "--row", row); got.Position != "follow-ups" || got.HasAnswers {
		t.Errorf("in follow-ups = %+v", got)
	}

	src := followUpFile(project)
	moved := cmdtest.WriteEpicTicket(t, project, "ready-x", "05-f.md",
		"---\nid: \"05\"\nstatus: open\ntype: research\noriginal_address: \""+row+"\"\n---\n\n# Follow-up 01\n")
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	got := triageLocate(t, repo, "--row", row)
	if got.Position != "moved" || !strings.HasSuffix(got.Address, "ready-x/05") {
		t.Errorf("after move = %+v", got)
	}

	archived := cmdtest.WriteEpicTicket(t, project, tickets.ArchivedFollowUpsEpic, "01-f.md",
		"---\nid: \"01\"\nstatus: cancelled\ntype: research\n---\n\n# Follow-up 01\n\n## Resolution\n\n- reason: fixed\n"+tickets.OriginalLine(mustAddr(t, row))+"\n")
	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	if got := triageLocate(t, repo, "--row", row); got.Position != "archived" {
		t.Errorf("after close = %+v", got)
	}
	if err := os.Remove(archived); err != nil {
		t.Fatal(err)
	}
	if got := triageLocate(t, repo, "--row", row); got.Position != "missing" {
		t.Errorf("after delete = %+v", got)
	}
}

func TestTriageLocate_PromotedArchiveReportsNewAddresses(t *testing.T) {
	repo, project, s := triageAtWrite(t)
	row := s.Rows[0].Address
	for _, n := range []string{"05", "06"} {
		cmdtest.WriteEpicTicket(t, project, "ready-x", n+"-f.md",
			"---\nid: \""+n+"\"\nstatus: open\ntype: research\noriginal_address: \""+row+"\"\n---\n\n# New "+n+"\n")
	}
	cmdtest.WriteEpicTicket(t, project, tickets.ArchivedFollowUpsEpic, "01-f.md",
		"---\nid: \"01\"\nstatus: cancelled\ntype: research\n---\n\n# Follow-up 01\n\n## Resolution\n\n- reason: promoted\n"+tickets.OriginalLine(mustAddr(t, row))+"\n")
	if err := os.Remove(followUpFile(project)); err != nil {
		t.Fatal(err)
	}
	got := triageLocate(t, repo, "--row", row)
	if got.Position != "archived" || !strings.HasSuffix(got.Address, tickets.ArchivedFollowUpsEpic+"/01") ||
		len(got.NewAddresses) != 2 || !strings.HasSuffix(got.NewAddresses[0], "ready-x/05") || !strings.HasSuffix(got.NewAddresses[1], "ready-x/06") {
		t.Errorf("promoted archive = %+v", got)
	}
}

// A closed ticket can keep a follow-up address that another ticket now holds.
func TestTriageLocate_LiveFollowUpWinsOverArchivedHolder(t *testing.T) {
	for _, reason := range []string{"fixed", "promoted"} {
		t.Run(reason, func(t *testing.T) {
			repo, project, s := triageAtWrite(t)
			row, from := s.Rows[0].Address, s.Rows[1].Address
			archived := cmdtest.WriteEpicTicket(t, project, tickets.ArchivedFollowUpsEpic, "07-f.md",
				"---\nid: \"07\"\nstatus: cancelled\ntype: research\noriginal_address: \""+row+"\"\n---\n\n# Old\n\n## Resolution\n\n- reason: "+reason+"\n"+tickets.OriginalLine(mustAddr(t, row))+"\n")
			before := ticketText(t, archived)

			got := triageLocate(t, repo, "--row", row)
			if got.Position != "follow-ups" || got.Path != followUpFile(project) || len(got.NewAddresses) != 0 {
				t.Errorf("locate = %+v", got)
			}
			mustRun(t, repo, "tickets", "triage", "answers", "--row", row)
			mustRun(t, repo, "tickets", "triage", "seen-again", "--row", row, "--from", from)
			if text := ticketText(t, followUpFile(project)); !strings.Contains(text, "- which?: beta") || !strings.Contains(text, "seen again") {
				t.Errorf("live ticket not written:\n%s", text)
			}
			if after := ticketText(t, archived); after != before {
				t.Errorf("archived ticket changed:\n%s", after)
			}
		})
	}
}

func TestTriageLocate_MovedMapEpicFollowUpStaysMoved(t *testing.T) {
	repo, project, s := triageAtWrite(t)
	row := s.Rows[0].Address
	cmdtest.WriteEpicTicket(t, project, "map-x", "05-f.md",
		"---\nid: \"05\"\nstatus: open\ntype: research\noriginal_address: \""+row+"\"\n---\n\n# Moved\n")
	if err := os.Remove(followUpFile(project)); err != nil {
		t.Fatal(err)
	}
	got := triageLocate(t, repo, "--row", row)
	if got.Position != "moved" || len(got.NewAddresses) != 0 {
		t.Errorf("moved map-epic follow-up = %+v", got)
	}
}

func TestTriageLocate_FindsTheTicketInAnArchivedEpic(t *testing.T) {
	repo, project, s := triageAtWrite(t)
	row := s.Rows[0].Address
	cmdtest.WriteEpicTicket(t, project, "ready-x", "05-f.md",
		"---\nid: \"05\"\nstatus: open\ntype: research\noriginal_address: \""+row+"\"\n---\n\n# Moved\n")
	if err := os.Remove(followUpFile(project)); err != nil {
		t.Fatal(err)
	}
	mustRun(t, repo, "tickets", "triage", "write-state", "--row", row, "--state", "done",
		"--new-address", strings.Replace(row, "follow-ups/01", "ready-x/05", 1))
	archive := tickets.ArchiveDir(project)
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(project, "ready-x"), filepath.Join(archive, "ready-x")); err != nil {
		t.Fatal(err)
	}
	if got := triageLocate(t, repo, "--row", row); got.Position != "moved" || !strings.HasSuffix(got.Address, "ready-x/05") {
		t.Fatalf("archived epic = %+v", got)
	}
	mustRun(t, repo, "tickets", "triage", "answers", "--row", row)
	if text := ticketText(t, filepath.Join(archive, "ready-x", "issues", "05-f.md")); !strings.Contains(text, "- which?: beta") {
		t.Errorf("answer not written to the archived ticket:\n%s", text)
	}
}

func mustAddr(t *testing.T, s string) tickets.Address {
	t.Helper()
	a, err := tickets.ParseAddress(s, tickets.AddressContext{})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestTriageAnswers_RunTwiceWritesOnce(t *testing.T) {
	repo, project, s := triageAtWrite(t)
	row := s.Rows[0].Address
	for i := range 2 {
		if _, err := runIn(t, repo, "tickets", "triage", "answers", "--row", row); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	text := ticketText(t, followUpFile(project))
	if n := strings.Count(text, "- which?: beta"); n != 1 {
		t.Errorf("answer appears %d times in:\n%s", n, text)
	}
	if got := triageLocate(t, repo, "--row", row); !got.HasAnswers {
		t.Errorf("locate after answers = %+v", got)
	}
}

func TestTriageSeenAgain_RunTwiceAddsOneEntry(t *testing.T) {
	repo, project, s := triageAtWrite(t)
	keep, from := s.Rows[0].Address, s.Rows[1].Address
	if got := triageLocate(t, repo, "--row", keep, "--seen-from", from); got.SeenAgain {
		t.Fatalf("seen before write: %+v", got)
	}
	for i := range 2 {
		if _, err := runIn(t, repo, "tickets", "triage", "seen-again", "--row", keep, "--from", from); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	text := ticketText(t, followUpFile(project))
	if n := strings.Count(text, "seen again"); n != 1 {
		t.Errorf("seen-again entries = %d in:\n%s", n, text)
	}
	if got := triageLocate(t, repo, "--row", keep, "--seen-from", from); !got.SeenAgain {
		t.Errorf("locate after write = %+v", got)
	}
}

// A crash between a verb and its row save reruns the whole row: the answers and merge note skip,
// and the second move finds nothing to move instead of writing another ticket.
func TestTriageRerunAfterCrash_WritesNoSecondMoveNoteOrAnswers(t *testing.T) {
	repo, project, s := triageAtWrite(t)
	row, from := s.Rows[0].Address, s.Rows[1].Address
	cmdtest.WriteEpicTicket(t, project, "ready-x", "01-seed.md", "---\nid: \"01\"\nstatus: open\ntype: research\n---\n\n# Seed\n")
	// Tickets made by `gx tickets add` carry original_address, which locate follows through a move.
	src := followUpFile(project)
	if err := os.WriteFile(src, []byte(strings.Replace(ticketText(t, src), "---\n", "---\noriginal_address: \""+row+"\"\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	pass := func() error {
		for _, args := range [][]string{
			{"tickets", "triage", "answers", "--row", row},
			{"tickets", "triage", "seen-again", "--row", row, "--from", from},
			{"tickets", "move", tickets.FollowUpsEpic + "/01", "ready-x"},
		} {
			if _, err := runIn(t, repo, args...); err != nil {
				return err
			}
		}
		return nil
	}
	if err := pass(); err != nil {
		t.Fatalf("first pass: %v", err)
	}
	got := triageLocate(t, repo, "--row", row)
	if got.Position != "moved" {
		t.Fatalf("after move = %+v", got)
	}
	// The rerun starts from locate: a moved row is not moved again.
	if _, err := runIn(t, repo, "tickets", "triage", "answers", "--row", row); err != nil {
		t.Fatalf("answers rerun: %v", err)
	}
	if _, err := runIn(t, repo, "tickets", "triage", "seen-again", "--row", row, "--from", from); err != nil {
		t.Fatalf("seen-again rerun: %v", err)
	}
	_, moveErr := runIn(t, repo, "tickets", "move", tickets.FollowUpsEpic+"/01", "ready-x")
	files, err := filepath.Glob(filepath.Join(project, "ready-x", "issues", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Errorf("ready-x holds %d tickets after the rerun (move err %v), want 2: %v", len(files), moveErr, files)
	}
	for _, f := range files {
		text := ticketText(t, f)
		if !strings.Contains(text, row) {
			continue
		}
		if n := strings.Count(text, "- which?: beta"); n != 1 {
			t.Errorf("answer appears %d times in:\n%s", n, text)
		}
		if n := strings.Count(text, "seen again"); n != 1 {
			t.Errorf("seen-again entries = %d in:\n%s", n, text)
		}
		return
	}
	t.Errorf("no ticket in ready-x carries %s: %v", row, files)
}

func TestTriageWriteState_FailedKeepsRefusalAndRerunClearsIt(t *testing.T) {
	repo, project, s := triageAtWrite(t)
	row := s.Rows[0].Address
	mustRun(t, repo, "tickets", "triage", "write-state", "--row", row, "--state", "failed", "--refusal", "server-not-running")
	if got := rowWrite(t, repo, row); got.Write != "failed" || got.Refusal != "server-not-running" {
		t.Fatalf("failed row = %+v", got)
	}
	done := []string{"tickets", "triage", "write-state", "--row", row, "--state", "done", "--new-address", "p:ready-x/05,p:ready-x/06"}
	if _, err := runIn(t, repo, done...); err == nil {
		t.Fatal("done accepted with the new tickets missing")
	}
	cmdtest.WriteEpicTicket(t, project, "ready-x", "05-a.md", "---\nid: \"05\"\nstatus: open\ntype: research\n---\n\n# A\n")
	cmdtest.WriteEpicTicket(t, project, "ready-x", "06-b.md", "---\nid: \"06\"\nstatus: open\ntype: research\n---\n\n# B\n")
	if _, err := runIn(t, repo, done...); err == nil {
		t.Fatal("done accepted with the follow-up still open")
	}
	archived := filepath.Join(project, tickets.ArchivedFollowUpsEpic, "issues")
	if err := os.MkdirAll(archived, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(followUpFile(project), filepath.Join(archived, "01-f.md")); err != nil {
		t.Fatal(err)
	}
	mustRun(t, repo, done...)
	if got := rowWrite(t, repo, row); got.Write != "done" || got.Refusal != "" || strings.Join(got.NewAddresses, " ") != "p:ready-x/05 p:ready-x/06" {
		t.Errorf("rerun row = %+v", got)
	}
}

type rowState struct {
	Address      string   `json:"address"`
	Write        string   `json:"write"`
	Refusal      string   `json:"refusal"`
	NewAddresses []string `json:"newAddresses"`
}

func rowWrite(t *testing.T, repo, address string) rowState {
	t.Helper()
	out, err := runIn(t, repo, "tickets", "triage", "show", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		State string     `json:"state"`
		Rows  []rowState `json:"rows"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	for _, r := range v.Rows {
		if r.Address == address {
			return r
		}
	}
	t.Fatalf("no row %s", address)
	return rowState{}
}

func triageState(t *testing.T, repo string) string {
	t.Helper()
	out, err := runIn(t, repo, "tickets", "triage", "show", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	return v.State
}

func TestTriageLastPass_DoneNeedsTheFlagAndEveryRowSettled(t *testing.T) {
	repo, _, s := triageAtWrite(t)
	a, b := s.Rows[0].Address, s.Rows[1].Address
	state := func(row, st string) {
		t.Helper()
		mustRun(t, repo, "tickets", "triage", "write-state", "--row", row, "--state", st)
	}
	state(a, "done")
	state(b, "gone") // a gone row does not block done
	// Every row settled but the flag unset: a crash between the last row save and the last pass.
	if got := triageState(t, repo); got != "live" {
		t.Fatalf("flag unset: state = %q, want live", got)
	}
	mustRun(t, repo, "tickets", "triage", "last-pass")
	if got := triageState(t, repo); got != "done" {
		t.Errorf("flag set: state = %q, want done", got)
	}
}

func TestTriageLastPass_RowStillPendingKeepsItLive(t *testing.T) {
	repo, _, s := triageAtWrite(t)
	mustRun(t, repo, "tickets", "triage", "write-state", "--row", s.Rows[0].Address, "--state", "done")
	mustRun(t, repo, "tickets", "triage", "last-pass")
	if got := triageState(t, repo); got != "live" {
		t.Errorf("state = %q, want live", got)
	}
}

// editRecord changes the live record behind the CLI's back, standing in for
// the verbs of earlier steps.
func editRecord(t *testing.T, project string, fn func(*triage.Record)) {
	t.Helper()
	store := triage.NewStore(project)
	rec, err := store.LoadLive()
	if err != nil || rec == nil {
		t.Fatalf("load live: %v", err)
	}
	fn(rec)
	if err := store.Save(rec); err != nil {
		t.Fatal(err)
	}
}

func TestTriageEpics_BacklogRecordedWhenConfirmedAndRefusedWhenNot(t *testing.T) {
	repo, project, _ := triageAtWrite(t)
	editRecord(t, project, func(rec *triage.Record) {
		rec.Backlogs = []triage.Backlog{
			{Name: "tbl", Source: triage.BacklogTable},
			{Name: "ag", Source: triage.BacklogAgent},
		}
	})
	if _, err := runIn(t, repo, "tickets", "triage", "epics", "--backlog", "ag"); err == nil {
		t.Fatal("unconfirmed agent backlog accepted")
	}
	for _, want := range []string{"tbl new\n", "tbl known\n"} {
		out, err := runIn(t, repo, "tickets", "triage", "epics", "--backlog", "tbl")
		if err != nil || out != want {
			t.Fatalf("got %q, %v; want %q", out, err, want)
		}
	}
}

func TestTriageAnswers_AgentDecisionsAreWrittenOnce(t *testing.T) {
	repo, project, s := triageAtWrite(t)
	row := s.Rows[0].Address
	editRecord(t, project, func(rec *triage.Record) {
		rec.Decided = []triage.Decided{{RowID: row, Question: "where?", Choice: "here"}}
	})
	for i := range 2 {
		out, err := runIn(t, repo, "tickets", "triage", "answers", "--row", row)
		want := map[int]string{0: "written\n", 1: "already written\n"}[i]
		if err != nil || out != want {
			t.Fatalf("run %d = %q, %v; want %q", i, out, err, want)
		}
	}
	text := ticketText(t, followUpFile(project))
	if n := strings.Count(text, "- where?: here (decided by agent)"); n != 1 {
		t.Errorf("agent line appears %d times in:\n%s", n, text)
	}
}

func TestTriageLocate_UnreachedRowGetsItsFallbackBacklogAsGrilling(t *testing.T) {
	repo, project, s := triageAtWrite(t)
	row := s.Rows[1].Address
	editRecord(t, project, func(rec *triage.Record) {
		for i := range rec.Rows {
			if rec.Rows[i].Address == row {
				rec.Rows[i].Fallback = "backlog-fb"
				rec.Rows[i].Questions = []triage.Question{{ID: "uq", Text: "unreached?", Kind: triage.QuestionAsk, Options: []string{"a", "b"}, Default: "a"}}
			}
		}
	})
	got := triageLocate(t, repo, "--row", row)
	if got.Target == nil || got.Target.Epic != "backlog-fb" || got.Target.Type != "grilling" || !strings.Contains(got.Target.Question, "unreached?") {
		t.Fatalf("target = %+v", got.Target)
	}
}

func TestTriageEpics_RecordedBeforeEpicAddSoARerunIsKnown(t *testing.T) {
	repo, _, _ := triageAtWrite(t)
	out, err := runIn(t, repo, "tickets", "triage", "epics", "--ready", "ready-x", "--map", "m1")
	if err != nil || out != "ready-x new\nm1 new\n" {
		t.Fatalf("first = %q, %v", out, err)
	}
	out, err = runIn(t, repo, "tickets", "triage", "epics", "--ready", "ready-x", "--map", "m1")
	if err != nil || out != "ready-x known\nm1 known\n" {
		t.Fatalf("rerun = %q, %v", out, err)
	}
	if _, err := runIn(t, repo, "tickets", "triage", "epics", "--ready", "other"); err == nil {
		t.Error("a second ready epic was accepted")
	}
}

type moveLocateOut struct {
	Exists  bool     `json:"exists"`
	Move    []string `json:"move"`
	Claimed []string `json:"claimed"`
	Stamped bool     `json:"stamped"`
	Archive bool     `json:"archive"`
}

func moveLocate(t *testing.T, repo, epic string) moveLocateOut {
	t.Helper()
	out, err := runIn(t, repo, "tickets", "triage", "move-locate", "--epic", epic)
	if err != nil {
		t.Fatalf("move-locate: %v", err)
	}
	var l moveLocateOut
	if err := json.Unmarshal([]byte(out), &l); err != nil {
		t.Fatalf("move-locate json %q: %v", out, err)
	}
	return l
}

func writeBacklogEpic(t *testing.T, project, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(project, name, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmdtest.WriteTicketFile(t, filepath.Join(project, name, "ticket.md"), "---\nkind: backlog\n---\n\n# "+name+"\n")
}

func TestTriageMoves_SavedPendingAndAWaitingEpicIsRefused(t *testing.T) {
	repo, project := triageProjectDir(t)
	writeOldEpic(t, project, "old-a", "", triagedNote, "open", "claimed")
	writeOldEpic(t, project, "old-w", "", triagedNote, "claimed", "done")
	writeBacklogEpic(t, project, "backlog-a")
	rows := triageVerified(t, repo)

	if _, err := runInStdin(t, repo, `[{"oldEpic":"old-w","backlog":"backlog-a"}]`, "tickets", "triage", "moves"); err == nil {
		t.Fatal("an epic with a claimed ticket and nothing to move got a unit")
	}
	if _, err := runInStdin(t, repo, `[{"oldEpic":"old-a","backlog":"missing"}]`, "tickets", "triage", "moves"); err == nil {
		t.Fatal("an unknown backlog was accepted")
	}
	if _, err := runInStdin(t, repo, `[{"oldEpic":"old-a","backlog":"backlog-a"}]`, "tickets", "triage", "moves"); err != nil {
		t.Fatalf("moves: %v", err)
	}
	plan := `[{"rowId":"` + rows[0] + `","action":"ready"},{"rowId":"` + rows[1] + `","action":"ready"}]`
	if _, err := runInStdin(t, repo, plan, "tickets", "triage", "plan"); err != nil {
		t.Fatal(err)
	}
	out, err := runIn(t, repo, "tickets", "triage", "show", "--json")
	if err != nil || !strings.Contains(out, `"oldEpic": "old-a"`) || !strings.Contains(out, `"state": "pending"`) {
		t.Fatalf("show = %q, %v", out, err)
	}
}

func TestTriageMoveLocate_ReadsTheStoreSoARerunSkipsWhatHappened(t *testing.T) {
	repo, project := triageProjectDir(t)
	writeOldEpic(t, project, "old-a", "", triagedNote, "open", "draft", "claimed", "done")
	got := moveLocate(t, repo, "old-a")
	if !got.Exists || len(got.Move) != 2 || len(got.Claimed) != 1 || got.Archive || got.Stamped {
		t.Fatalf("locate = %+v", got)
	}
	writeOldEpic(t, project, "old-b", "completed_at: 2026-11-01T00:00:00Z\n", triagedNote, "done", "cancelled")
	got = moveLocate(t, repo, "old-b")
	if !got.Exists || len(got.Move) != 0 || !got.Archive || !got.Stamped {
		t.Fatalf("stamped locate = %+v", got)
	}
	if got := moveLocate(t, repo, "no-such"); got.Exists || got.Archive {
		t.Fatalf("missing locate = %+v", got)
	}
}

func TestTriageMoveState_SavesAtWriteRefusesBefore(t *testing.T) {
	repo, project := triageProjectDir(t)
	writeOldEpic(t, project, "old-a", "", triagedNote, "open")
	writeBacklogEpic(t, project, "backlog-a")
	rows := triageVerified(t, repo)
	if _, err := runInStdin(t, repo, `[{"oldEpic":"old-a","backlog":"backlog-a"}]`, "tickets", "triage", "moves"); err != nil {
		t.Fatal(err)
	}
	if _, err := runIn(t, repo, "tickets", "triage", "move-state", "--epic", "old-a", "--state", "done"); err == nil {
		t.Fatal("move-state accepted at route")
	}
	plan := `[{"rowId":"` + rows[0] + `","action":"ready"},{"rowId":"` + rows[1] + `","action":"ready"}]`
	if _, err := runInStdin(t, repo, plan, "tickets", "triage", "plan"); err != nil {
		t.Fatal(err)
	}
	s := triageShow(t, repo)
	mustRun(t, repo, "tickets", "triage", "approve", "--revision", strconv.Itoa(s.Revision))
	mustRun(t, repo, "tickets", "triage", "move-state", "--epic", "old-a", "--state", "failed", "--error", "needs-yes")
	out, err := runIn(t, repo, "tickets", "triage", "show", "--json")
	if err != nil || !strings.Contains(out, "needs-yes") {
		t.Fatalf("show = %q, %v", out, err)
	}
}
