package followuplist_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/followuplist"
	"github.com/elentok/gx/server/judgepace"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/judges/judgestest"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

type diskProjects struct{ store string }

func (p diskProjects) Epics(project string) ([]tickets.Epic, error) {
	return tickets.LoadResolved(project, filepath.Join(p.store, project))
}

// fakeJudges holds back follow-ups with the named source.
type fakeJudges struct {
	waiting map[string][]string
}

func realJudges(store string) followuplist.Judges {
	return judges.New(judges.Deps{Projects: storeDirs(store)}).FollowUps
}

func (f fakeJudges) waitingOn(sources []string) []string {
	var out []string
	for _, s := range sources {
		out = append(out, f.waiting[s]...)
	}
	return out
}

// put writes a ticket file with the given frontmatter lines and body, and the epic's
// ticket.md with epicFront on its first write.
func put(t *testing.T, store, project, epic, epicFront, id, front, body string) {
	t.Helper()
	dir := filepath.Join(store, project, epic)
	if err := os.MkdirAll(filepath.Join(dir, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(store, project, "project.json"): `{"name":"` + project + `"}`,
		filepath.Join(dir, "ticket.md"):               "---\nstatus: open\n" + epicFront + "---\n",
	} {
		if _, err := os.Stat(path); err != nil {
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	file := "---\nid: \"" + id + "\"\n" + front + "---\n\n# t" + id + "\n\n" + body
	if err := os.WriteFile(filepath.Join(dir, "issues", id+"-t"+id+".md"), []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
}

var paceNext = time.Date(2026, 3, 1, 11, 0, 0, 0, time.UTC)

// paceHolding holds the named judges on the hourly limit until paceNext.
func paceHolding(judges ...string) func() judgepace.Asker {
	return func() judgepace.Asker {
		return func(addr tickets.Address, _ tickets.Ticket) judgepace.Answer {
			if !slices.Contains(judges, addr.String()) {
				return judgepace.Answer{}
			}
			return judgepace.Answer{Held: true, Cause: wirelist.FollowUpPaceCauseHourlyLimit, Next: paceNext}
		}
	}
}

func TestList_PaceFieldsOnlyOnAWaitingRowWithAHeldJudge(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	judge := func(id, status string) string {
		put(t, store, "p", tickets.OneOffsEpic, "", id, "status: "+status+"\ntype: judge\n", "")
		return "p:" + tickets.OneOffsEpic + "/" + id
	}
	held, claimed, failed := judge("01", "open"), judge("02", "claimed"), judge("03", "cancelled")
	asking, free := judge("04", "open"), judge("05", "draft")
	followUp := func(id, front string) {
		put(t, store, "p", tickets.FollowUpsEpic, "", id, "status: open\ntype: implement\n"+front, "")
	}
	followUp("01", "current_judge: "+held+"\n")
	followUp("02", "current_judge: "+claimed+"\n")
	followUp("03", "current_judge: "+failed+"\n")
	judgestest.WriteAskingFollowUp(t, store, "p", "04", asking, "which way?")
	followUp("05", "current_judge: "+free+"\n")
	followUp("06", "")
	followUp("07", "source_epics: [p:epic-a]\n")

	l := &followuplist.Lister{
		ProjectCache: tickets.NewProjectCache(store, nil), Projects: diskProjects{store},
		Judges:    realJudges(store),
		WaitingOn: func([]string) []string { return []string{"p:epic-a"} },
		Pace:      paceHolding(held, claimed, failed, asking),
	}
	got, err := l.List(wirelist.FollowUpQuery{})
	if err != nil {
		t.Fatal(err)
	}
	rows := slices.Concat(got.Asking, got.Failed, got.Judging, got.Waiting)
	if len(rows) != 7 {
		t.Fatalf("rows = %v, want 7", addresses(rows))
	}
	for _, r := range rows {
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if r.Address == "p:follow-ups/01" {
			if r.PaceCause != wirelist.FollowUpPaceCauseHourlyLimit || !r.NextStart.Equal(paceNext) {
				t.Errorf("held row = %s, want the hourly limit until %s", raw, paceNext)
			}
			continue
		}
		if strings.Contains(string(raw), "pace_cause") || strings.Contains(string(raw), "next_start") {
			t.Errorf("row = %s, want no pace fields", raw)
		}
	}
}

// noPace holds no judge.
func noPace() judgepace.Asker {
	return func(tickets.Address, tickets.Ticket) judgepace.Answer { return judgepace.Answer{} }
}

func list(t *testing.T, store string, j fakeJudges, q wirelist.FollowUpQuery) wirelist.FollowUpList {
	t.Helper()
	l := &followuplist.Lister{ProjectCache: tickets.NewProjectCache(store, nil), Projects: diskProjects{store}, Judges: realJudges(store), WaitingOn: j.waitingOn, Pace: noPace}
	got, err := l.List(q)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func addresses(rows []wirelist.FollowUpRow) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Address)
	}
	return out
}

func judgeOneOff(t *testing.T, store, id, claimedAt string) {
	t.Helper()
	put(t, store, "p", tickets.OneOffsEpic, "", id, "status: claimed\ntype: judge\nclaimed_at: "+claimedAt+"\n", "")
}

func cancelledJudge(t *testing.T, store, id, claimedAt string) {
	t.Helper()
	put(t, store, "p", tickets.OneOffsEpic, "", id, "status: cancelled\ntype: judge\nclaimed_at: "+claimedAt+"\n", "")
}

// heldProjects always answers with the epics it was given.
type heldProjects []tickets.Epic

func (p heldProjects) Epics(string) ([]tickets.Epic, error) { return p, nil }

// storeDirs is what the judges service reads of the project registry.
type storeDirs string

func (s storeDirs) Dir(project string) (string, error) {
	return filepath.Join(string(s), project), nil
}

func (s storeDirs) ProjectFile(string) (config.ProjectFile, error) {
	return config.ProjectFile{}, nil
}

func TestList_JudgeFailureComesFromTheLoadedEpics(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	put(t, store, "p", tickets.FollowUpsEpic, "", "01", "status: open\ntype: implement\ncurrent_judge: p:one-offs/10\n", "")
	put(t, store, "p", tickets.OneOffsEpic, "", "10", "status: cancelled\ntype: judge\n", "")
	epics, err := diskProjects{store}.Epics("p")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(store, "p", tickets.OneOffsEpic, "issues", "10-t10.md")); err != nil {
		t.Fatal(err)
	}
	l := &followuplist.Lister{
		ProjectCache: tickets.NewProjectCache(store, nil), Projects: heldProjects(epics),
		Judges: realJudges(store), Pace: noPace,
	}

	got, err := l.List(wirelist.FollowUpQuery{})
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Failed) != 1 || got.Failed[0].Reason != "cancelled" {
		t.Errorf("failed = %+v, judging = %+v; want one cancelled failure", got.Failed, got.Judging)
	}
}

// archivedFront is the frontmatter of an archived follow-up a judge closed as fixed.
const archivedFront = "status: done\ntype: implement\njudge_state: result\njudge_result: closed-fixed\n"

func TestList_ResultsComeFromTheLoadedEpics(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	put(t, store, "p", tickets.ArchivedFollowUpsEpic, "", "01", archivedFront, resolution("fixed", "done in abc"))
	put(t, store, "p", "backlog", "kind: backlog\n", "02", "status: open\ntype: implement\njudge_state: result\njudge_result: backlog\n", "")
	epics, err := diskProjects{store}.Epics("p")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{
		filepath.Join(tickets.ArchivedFollowUpsEpic, "issues", "01-t01.md"), filepath.Join("backlog", "issues", "02-t02.md"),
	} {
		if err := os.Remove(filepath.Join(store, "p", f)); err != nil {
			t.Fatal(err)
		}
	}
	l := &followuplist.Lister{
		ProjectCache: tickets.NewProjectCache(store, nil), Projects: heldProjects(epics), Judges: realJudges(store), Pace: noPace,
	}

	got, err := l.List(wirelist.FollowUpQuery{})
	if err != nil {
		t.Fatal(err)
	}

	if got.ResultTotal != 2 {
		t.Errorf("results = %+v, want the archived and the backlog result", got.Results)
	}
}

func TestOpen_HasTheOpenGroupsAndReadyCountsAndNoResults(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	put(t, store, "p", tickets.FollowUpsEpic, "", "01", "status: open\ntype: implement\n", "")
	put(t, store, "p", tickets.ArchivedFollowUpsEpic, "", "02", archivedFront, resolution("fixed", "done"))
	put(t, store, "p", "backlog", "kind: backlog\n", "03", "status: open\ntype: implement\njudge_state: result\njudge_result: backlog\n", "")
	put(t, store, "p", "ready", "ready_follow_ups: true\n", "04", "status: open\ntype: implement\noriginal_address: p:follow-ups/04\n", "")
	l := &followuplist.Lister{
		ProjectCache: tickets.NewProjectCache(store, nil), Projects: diskProjects{store}, Judges: realJudges(store), Pace: noPace,
		WaitingOn: func([]string) []string { return nil },
	}
	full, err := l.List(wirelist.FollowUpQuery{})
	if err != nil {
		t.Fatal(err)
	}

	got, err := l.Open()
	if err != nil {
		t.Fatal(err)
	}

	if full.ResultTotal != 2 || len(full.ReadyEpics) != 1 {
		t.Fatalf("full list = %+v, want 2 results and 1 Ready epic", full)
	}
	if got.ResultTotal != 0 || len(got.Results) != 0 {
		t.Errorf("results = %+v, want none", got.Results)
	}
	if !slices.Equal(addresses(got.Waiting), addresses(full.Waiting)) || len(got.Waiting) != 1 || !slices.Equal(got.ReadyEpics, full.ReadyEpics) {
		t.Errorf("open = %+v, want the full list's open groups and Ready counts", got)
	}
}

func TestList_EmptyGroupsEncodeAsArrays(t *testing.T) {
	t.Parallel()
	for name, store := range map[string]string{"no projects": t.TempDir()} {
		raw, err := json.Marshal(list(t, store, fakeJudges{}, wirelist.FollowUpQuery{}))
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"asking", "failed", "judging", "waiting", "results", "projects", "ready_epics"} {
			if got := string(fields[key]); got != "[]" {
				t.Errorf("%s: %s = %s, want []", name, key, got)
			}
		}
	}
}

func TestList_RowCarriesTheFirstParagraphOfItsProblem(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	put(t, store, "p", tickets.FollowUpsEpic, "", "04", "status: draft\ntype: implement\n",
		"## Source\n\nhere\n\n## Problem\n\nThe total counts\nhidden rows.\n\nMore detail.\n\n## Evidence\n\nx\n")
	got := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{})
	if len(got.Waiting) != 1 || got.Waiting[0].Problem != "The total counts hidden rows." {
		t.Errorf("waiting = %+v", got.Waiting)
	}
}

func TestList_OpenFollowUpsFallInOneGroupEach(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	judgestest.WriteAskingFollowUp(t, store, "p", "01", "p:one-offs/10", "which way?")
	put(t, store, "p", tickets.FollowUpsEpic, "", "02", "status: open\ntype: implement\ncurrent_judge: p:one-offs/11\n", "")
	put(t, store, "p", tickets.FollowUpsEpic, "", "03", "status: open\ntype: implement\ncurrent_judge: p:one-offs/12\n", "")
	put(t, store, "p", tickets.FollowUpsEpic, "", "04", "status: draft\ntype: implement\nsource_epics: [p:big]\n", "")
	put(t, store, "p", tickets.FollowUpsEpic, "", "05", "status: open\ntype: implement\ncurrent_judge: p:one-offs/13\njudge_state: result\njudge_result: ready\n", "")
	put(t, store, "p", tickets.FollowUpsEpic, "", "06", "status: claimed\ntype: implement\n", "")
	cancelledJudge(t, store, "11", "2026-01-02T00:00:00Z")
	judgeOneOff(t, store, "12", "2026-01-03T00:00:00Z")
	// An older judging row comes first.
	put(t, store, "p", tickets.FollowUpsEpic, "", "07", "status: open\ntype: implement\ncurrent_judge: p:one-offs/14\n", "")
	judgeOneOff(t, store, "14", "2026-01-01T00:00:00Z")

	j := fakeJudges{waiting: map[string][]string{"p:big": {"p:big"}}}
	got := list(t, store, j, wirelist.FollowUpQuery{})

	if want := []string{"p:follow-ups/01"}; !slices.Equal(addresses(got.Asking), want) {
		t.Errorf("asking = %v, want %v", addresses(got.Asking), want)
	}
	q := got.Asking[0].Question
	if q == nil || q.Text != "which way?" || q.Recommended != "a" || !slices.Equal(q.Options, []string{"a", "b"}) || got.Asking[0].Since.IsZero() {
		t.Errorf("asking row = %+v", got.Asking[0])
	}
	if want := []string{"p:follow-ups/02"}; !slices.Equal(addresses(got.Failed), want) {
		t.Errorf("failed = %v, want %v", addresses(got.Failed), want)
	}
	if f := got.Failed[0]; f.Reason != "cancelled" || f.Judge != "p:one-offs/11" || !f.Since.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("failed row = %+v", f)
	}
	if want := []string{"p:follow-ups/07", "p:follow-ups/03"}; !slices.Equal(addresses(got.Judging), want) {
		t.Errorf("judging (oldest first) = %v, want %v", addresses(got.Judging), want)
	}
	if want := []string{"p:follow-ups/04"}; !slices.Equal(addresses(got.Waiting), want) || !slices.Equal(got.Waiting[0].WaitingOn, []string{"p:big"}) {
		t.Errorf("waiting = %+v", got.Waiting)
	}
	if got.Questions != 1 || got.Failures != 1 || got.InProgress != 3 {
		t.Errorf("counts = %d, %d, %d; want 1, 1, 3", got.Questions, got.Failures, got.InProgress)
	}
	if len(got.Results) != 0 || !slices.Equal(got.Projects, []string{"p"}) {
		t.Errorf("results = %v, projects = %v", got.Results, got.Projects)
	}
}

func TestList_AJudgeThatHasNotStartedIsWaiting(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	put(t, store, "p", tickets.FollowUpsEpic, "", "01", "status: open\ntype: implement\ncurrent_judge: p:one-offs/11\n", "")
	put(t, store, "p", tickets.FollowUpsEpic, "", "02", "status: open\ntype: implement\ncurrent_judge: p:one-offs/12\n", "")
	put(t, store, "p", tickets.OneOffsEpic, "", "11", "status: open\ntype: judge\n", "")
	judgeOneOff(t, store, "12", "2026-01-03T00:00:00Z")

	got := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{})

	if want := []string{"p:follow-ups/02"}; !slices.Equal(addresses(got.Judging), want) {
		t.Errorf("judging = %v, want %v", addresses(got.Judging), want)
	}
	if want := []string{"p:follow-ups/01"}; !slices.Equal(addresses(got.Waiting), want) {
		t.Errorf("waiting = %v, want %v", addresses(got.Waiting), want)
	}
	if got.InProgress != 2 {
		t.Errorf("in progress = %d, want 2", got.InProgress)
	}
}

func TestList_ProjectFilterCutsRowsAndCountsButNotTheProjectList(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	judgestest.WriteAskingFollowUp(t, store, "a", "01", "a:one-offs/1", "q")
	put(t, store, "b", tickets.FollowUpsEpic, "", "01", "status: open\ntype: implement\n", "")

	got := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{Projects: []string{"b"}})

	if len(got.Asking) != 0 || got.Questions != 0 || got.InProgress != 1 || len(got.Waiting) != 1 {
		t.Errorf("filtered list = %+v", got)
	}
	if !slices.Equal(got.Projects, []string{"a", "b"}) {
		t.Errorf("projects = %v, want both", got.Projects)
	}
}

func TestList_TextFilterMatchesTitleOrNumberButNotTheCounts(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	open := "status: open\ntype: implement\n"
	closed := "status: done\ntype: implement\ndone_at: 2026-02-0%dT00:00:00Z\njudge_state: result\njudge_result: closed-fixed\n"
	titled := func(project, epic, id, title, front, body string) {
		put(t, store, project, epic, "", id, front, body)
		path := filepath.Join(store, project, epic, "issues", id+"-t"+id+".md")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(raw), "# t"+id, "# "+title, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	titled("a", tickets.FollowUpsEpic, "1052", "Crash on Save", open, "")
	titled("a", tickets.FollowUpsEpic, "2000", "Other", open, "")
	titled("a", tickets.ArchivedFollowUpsEpic, "01", "Old crash", fmt.Sprintf(closed, 1), resolution("fixed", "n"))
	titled("a", tickets.ArchivedFollowUpsEpic, "02", "Newer", fmt.Sprintf(closed, 2), resolution("fixed", "n"))
	titled("b", tickets.FollowUpsEpic, "01", "crash in b", open, "")

	for _, tc := range []struct {
		text    string
		waiting []string
		results []string
	}{
		// The older match is found though the limit keeps one result.
		{"  CRASH ", []string{"a:follow-ups/1052"}, []string{"a:follow-ups-archived/01"}},
		{"05", []string{"a:follow-ups/1052"}, nil},
		{"follow-ups", nil, nil},
	} {
		got := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{Projects: []string{"a"}, Text: tc.text, Limit: 1})

		var results []string
		for _, r := range got.Results {
			results = append(results, r.Address)
		}
		if !slices.Equal(addresses(got.Waiting), tc.waiting) || !slices.Equal(results, tc.results) || got.ResultTotal != len(tc.results) {
			t.Errorf("%q: waiting = %v, results = %v of %d; want %v, %v", tc.text, addresses(got.Waiting), results, got.ResultTotal, tc.waiting, tc.results)
		}
		if got.InProgress != 2 || !slices.Equal(got.Projects, []string{"a", "b"}) {
			t.Errorf("%q: in progress = %d, projects = %v; want them unfiltered", tc.text, got.InProgress, got.Projects)
		}
	}
}

func resolution(reason, note string) string {
	return "## Resolution\n\n" + schema.Resolution{Reason: reason, Note: note}.Render()
}

func TestList_OutcomeRules(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	arch := tickets.ArchivedFollowUpsEpic
	done := "status: done\ntype: implement\ndone_at: 2026-02-0%dT00:00:00Z\n"
	put(t, store, "p", arch, "", "01", fmt.Sprintf(done, 1)+"judge_state: result\njudge_result: closed-fixed\n", resolution("fixed", "landed in abc"))
	put(t, store, "p", arch, "", "02", fmt.Sprintf(done, 2)+"judge_state: result\njudge_result: closed-obsolete\n", resolution("not-worth-it", "too small"))
	// The person closed a promoted follow-up in its Ready epic as fixed.
	put(t, store, "p", arch, "", "03", fmt.Sprintf(done, 3)+"judge_state: result\njudge_result: ready\n", resolution("fixed", "done by hand"))
	put(t, store, "p", arch, "", "04", fmt.Sprintf(done, 4)+"judge_state: result\njudge_result: ready\noriginal_address: p:follow-ups/04\n", resolution("promoted", ""))
	// Taken over before a result, and closed with no judge: absent.
	put(t, store, "p", arch, "", "05", fmt.Sprintf(done, 5), resolution("fixed", "by me"))
	put(t, store, "p", arch, "", "06", fmt.Sprintf(done, 6), resolution("obsolete", ""))
	put(t, store, "p", "ready", "ready_follow_ups: true\n", "01", "status: open\ntype: implement\noriginal_address: p:follow-ups/04\n",
		"## Follow-ups\n\n### From p:follow-ups/04\n\n#### Decisions\n\n- picked a (decided by agent)\n")
	put(t, store, "p", "backlog", "kind: backlog\n", "01", "status: open\ntype: implement\njudge_state: result\njudge_result: backlog\n", "")
	put(t, store, "p", "backlog", "kind: backlog\n", "02", "status: open\ntype: implement\n", "")

	got := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{})

	type res struct {
		outcome    wirelist.FollowUpOutcome
		reopenable bool
		detail     string
	}
	have := map[string]res{}
	for _, r := range got.Results {
		have[r.Address] = res{r.Outcome, r.Reopenable, r.Detail}
	}
	want := map[string]res{
		"p:follow-ups-archived/01": {wirelist.FollowUpOutcomeFixed, true, "landed in abc"},
		"p:follow-ups-archived/02": {wirelist.FollowUpOutcomeNotWorthIt, false, "too small"},
		"p:follow-ups-archived/03": {wirelist.FollowUpOutcomeFixed, true, "done by hand"},
		"p:follow-ups-archived/04": {wirelist.FollowUpOutcomeReady, false, "p:ready/01"},
		"p:backlog/01":             {wirelist.FollowUpOutcomeBacklog, false, "p:backlog/01"},
	}
	if fmt.Sprint(have) != fmt.Sprint(want) {
		t.Errorf("results = %v, want %v", have, want)
	}
	if got.ResultTotal != 5 || got.Results[0].Address != "p:follow-ups-archived/04" {
		t.Errorf("total = %d, first = %s; want 5, newest first", got.ResultTotal, got.Results[0].Address)
	}
	for _, r := range got.Results {
		if r.Address == "p:follow-ups-archived/04" && (r.Ticket != "p:ready/01" || !r.DecidedByAgent) {
			t.Errorf("ready result = %+v", r)
		}
	}
}

func TestList_DuplicateDetailIsTheNoteAlone(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	body := "## Resolution\n\n" + schema.Resolution{Reason: "duplicate", Kept: "p:follow-ups/9", Note: "same bug", Original: "p:follow-ups/1"}.Render()
	put(t, store, "p", tickets.ArchivedFollowUpsEpic, "", "01", "status: done\ntype: implement\njudge_state: result\njudge_result: closed-duplicate\n", body)

	got := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{})

	if len(got.Results) != 1 || got.Results[0].Detail != "same bug" {
		t.Errorf("results = %+v, want one with detail %q", got.Results, "same bug")
	}
}

func TestList_ResultsStopAtTheLimitWhileTheTotalCountsAll(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	for i := range 51 {
		id := fmt.Sprintf("%02d", i+1)
		put(t, store, "p", tickets.ArchivedFollowUpsEpic, "", id, "status: done\ntype: implement\njudge_state: result\njudge_result: closed-fixed\n", resolution("fixed", "n"))
	}
	got := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{})
	if len(got.Results) != 50 || got.ResultTotal != 51 {
		t.Errorf("results = %d, total = %d; want 50, 51", len(got.Results), got.ResultTotal)
	}
	if small := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{Limit: 3}); len(small.Results) != 3 {
		t.Errorf("limit 3 gave %d results", len(small.Results))
	}
}

func TestList_ReadyEpicCounts(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	if got := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{}); len(got.ReadyEpics) != 0 {
		t.Errorf("no projects: %v", got.ReadyEpics)
	}
	ready := "ready_follow_ups: true\n"
	// A follow-up split in two counts once; a code-review ticket counts none.
	put(t, store, "a", "ready", ready, "01", "status: open\ntype: implement\noriginal_address: a:follow-ups/1\n", "")
	put(t, store, "a", "ready", ready, "02", "status: open\ntype: implement\noriginal_address: a:follow-ups/1\n", "")
	put(t, store, "a", "ready", ready, "03", "status: open\ntype: implement\noriginal_address: a:follow-ups/2\n", "")
	put(t, store, "a", "ready", ready, "04", "status: open\ntype: code-review\noriginal_address: a:follow-ups/9\n", "")
	if got := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{}); len(got.ReadyEpics) != 1 || got.ReadyEpics[0] != (wirelist.ReadyEpicCount{Project: "a", Address: "a:ready", FollowUps: 2}) {
		t.Errorf("one project: %v", got.ReadyEpics)
	}
	put(t, store, "b", "ready", ready, "01", "status: open\ntype: implement\noriginal_address: b:follow-ups/1\n", "")
	// A queued Ready epic and an empty one are left out.
	put(t, store, "c", "ready", ready+"queued_at: 2026-01-01T00:00:00Z\n", "01", "status: open\ntype: implement\noriginal_address: c:follow-ups/1\n", "")
	put(t, store, "d", "ready", ready, "01", "status: open\ntype: implement\n", "")

	both := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{})
	if len(both.ReadyEpics) != 2 {
		t.Errorf("two projects: %v", both.ReadyEpics)
	}
	only := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{Projects: []string{"b"}})
	if len(only.ReadyEpics) != 1 || only.ReadyEpics[0].Address != "b:ready" || only.ReadyEpics[0].FollowUps != 1 {
		t.Errorf("filtered: %v", only.ReadyEpics)
	}

	// The older epic's name sorts after the newer one's.
	older := ready + "created_at: 2026-01-01T00:00:00Z\n"
	newer := ready + "created_at: 2026-02-01T00:00:00Z\n"
	put(t, store, "e", "ready", newer, "01", "status: open\ntype: implement\noriginal_address: e:follow-ups/3\n", "")
	put(t, store, "e", "ready-old", older, "01", "status: open\ntype: implement\noriginal_address: e:follow-ups/1\n", "")
	put(t, store, "e", "ready-old", older, "02", "status: open\ntype: implement\noriginal_address: e:follow-ups/2\n", "")
	limited := &followuplist.Lister{ProjectCache: tickets.NewProjectCache(store, nil), Projects: diskProjects{store}, Judges: realJudges(store), Pace: noPace,
		EpicLimit: func(project string) int {
			if project == "e" {
				return 2
			}
			return 0
		}}
	got, err := limited.List(wirelist.FollowUpQuery{})
	if err != nil {
		t.Fatal(err)
	}
	want := []wirelist.ReadyEpicCount{
		{Project: "a", Address: "a:ready", FollowUps: 2},
		{Project: "b", Address: "b:ready", FollowUps: 1},
		{Project: "e", Address: "e:ready-old", FollowUps: 2, Full: true},
		{Project: "e", Address: "e:ready", FollowUps: 1},
	}
	if !slices.Equal(got.ReadyEpics, want) {
		t.Errorf("full and order: %v, want %v", got.ReadyEpics, want)
	}
}

const (
	agentMark  = "urgent_mark: {state: urgent, by: agent, reason: it loses data}\n"
	personMark = "urgent_mark: {state: urgent, by: person}\n"
	offMark    = "urgent_mark: {state: \"off\"}\n"
)

// waiting writes a follow-up with no judge, filed on the given day of January.
func waiting(t *testing.T, store, project, id string, day int, front string) {
	t.Helper()
	front = fmt.Sprintf("status: open\ntype: implement\ncreated_at: 2026-01-%02dT00:00:00Z\n", day) + front
	put(t, store, project, tickets.FollowUpsEpic, "", id, front, "")
}

func urgency(r wirelist.FollowUpRow) string {
	return fmt.Sprintf("%t/%s/%s", r.Urgent, r.UrgentBy, r.UrgentReason)
}

func TestList_RowSaysWhoMarkedItUrgentAndWhy(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	waiting(t, store, "p", "01", 1, agentMark)
	waiting(t, store, "p", "02", 2, personMark)
	waiting(t, store, "p", "03", 3, offMark)
	waiting(t, store, "p", "04", 4, "")

	want := map[string]string{
		"p:follow-ups/01": "true/agent/it loses data",
		"p:follow-ups/02": "true/person/",
		"p:follow-ups/03": "false//",
		"p:follow-ups/04": "false//",
	}
	rows := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{}).Waiting
	if len(rows) != len(want) {
		t.Fatalf("waiting = %v, want %d rows", addresses(rows), len(want))
	}
	for _, r := range rows {
		if got := urgency(r); got != want[r.Address] {
			t.Errorf("%s urgency = %s, want %s", r.Address, got, want[r.Address])
		}
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if !r.Urgent && strings.Contains(string(raw), `"urgent`) {
			t.Errorf("row = %s, want no urgent keys", raw)
		}
	}
}

func TestList_WaitingIsUrgentFirstAcrossProjects(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	waiting(t, store, "a", "01", 5, "")
	waiting(t, store, "b", "01", 1, "")
	waiting(t, store, "a", "02", 9, agentMark)
	waiting(t, store, "b", "02", 3, personMark)
	waiting(t, store, "a", "03", 2, offMark)
	waiting(t, store, "b", "03", 1, "")
	// Held back by a source epic, and the oldest of the urgent rows.
	waiting(t, store, "a", "04", 2, personMark+"source_epics: [a:big]\n")

	got := list(t, store, fakeJudges{waiting: map[string][]string{"a:big": {"a:big"}}}, wirelist.FollowUpQuery{}).Waiting

	want := []string{
		"a:follow-ups/04", "b:follow-ups/02", "a:follow-ups/02",
		"b:follow-ups/01", "b:follow-ups/03", "a:follow-ups/03", "a:follow-ups/01",
	}
	if !slices.Equal(addresses(got), want) {
		t.Fatalf("waiting = %v, want %v", addresses(got), want)
	}
	if !slices.Equal(got[0].WaitingOn, []string{"a:big"}) {
		t.Errorf("held row waits on %v, want a:big", got[0].WaitingOn)
	}
}

func TestList_OtherGroupsCarryTheMarkAndKeepTheirOrder(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	// In each group the newer row is the urgent one.
	asking := func(id, mark string, state schema.UrgentMark) {
		judgestest.WriteAskingFollowUp(t, store, "p", id, "p:one-offs/"+mark, "which way?")
		matches, err := filepath.Glob(filepath.Join(store, "p", tickets.FollowUpsEpic, "issues", id+"-*.md"))
		if err != nil || len(matches) != 1 {
			t.Fatalf("follow-up %s: files %v, err %v", id, matches, err)
		}
		if err := schema.UpdateTicket(matches[0], func(tk *schema.Ticket) { tk.UrgentMark = state }); err != nil {
			t.Fatal(err)
		}
	}
	asking("01", "10", schema.UrgentMark{})
	asking("02", "11", schema.PersonUrgentMark())
	judged := func(id, judge string, day int, front string, write func(t *testing.T, store, id, claimedAt string)) {
		write(t, store, judge, fmt.Sprintf("2026-01-%02dT00:00:00Z", day))
		put(t, store, "p", tickets.FollowUpsEpic, "", id, "status: open\ntype: implement\ncurrent_judge: p:one-offs/"+judge+"\n"+front, "")
	}
	judged("03", "12", 1, "", cancelledJudge)
	judged("04", "13", 2, agentMark, cancelledJudge)
	judged("05", "14", 1, "", judgeOneOff)
	judged("06", "15", 2, agentMark, judgeOneOff)
	put(t, store, "p", tickets.ArchivedFollowUpsEpic, "", "07", "status: done\ntype: implement\njudge_state: result\njudge_result: closed-fixed\n"+agentMark, resolution("fixed", "n"))

	got := list(t, store, fakeJudges{}, wirelist.FollowUpQuery{})

	for name, g := range map[string]struct {
		rows []wirelist.FollowUpRow
		want []string
	}{
		"asking":  {got.Asking, []string{"p:follow-ups/01 false//", "p:follow-ups/02 true/person/"}},
		"failed":  {got.Failed, []string{"p:follow-ups/03 false//", "p:follow-ups/04 true/agent/it loses data"}},
		"judging": {got.Judging, []string{"p:follow-ups/05 false//", "p:follow-ups/06 true/agent/it loses data"}},
	} {
		var rows []string
		for _, r := range g.rows {
			rows = append(rows, r.Address+" "+urgency(r))
		}
		if !slices.Equal(rows, g.want) {
			t.Errorf("%s = %q, want %q", name, rows, g.want)
		}
	}
	raw, err := json.Marshal(got.Results)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Results) != 1 || strings.Contains(string(raw), `"urgent`) {
		t.Errorf("results = %s, want one with no urgent keys", raw)
	}
}
