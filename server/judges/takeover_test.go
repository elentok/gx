package judges_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// holdingJudges is a server whose fake judge of each follow-up in ids stays live.
func holdingJudges(t *testing.T, store string, ids ...string) *servertest.Harness {
	t.Helper()
	dir := t.TempDir()
	hold := filepath.Join(dir, "hold")
	if err := os.WriteFile(hold, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	scripts := map[string]judgeplay.Script{}
	for _, id := range ids {
		scripts[followUp(id).String()] = judgeplay.Script{Hold: true, Record: filepath.Join(dir, id+".jsonl")}
	}
	return serveJudging(t, store, agentfake.WorkerConfig{
		Hold: hold, HoldTimeout: "30s", Judge: &judgeplay.Config{Scripts: scripts},
	})
}

// liveJudge files follow-up 01 and returns the address of its running judge.
func liveJudge(t *testing.T, store string, h *servertest.Harness) string {
	t.Helper()
	write(t, store, tickets.FollowUpsEpic, "01", "slow-scan", servertest.TicketOpts{})
	judge := waitJudges(t, h, 1)[0].Address
	servertest.WaitState(t, 20*time.Second, "the running judge", func() (bool, string) {
		saved, _ := os.ReadFile(filepath.Join(h.StateDir, "runs.json"))
		return strings.Contains(string(saved), judge) && !strings.Contains(string(saved), `"launching"`), string(saved)
	})
	return judge
}

func judgeStatuses(t *testing.T, h *servertest.Harness) []string {
	t.Helper()
	var out []string
	for _, row := range listJudges(t, h) {
		out = append(out, string(row.Status))
	}
	return out
}

func waitNoLiveJudge(t *testing.T, h *servertest.Harness) {
	t.Helper()
	servertest.WaitState(t, 20*time.Second, "no live judge", func() (bool, string) {
		for _, row := range listJudges(t, h) {
			if s := string(row.Status); s != string(schema.StatusCancelled) && s != string(schema.StatusDone) {
				return false, s
			}
		}
		return true, ""
	})
}

func askingRows(t *testing.T, store string) []judges.Asking {
	t.Helper()
	dir := filepath.Join(store, "proj")
	epics, err := tickets.LoadResolved("proj", dir)
	if err != nil {
		t.Fatal(err)
	}
	return judges.AskingIn("proj", epics)
}

// ask makes the follow-up at path wait on judge's question.
func ask(t *testing.T, store, path, judge string) {
	t.Helper()
	full, err := json.Marshal(questionResult())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventJudgeResult, By: judge, Result: full}); err != nil {
		t.Fatal(err)
	}
	update(t, path, func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.JudgeState, tk.JudgeResult = judge, schema.JudgeStateAsking, schema.JudgeResultQuestion
	})
	if got := askingRows(t, store); len(got) != 1 {
		t.Fatalf("asking before the take-over = %+v, want one", got)
	}
}

// moveTo moves the follow-up as the CLI does: the file keeps the address it had
// as an original address.
func moveTo(t *testing.T, from, store, epic, id string) string {
	t.Helper()
	update(t, from, func(tk *schema.Ticket) { tk.OriginalAddress = schema.OriginalAddresses{followUp("01").String()} })
	dir := filepath.Join(store, "proj", epic, "issues")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(dir, id+"-slow-scan.md")
	renameLocked(t, from, to)
	return to
}

// renameLocked renames as a real move does: under the old file's ticket lock,
// so a write of the server cannot recreate the old file after the rename.
func renameLocked(t *testing.T, from, to string) {
	t.Helper()
	unlock, err := schema.LockTicket(from)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

func TestTakeOver_AStoreWriteClearsWhatTheJudgeLeft(t *testing.T) {
	t.Parallel()
	takeovers := map[string]func(t *testing.T, store, path string) string{
		"closed into the archive": func(t *testing.T, store, path string) string {
			update(t, path, func(tk *schema.Ticket) { tk.Status = schema.StatusCancelled })
			return moveTo(t, path, store, tickets.ArchivedFollowUpsEpic, "01")
		},
		"moved out": func(t *testing.T, store, path string) string {
			write(t, store, "later", "01", "other", servertest.TicketOpts{})
			return moveTo(t, path, store, "later", "05")
		},
		"claimed": func(t *testing.T, _, path string) string {
			update(t, path, func(tk *schema.Ticket) { tk.Status = schema.StatusClaimed })
			return path
		},
	}
	for takeName, takeOver := range takeovers {
		for _, phase := range []string{"running", "asking", "failed", "asked then cancelled", "asked then done"} {
			if phase == "failed" && takeName != "claimed" {
				continue
			}
			t.Run(takeName+" while "+phase, func(t *testing.T) {
				t.Parallel()
				store := t.TempDir()
				h := holdingJudges(t, store, "01")
				judge := liveJudge(t, store, h)
				path := followUpPath(store, "01", "slow-scan")
				if strings.HasPrefix(phase, "ask") {
					ask(t, store, path, judge)
				}
				if phase == "failed" || strings.HasPrefix(phase, "asked then") {
					ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
					defer cancel()
					if res, err := h.Client.Tickets.Cancel(ctx, judge, false); err != nil || res.Refused {
						t.Fatalf("cancel = %+v, %v", res, err)
					}
					waitNoLiveJudge(t, h)
				}
				if phase == "asked then done" {
					update(t, ticketFile(t, store, judge), func(tk *schema.Ticket) { tk.Status = schema.StatusDone })
				}

				path = takeOver(t, store, path)
				h.Server.Rescan()

				servertest.WaitState(t, 20*time.Second, "the judge fields cleared", func() (bool, string) {
					tk, err := schema.ParseTicket(path)
					if err != nil {
						return false, err.Error()
					}
					return tk.CurrentJudge == "" && tk.JudgeState == "" && tk.JudgeResult == "" && tk.JudgeCommit == "", tk.CurrentJudge + " " + string(tk.JudgeState) + " " + string(tk.JudgeResult)
				})
				if got := askingRows(t, store); len(got) != 0 {
					t.Errorf("needs you = %+v, want none", got)
				}
			})
		}
	}
}

func TestTakeOver_ReleasingAClaimStartsANewJudgeWithNoFailure(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	h := holdingJudges(t, store, "01")
	first := liveJudge(t, store, h)
	path := followUpPath(store, "01", "slow-scan")

	update(t, path, func(tk *schema.Ticket) { tk.Status = schema.StatusClaimed })
	h.Server.Rescan()
	waitNoLiveJudge(t, h)
	update(t, path, func(tk *schema.Ticket) { tk.Status = schema.StatusOpen })
	h.Server.Rescan()

	rows := waitJudges(t, h, 2)
	current := ""
	servertest.WaitState(t, 20*time.Second, "the new judge on the follow-up", func() (bool, string) {
		current = currentJudge(t, path)
		return current != "" && current != first, current
	})
	if len(rows) != 2 {
		t.Errorf("judges = %d, want the cancelled one and the new one", len(rows))
	}
	if reason, failed := failure(t, store, current); failed {
		t.Errorf("failure of the new judge = %q, want none", reason)
	}
	if skipsPace(t, store, current) {
		t.Error("the judge of a released claim skips the pace")
	}
}

func TestTakeOver_AResultGxAppliedStaysWhenTheFollowUpIsClaimed(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	h := holdingJudges(t, store, "01")
	judge := liveJudge(t, store, h)
	path := followUpPath(store, "01", "slow-scan")
	update(t, path, func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.JudgeState, tk.JudgeResult = judge, schema.JudgeStateResult, schema.JudgeResultReady
		tk.Status = schema.StatusClaimed
	})

	h.Server.Rescan()

	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	if tk.CurrentJudge != judge || tk.JudgeState != schema.JudgeStateResult || tk.JudgeResult != schema.JudgeResultReady {
		t.Errorf("judge fields = %q %q %q, want the applied result kept", tk.CurrentJudge, tk.JudgeState, tk.JudgeResult)
	}
}

func TestTakeOver_AResultGxAppliedKeepsItsLiveJudge(t *testing.T) {
	t.Parallel()
	oneReadyPart := readyResult(func(res *wirejudges.Result) { res.Parts = res.Parts[:1] })
	for name, c := range map[string]struct {
		result wirejudges.Result
		reuse  bool
	}{
		"ready, one part":  {oneReadyPart, false},
		"ready, two parts": {readyResult(), false},
		"close":            {closeAs(wirejudges.CloseFixed), true},
		"backlog":          {backlogResult(""), true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, judgeTicket := judging(t, nil)
			if got := r.submit(t, judge, judged, c.result); got.Refused {
				t.Fatalf("refused: %s", got.Message)
			}
			// The rescan lands before the run closes the Judge ticket.
			judgePath := filepath.Join(r.h.TicketStore, judge.Project, judge.Epic, "issues", "01-judge.md")
			update(t, judgePath, func(tk *schema.Ticket) { tk.Status = schema.StatusClaimed })
			if c.reuse {
				write(t, r.h.TicketStore, tickets.FollowUpsEpic, judged.ID, "reused", servertest.TicketOpts{Status: "claimed"})
			}
			var cancelled []string
			scanning := cancellingRig(t, r.h.TicketStore, r.h.StateDir, storeProjects(r.h.TicketStore), func(req wire.QueueRequest) { cancelled = append(cancelled, req.Address) })

			scanning.FollowUps.Scan()

			if len(cancelled) != 0 {
				t.Errorf("cancelled = %q, want the live judge left running", cancelled)
			}
			if got := judgeTicket().Status; got != schema.StatusClaimed {
				t.Errorf("judge status = %q, want it left claimed", got)
			}
		})
	}
}

// countingProjects counts the Dir calls. fails, when set, is a project whose Dir
// errors.
type countingProjects struct {
	storeProjects
	fails string
	dirs  map[string]int
}

func (c countingProjects) Dir(project string) (string, error) {
	c.dirs[project]++
	if project == c.fails {
		return "", errors.New("registry unreadable")
	}
	return c.storeProjects.Dir(project)
}

// takeOverRig is a Judges with a Cancel, which the take-over needs, and the
// state dir that holds its records.
func takeOverRig(t *testing.T, store string, projects judges.Projects) (*judges.Judges, string) {
	t.Helper()
	state := t.TempDir()
	return cancellingRig(t, store, state, projects, func(wire.QueueRequest) {}), state
}

// cancellingRig is a Judges over the records in state whose Cancel calls cancelled.
func cancellingRig(t *testing.T, store, state string, projects judges.Projects, cancelled func(wire.QueueRequest)) *judges.Judges {
	t.Helper()
	dir := filepath.Join(store, "proj")
	return judges.New(judges.Deps{
		StateDir: state,
		Log:      slog.New(slog.DiscardHandler),
		Projects: projects,
		Loaded: func() map[string][]tickets.Epic {
			epics, err := tickets.LoadResolved("proj", dir)
			if err != nil {
				t.Error(err)
			}
			return map[string][]tickets.Epic{dir: epics}
		},
		Cancel: func(req wire.QueueRequest) (wire.QueueResult, error) {
			cancelled(req)
			return wire.QueueResult{}, nil
		},
	})
}

// movingProjects runs *onDir, once, on the next Dir call.
type movingProjects struct {
	storeProjects
	onDir *func()
}

func (m movingProjects) Dir(project string) (string, error) {
	if f := *m.onDir; f != nil {
		*m.onDir = nil
		f()
	}
	return m.storeProjects.Dir(project)
}

func TestTakeOver_AFollowUpMovedDuringThePassHasItsFieldsCleared(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	var cancelled []string
	var onDir func()
	j := cancellingRig(t, store, t.TempDir(), movingProjects{storeProjects(store), &onDir}, func(req wire.QueueRequest) { cancelled = append(cancelled, req.Address) })

	// Judge 01's archived follow-up makes the pass call Dir: the close of 02 lands there.
	oneOff(t, store, j, "01", "done", "proj")
	closedFollowUp(t, store, "01", oneOffJudge("01"), schema.JudgeStateAsking)
	write(t, store, tickets.FollowUpsEpic, "02", "live", servertest.TicketOpts{Status: "cancelled"})
	live := followUpPath(store, "02", "live")
	update(t, live, func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.JudgeState = oneOffJudge("02").String(), schema.JudgeStateAsking
		tk.OriginalAddress = schema.OriginalAddresses{followUp("02").String()}
	})
	oneOff(t, store, j, "02", "open", "proj")
	archived := filepath.Join(store, "proj", tickets.ArchivedFollowUpsEpic, "issues", "02-live.md")
	onDir = func() { // armed after the setup, which calls Dir too
		_ = os.MkdirAll(filepath.Dir(archived), 0o755)
		renameLocked(t, live, archived)
	}

	j.FollowUps.Scan()

	if tk, err := schema.ParseTicket(archived); err != nil || tk.CurrentJudge != "" || tk.JudgeState != "" || tk.JudgeResult != "" || tk.JudgeCommit != "" {
		t.Errorf("judge fields of the archived follow-up = %+v, %v; want none", tk, err)
	}
	if want := oneOffJudge("02").String(); !slices.Contains(cancelled, want) {
		t.Errorf("cancelled = %v, want %s among them", cancelled, want)
	}
}

func oneOffJudge(id string) tickets.Address {
	return tickets.Address{Project: "proj", Epic: tickets.OneOffsEpic, ID: id}
}

// oneOff writes a judge one-off and its record, which judges follow-up id of project.
func oneOff(t *testing.T, store string, j *judges.Judges, id, status, project string) {
	t.Helper()
	write(t, store, tickets.OneOffsEpic, id, "judge", servertest.TicketOpts{Type: string(schema.TypeJudge), Status: status})
	of := followUp(id)
	of.Project = project
	if err := j.Create(oneOffJudge(id), of, ""); err != nil {
		t.Fatal(err)
	}
}

// closedFollowUp archives follow-up id, with judge still on it.
func closedFollowUp(t *testing.T, store, id string, judge tickets.Address, state schema.JudgeState) string {
	t.Helper()
	path := archive(t, store, id, "closed", "")
	update(t, path, func(tk *schema.Ticket) {
		tk.OriginalAddress = schema.OriginalAddresses{followUp(id).String()}
		tk.CurrentJudge, tk.JudgeState = judge.String(), state
	})
	return path
}

func settled(t *testing.T, state, id string) bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(state, "judges", url.QueryEscape(oneOffJudge(id).String())+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Settled bool `json:"settled"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	return saved.Settled
}

func TestTakeOver_ASettledJudgeIsNotLookedUpAgain(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	j, state := takeOverRig(t, store, countingProjects{storeProjects: storeProjects(store), fails: "gone", dirs: map[string]int{}})

	oneOff(t, store, j, "01", "done", "proj")
	cleared := closedFollowUp(t, store, "01", oneOffJudge("01"), schema.JudgeStateAsking)
	oneOff(t, store, j, "02", "cancelled", "proj")
	closedFollowUp(t, store, "02", oneOffJudge("99"), schema.JudgeStateAsking)
	oneOff(t, store, j, "03", "done", "proj")
	closedFollowUp(t, store, "03", oneOffJudge("03"), schema.JudgeStateResult)
	oneOff(t, store, j, "04", "done", "proj") // no follow-up at all
	oneOff(t, store, j, "05", "open", "proj")
	closedFollowUp(t, store, "05", oneOffJudge("99"), schema.JudgeStateAsking)
	oneOff(t, store, j, "06", "done", "gone")

	// A read-only folder fails the write that clears 01.
	issues := filepath.Dir(cleared)
	if err := os.Chmod(issues, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(issues, 0o755) })
	j.FollowUps.Scan()
	if settled(t, state, "01") {
		t.Error("01 is settled after a failed write")
	}
	if err := os.Chmod(issues, 0o755); err != nil {
		t.Fatal(err)
	}

	j.FollowUps.Scan()

	for id, want := range map[string]bool{"01": true, "02": true, "03": true, "04": true, "05": false, "06": false} {
		if got := settled(t, state, id); got != want {
			t.Errorf("%s settled = %v, want %v", id, got, want)
		}
	}
	if got := currentJudge(t, cleared); got != "" {
		t.Fatalf("current judge after the first scans = %q, want none", got)
	}
	update(t, cleared, func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.JudgeState = oneOffJudge("01").String(), schema.JudgeStateAsking
	})

	j.FollowUps.Scan()

	if got := currentJudge(t, cleared); got != oneOffJudge("01").String() {
		t.Errorf("current judge = %q, want the field of a settled judge left alone", got)
	}
}

func TestTakeOver_AnUnchangedRecordIsNotReadAgain(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	j, state := takeOverRig(t, store, storeProjects(store))
	oneOff(t, store, j, "01", "done", "proj")
	closedFollowUp(t, store, "01", oneOffJudge("01"), schema.JudgeStateAsking)
	j.FollowUps.Scan()
	if !settled(t, state, "01") {
		t.Fatal("01 is not settled after the first scan")
	}

	record := filepath.Join(state, "judges", url.QueryEscape(oneOffJudge("01").String())+".json")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(record, old, old); err != nil {
		t.Fatal(err)
	}
	j.FollowUps.Scan() // caches the aged record

	info, err := os.Stat(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte(strings.Repeat("x", int(info.Size()))), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(record, old, old); err != nil {
		t.Fatal(err)
	}
	write(t, store, tickets.FollowUpsEpic, "01", "back", servertest.TicketOpts{Status: "claimed"})
	back := followUpPath(store, "01", "back")
	update(t, back, func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.JudgeState = oneOffJudge("01").String(), schema.JudgeStateAsking
	})

	j.FollowUps.Scan()

	if got := currentJudge(t, back); got != "" {
		t.Errorf("current judge = %q, want it cleared from the cached record", got)
	}
}

func TestTakeOver_APassLoadsAProjectOnce(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	projects := countingProjects{storeProjects: storeProjects(store), dirs: map[string]int{}}
	j, _ := takeOverRig(t, store, projects)
	for _, id := range []string{"01", "02", "03"} {
		oneOff(t, store, j, id, "done", "proj")
		closedFollowUp(t, store, id, oneOffJudge(id), schema.JudgeStateAsking)
	}
	clear(projects.dirs)

	j.FollowUps.Scan()

	if got := projects.dirs["proj"]; got != 1 {
		t.Errorf("project loads in one pass = %d, want 1", got)
	}
}

// archive files follow-up id as the archive holds a closed one.
func archive(t *testing.T, store, id, slug string, result schema.JudgeResult) string {
	t.Helper()
	write(t, store, tickets.ArchivedFollowUpsEpic, id, slug, servertest.TicketOpts{Status: "cancelled"})
	path := filepath.Join(store, "proj", tickets.ArchivedFollowUpsEpic, "issues", id+"-"+slug+".md")
	update(t, path, func(tk *schema.Ticket) { tk.JudgeResult, tk.JudgeState = result, schema.JudgeStateResult })
	return path
}

func reopenedJudge(t *testing.T, h *servertest.Harness, address, note string) (reopened, judge string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := h.Client.Judges.ReopenFollowUp(ctx, address, note)
	if err != nil || res.Refused {
		t.Fatalf("reopen = %+v, %v", res, err)
	}
	return res.Reopened, waitJudges(t, h, 1)[0].Address
}

func TestReopen_StartsAJudgeThatHoldsTheNoteAndMayNotClose(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	keptBody := "\n## Seen again\n\n- an earlier note\n"
	write(t, store, tickets.FollowUpsEpic, "02", "kept", servertest.TicketOpts{Status: "claimed"})
	keptPath := followUpPath(store, "02", "kept")
	appendFile(t, keptPath, keptBody)
	before := read(t, keptPath)
	archive(t, store, "01", "stale", schema.JudgeResultClosedDuplicate)
	h := holdingJudges(t, store, "01", "03")

	reopened, judge := reopenedJudge(t, h, tickets.Address{Project: "proj", Epic: tickets.ArchivedFollowUpsEpic, ID: "01"}.String(), "it is back")

	addr, err := tickets.ParseAddress(reopened, tickets.AddressContext{})
	if err != nil || addr.Epic != tickets.FollowUpsEpic {
		t.Fatalf("reopened = %q, %v; want an address in follow-ups", reopened, err)
	}
	if got := currentJudge(t, filepath.Join(store, "proj", tickets.FollowUpsEpic, "issues", addr.ID+"-stale.md")); got != judge {
		t.Errorf("current judge = %q, want %q", got, judge)
	}
	if !skipsPace(t, store, judge) {
		t.Error("the judge of a reopen does not skip the pace")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	part, err := h.Client.Judges.Assignment(ctx, wirejudges.AssignmentRequest{Judge: judge, Part: 1})
	if err != nil || part.Refused {
		t.Fatalf("assignment = %+v, %v", part, err)
	}
	if !strings.Contains(part.Text, "it is back") {
		t.Errorf("assignment = %q, want the note", part.Text)
	}
	for n := 2; n <= part.Parts; n++ {
		if _, err := h.Client.Judges.Assignment(ctx, wirejudges.AssignmentRequest{Judge: judge, Part: n}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := h.Client.Judges.Submit(ctx, wirejudges.SubmitRequest{Judge: judge, FollowUp: reopened, Result: closeAs(wirejudges.CloseFixed)})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Refused || !strings.Contains(got.Message, "reopened") {
		t.Errorf("close submit = %+v, want a refusal that says the person reopened it", got)
	}
	if after := read(t, keptPath); after != before {
		t.Errorf("kept ticket = %q, want it unchanged from %q", after, before)
	}
}

func TestReopen_AllowsAReadyFollowUpThePersonClosedAsFixed(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, tickets.FollowUpsEpic, "02", "kept", servertest.TicketOpts{Status: "claimed"})
	path := archive(t, store, "01", "stale", schema.JudgeResultReady)
	appendFile(t, path, "\n## Resolution\n\n- reason: fixed\n")
	h := holdingJudges(t, store, "01", "03")

	reopened, _ := reopenedJudge(t, h, tickets.Address{Project: "proj", Epic: tickets.ArchivedFollowUpsEpic, ID: "01"}.String(), "back")

	if addr, err := tickets.ParseAddress(reopened, tickets.AddressContext{}); err != nil || addr.Epic != tickets.FollowUpsEpic {
		t.Errorf("reopened = %q, %v; want an address in follow-ups", reopened, err)
	}
}

func TestReopen_IsRefusedUnlessTheFollowUpWasClosed(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	h := holdingJudges(t, store)
	addresses := map[string]string{}
	for i, c := range []struct {
		name   string
		result schema.JudgeResult
	}{
		{"ready", schema.JudgeResultReady},
		{"backlog", schema.JudgeResultBacklog},
		{"question", schema.JudgeResultQuestion},
	} {
		id := string(rune('1' + i))
		archive(t, store, "0"+id, c.name, c.result)
		addresses["archived "+c.name] = tickets.Address{Project: "proj", Epic: tickets.ArchivedFollowUpsEpic, ID: "0" + id}.String()
	}
	write(t, store, tickets.FollowUpsEpic, "09", "open-one", servertest.TicketOpts{Status: "claimed"})
	addresses["still in follow-ups"] = followUp("09").String()

	for name, address := range addresses {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		res, err := h.Client.Judges.ReopenFollowUp(ctx, address, "")
		cancel()
		if err != nil || !res.Refused || res.Reopened != "" {
			t.Errorf("%s: reopen = %+v, %v; want a refusal", name, res, err)
		}
	}
	if got := judgeStatuses(t, h); len(got) != 0 {
		t.Errorf("judges = %q, want none", got)
	}
}
