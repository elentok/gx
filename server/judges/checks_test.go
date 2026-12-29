package judges_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

const (
	olderFollowUp = "proj:follow-ups/01"
	newerFollowUp = "proj:follow-ups/07"
)

// seedOlder writes the follow-up a duplicate of the judged one can name.
func seedOlder(t *testing.T) func(store string) {
	return func(store string) {
		write(t, store, "follow-ups", "01", "older", servertest.TicketOpts{CreatedAt: "2026-03-01T00:00:00Z"})
	}
}

func duplicateOf(address string) wirejudges.Result {
	res := closeAs(wirejudges.CloseDuplicate)
	res.DuplicateOf = address
	return res
}

// partBody is a ticket body that passes every check unless build or where
// names something the checkout lacks.
func partBody(build, where string) string {
	return "## What to build\n\n" + build + "\n\n## Test seams\n\n- none — text only\n\n" +
		"## Where to look\n\n" + where + "\n\n## Acceptance criteria\n\n- [ ] it works\n"
}

var passingBody = partBody("Change it.", "- the code")

func readyResult(edit ...func(*wirejudges.Result)) wirejudges.Result {
	res := wirejudges.Result{
		Result: wirejudges.ResultReady, Evidence: "e",
		Parts: []wirejudges.Part{
			{Title: "first", Body: passingBody, Estimate: 3000, Files: []string{"a.go"}},
			{Title: "second", Body: passingBody, Estimate: 4000, Files: []string{"b.go"}, BlockedBy: []int{1}},
		},
	}
	for _, e := range edit {
		e(&res)
	}
	return res
}

func questionResult(edit ...func(*wirejudges.Result)) wirejudges.Result {
	res := readyResult()
	res.Result = wirejudges.ResultReadyQuestion
	res.Question = &wirejudges.Question{Text: "which?", Options: []string{"a", "b"}, Recommended: "a"}
	for _, e := range edit {
		e(&res)
	}
	return res
}

func backlogResult(name string, edit ...func(*wirejudges.Result)) wirejudges.Result {
	res := wirejudges.Result{
		Result: wirejudges.ResultBacklog, Evidence: "e", BacklogType: wirejudges.BacklogResearch,
		Backlog: name, OpenQuestions: []string{"which store?"},
	}
	for _, e := range edit {
		e(&res)
	}
	return res
}

func TestSubmit_IsRefusedUntilEveryPartIsRead(t *testing.T) {
	r := start(t, func(store string) {
		appendFile(t, judgedPath(store), strings.Repeat("a line\n", 10_000))
	})
	r.create(t, judge, "")
	r.current(t, judge)
	r.judgeTicket(t)
	refused := func(want string) {
		t.Helper()
		got := r.submit(t, judge, judged, closeAs(wirejudges.CloseFixed))
		if !got.Refused || got.Reason != wirejudges.ReasonBadResult || got.Message != want {
			t.Errorf("got %+v, want the refusal %q", got, want)
		}
	}

	refused("read every part of your assignment first, from part 1")
	r.part(t, judge, 2)
	refused("read every part of your assignment first, from part 1")
	r.part(t, judge, 1)

	if got := r.submit(t, judge, judged, closeAs(wirejudges.CloseFixed)); got.Refused {
		t.Errorf("refused after every part was read: %s", got.Message)
	}
}

type broken struct {
	result wirejudges.Result
	want   []string
}

// wantRefusals submits each broken result in one session, which saves nothing,
// then expects valid to be accepted.
func wantRefusals(t *testing.T, r rig, cases map[string]broken, valid wirejudges.Result) {
	t.Helper()
	r.create(t, judge, "")
	r.current(t, judge)
	judgeTicket := r.judgeTicket(t)
	r.all(t, judge)
	before, err := os.ReadFile(judgedPath(r.h.TicketStore))
	if err != nil {
		t.Fatal(err)
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := r.submit(t, judge, judged, c.result)

			if want := strings.Join(c.want, "\n"); !got.Refused || got.Reason != wirejudges.ReasonBadResult || got.Message != want {
				t.Errorf("got %+v, want the refusal %q", got, want)
			}
			after, err := os.ReadFile(judgedPath(r.h.TicketStore))
			if err != nil {
				t.Fatal(err)
			}
			if _, events := r.saved(t); string(after) != string(before) || len(events) > 0 {
				t.Errorf("follow-up = %s, log %+v; want it unchanged", after, events)
			}
			if status := judgeTicket().IterationStatus; status != "" {
				t.Errorf("judge iteration status = %q, want the judge unchanged", status)
			}
		})
	}

	if got := r.submit(t, judge, judged, valid); got.Refused {
		t.Fatalf("valid result refused: %s", got.Message)
	}
	if status := judgeTicket().IterationStatus; status != schema.IterationStatusFinished {
		t.Errorf("judge iteration status = %q, want finished", status)
	}
}

func TestSubmit_RefusesEachBrokenRule(t *testing.T) {
	r := start(t, func(store string) {
		seedOlder(t)(store)
		write(t, store, "follow-ups", "07", "newer", servertest.TicketOpts{CreatedAt: "2026-03-09T00:00:00Z"})
		write(t, store, "later", "01", "backlog-ticket", servertest.TicketOpts{})
		backlog(t, store, "later")
	})
	const unlisted = "`duplicateOf` must be an address from the lists in your assignment"
	foreign := func(field, kind string) string { return "`" + field + "` does not belong to a " + kind + " result" }

	wantRefusals(t, r, map[string]broken{
		"an unknown kind": {wirejudges.Result{Result: "maybe", Evidence: "e"}, []string{`unknown result "maybe"`}},
		"no evidence": {
			wirejudges.Result{Result: wirejudges.ResultClose, Evidence: " \n", CloseReason: wirejudges.CloseFixed},
			[]string{"`evidence` is empty"},
		},
		"a close with other fields": {
			wirejudges.Result{
				Result: wirejudges.ResultClose, Evidence: "e", CloseReason: wirejudges.CloseFixed,
				Parts: readyResult().Parts, SameCause: olderFollowUp, Decisions: []string{"d"},
				Question: questionResult().Question, BacklogType: wirejudges.BacklogResearch,
				Backlog: "later", OpenQuestions: []string{"q"},
			},
			[]string{
				foreign("parts", "close"), foreign("sameCause", "close"), foreign("decisions", "close"),
				foreign("question", "close"), foreign("backlogType", "close"), foreign("backlog", "close"),
				foreign("openQuestions", "close"),
			},
		},
		"a ready with other fields": {
			readyResult(func(res *wirejudges.Result) {
				res.CloseReason, res.DuplicateOf = wirejudges.CloseFixed, olderFollowUp
				res.Question = questionResult().Question
			}),
			[]string{foreign("closeReason", "ready"), foreign("duplicateOf", "ready"), foreign("question", "ready")},
		},
		"a ready question with other fields": {
			questionResult(func(res *wirejudges.Result) { res.Backlog = "later" }),
			[]string{foreign("backlog", "ready_question")},
		},
		"a backlog with other fields": {
			backlogResult("later", func(res *wirejudges.Result) { res.SameCause = olderFollowUp }),
			[]string{foreign("sameCause", "backlog")},
		},
		"no close reason":         {closeAs(""), []string{"a close needs `closeReason`: fixed, obsolete or duplicate"}},
		"an unknown close reason": {closeAs("bored"), []string{`unknown close reason "bored": use fixed, obsolete or duplicate`}},
		"a duplicate of nothing":  {duplicateOf(""), []string{unlisted}},
		"an unlisted duplicate":   {duplicateOf("proj:follow-ups/99"), []string{unlisted}},
		"a newer duplicate":       {duplicateOf(newerFollowUp), []string{unlisted}},
		"a duplicate of itself":   {duplicateOf(judged.String()), []string{unlisted}},
		"an address without a duplicate": {
			wirejudges.Result{
				Result: wirejudges.ResultClose, Evidence: "e", CloseReason: wirejudges.CloseFixed,
				DuplicateOf: olderFollowUp,
			},
			[]string{"`duplicateOf` is only for a duplicate"},
		},
		"a ready without parts": {
			readyResult(func(res *wirejudges.Result) { res.Parts = nil }),
			[]string{"a ready result needs at least one part"},
		},
		"a ready question without parts": {
			questionResult(func(res *wirejudges.Result) { res.Parts = nil }),
			[]string{"a ready_question result needs at least one part"},
		},
		"an empty part": {
			readyResult(func(res *wirejudges.Result) { res.Parts = []wirejudges.Part{{Title: " ", Body: "\n"}} }),
			[]string{
				"part 1: `title` is empty", "part 1: `body` is empty",
				"part 1: `estimate` must be a positive number of tokens", "part 1: `files` is empty",
			},
		},
		"blockers that are not earlier parts": {
			readyResult(func(res *wirejudges.Result) {
				res.Parts[0].BlockedBy = []int{1}
				res.Parts[1].BlockedBy = []int{0, 3}
			}),
			[]string{
				"part 1: blocker 1 is not an earlier part",
				"part 2: parts of one result are chained: this part must be blocked by part 1",
				"part 2: blocker 0 is not an earlier part", "part 2: blocker 3 is not an earlier part",
			},
		},
		"a ready question without a question": {
			questionResult(func(res *wirejudges.Result) { res.Question = nil }),
			[]string{"a ready_question result needs `question`"},
		},
		"a question without text and with one option": {
			questionResult(func(res *wirejudges.Result) {
				res.Question = &wirejudges.Question{Options: []string{"a"}, Recommended: "a"}
			}),
			[]string{"`question.text` is empty", "`question.options` needs 2 to 4 options"},
		},
		"a question with five options": {
			questionResult(func(res *wirejudges.Result) { res.Question.Options = []string{"a", "b", "c", "d", "e"} }),
			[]string{"`question.options` needs 2 to 4 options"},
		},
		"a recommendation outside the options": {
			questionResult(func(res *wirejudges.Result) { res.Question.Recommended = "c" }),
			[]string{"`question.recommended` must be one of the options, word for word"},
		},
		"a backlog without type and questions": {
			backlogResult("later", func(res *wirejudges.Result) { res.BacklogType, res.OpenQuestions = "", nil }),
			[]string{"`backlogType` must be grilling or research", "a backlog result needs `openQuestions`"},
		},
		"an unknown backlog type": {
			backlogResult("later", func(res *wirejudges.Result) { res.BacklogType = "task" }),
			[]string{"`backlogType` must be grilling or research"},
		},
		"no backlog name":         {backlogResult(""), []string{"`backlog` must be one of: later"}},
		"an unknown backlog name": {backlogResult("soon"), []string{"`backlog` must be one of: later"}},
		"every reason at once": {
			wirejudges.Result{Result: wirejudges.ResultClose},
			[]string{"`evidence` is empty", "a close needs `closeReason`: fixed, obsolete or duplicate"},
		},
	}, backlogResult("later"))
}

// oneBody is a ready result of one part with body.
func oneBody(body string) wirejudges.Result {
	return readyResult(func(res *wirejudges.Result) {
		res.Parts = res.Parts[:1]
		res.Parts[0].Body = body
	})
}

func TestSubmit_RefusesAPartThatFailsAPublishOrClaimCheck(t *testing.T) {
	r := start(t, func(store string) {
		write(t, store, "ready-follow-ups", "01", "older-fix", servertest.TicketOpts{})
		appendFile(t, filepath.Join(store, "proj", "ready-follow-ups", "issues", "01-older-fix.md"),
			"\n## Where to look\n\n- `pkg/a.go`\n")
		// The project folder has it now, the Judge's checkout does not.
		testutil.WriteFile(t, filepath.Join(store, "proj", "pkg"), "trunk.go", "package pkg\n")
	})
	draft := "## What to build\n\n" + ticketspec.DraftMarker + " Change `pkg/gone.go`, run `-run 'TestGone'` and `gx nosuch`.\n\n" +
		"## Where to look\n\n- `pkg/a.go`\n\n## Acceptance criteria\n\n- [ ] it works\n"
	misses := []string{
		"part 1: no ## Test seams section",
		"part 1: still has a " + ticketspec.DraftMarker + " marker: write every part it marks",
		"part 1: pkg/gone.go: no such file",
		"part 1: -run 'TestGone': matches no Test function (if the ticket creates it, put one of new, add, adds, added, adding within 5 words before the name, in What to build or Acceptance criteria)",
		"part 1: gx nosuch: no such command \"nosuch\"",
	}
	question := questionResult(func(res *wirejudges.Result) { res.Parts = oneBody(draft).Parts })

	wantRefusals(t, r, map[string]broken{
		"a ready draft":    {oneBody(draft), misses},
		"a question draft": {question, misses},
		"a file only on trunk": {
			oneBody(partBody("Change `pkg/trunk.go`.", "- the code")),
			[]string{"part 1: pkg/trunk.go: no such file"},
		},
	}, oneBody(partBody("Change `pkg/a.go`, run `-run 'TestHere'`.", "- `pkg/a.go`")))
}

func TestSubmit_CutsARefusalWithVeryManyMisses(t *testing.T) {
	r := start(t, nil)
	r.create(t, judge, "")
	r.current(t, judge)
	r.judgeTicket(t)
	r.all(t, judge)
	var build strings.Builder
	fmt.Fprintf(&build, "Change `pkg/%s.go`.\n", strings.Repeat("long", 200))
	for i := range 1000 {
		fmt.Fprintf(&build, "Change `pkg/gone%d.go`.\n", i)
	}

	got := r.submit(t, judge, judged, oneBody(partBody(build.String(), "- the code")))

	lines := strings.Split(got.Message, "\n")
	if !got.Refused || len(got.Message) > 20_100 {
		t.Fatalf("refused %v with %d bytes, want a refusal under the cap", got.Refused, len(got.Message))
	}
	var more int
	if _, err := fmt.Sscanf(lines[len(lines)-1], "and %d more misses", &more); err != nil || more+len(lines)-1 != 1001 {
		t.Errorf("last line = %q after %d misses, want the count of the rest of 1001", lines[len(lines)-1], len(lines)-1)
	}
	for _, line := range lines {
		if utf8.RuneCountInString(line) > 301 {
			t.Errorf("a reason has %d characters: %q", utf8.RuneCountInString(line), line)
		}
	}
}

// fileProjects is storeProjects that reads each project's file.
type fileProjects struct{ storeProjects }

func (fileProjects) ProjectFile(dir string) (config.ProjectFile, error) {
	return config.ReadProjectFile(dir)
}

// checkPartsAt is a Judges over a store whose project file names repo.
func checkPartsAt(t *testing.T, repo, extra string) *judges.Judges {
	t.Helper()
	store := t.TempDir()
	if err := os.Mkdir(filepath.Join(store, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := servertest.WriteProjectRepo(store, "proj", repo, extra); err != nil {
		t.Fatal(err)
	}
	return judges.New(judges.Deps{Projects: fileProjects{storeProjects(store)}})
}

func partsNaming(files ...string) []wirejudges.Part {
	return oneBody(partBody("Change `"+strings.Join(files, "`, `")+"`.", "- the code")).Parts
}

func TestCheckPartsAt_ChecksTheCommitAndLeavesNoWorktree(t *testing.T) {
	repo := testutil.TempRepo(t)
	old := commit(t, repo, "pkg/a.go", "package pkg\n", "old")
	commit(t, repo, "pkg/trunk.go", "package pkg\n", "later")
	records := checkPartsAt(t, repo, "")
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	misses, err := records.CheckPartsAt(judged, old, partsNaming("pkg/a.go", "pkg/trunk.go"))

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"part 1: pkg/trunk.go: no such file"}; !slices.Equal(misses, want) {
		t.Errorf("misses = %q, want %q", misses, want)
	}
	trees, err := git.ListWorktrees(git.Repo{Root: repo})
	if err != nil {
		t.Fatal(err)
	}
	if len(trees) != 1 {
		t.Errorf("worktrees = %+v, want only the repo's own", trees)
	}
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("temp dir holds %v, want nothing", left)
	}
}

func TestCheckPartsAt_ChecksTheFolderOfAProjectWithoutGit(t *testing.T) {
	folder := t.TempDir()
	testutil.WriteFile(t, folder, "pkg/a.go", "package pkg\n")
	records := checkPartsAt(t, folder, `,"vcs":"none"`)

	misses, err := records.CheckPartsAt(judged, "", partsNaming("pkg/a.go", "pkg/gone.go"))

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"part 1: pkg/gone.go: no such file"}; !slices.Equal(misses, want) {
		t.Errorf("misses = %q, want %q", misses, want)
	}
}

func TestCheckPartsAt_FailsWithoutSomethingToCheck(t *testing.T) {
	repo := testutil.TempRepo(t)
	commit(t, repo, "pkg/a.go", "package pkg\n", "old")
	for name, c := range map[string]struct{ repo, extra, commit, want string }{
		"a ref for a commit":    {repo, "", "HEAD", "not a commit hash"},
		"an unknown commit":     {repo, "", "0123456789abcdef", "0123456789abcdef"},
		"no folder":             {"", `,"vcs":"none"`, "", "no folder"},
		"no folder with git":    {"", "", "0123456789abcdef", "no folder"},
		"a folder that is gone": {filepath.Join(repo, "gone"), `,"vcs":"none"`, "", "no folder"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := checkPartsAt(t, c.repo, c.extra).CheckPartsAt(judged, c.commit, partsNaming("pkg/a.go"))

			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want it to say %q", err, c.want)
			}
		})
	}
}

func TestSubmit_FailsWithoutASavedCheckout(t *testing.T) {
	r := start(t, nil)
	if err := r.judges.Create(judge, judged, ""); err != nil {
		t.Fatal(err)
	}
	r.current(t, judge)
	r.judgeTicket(t)
	r.all(t, judge)

	_, err := r.h.Client.Judges.Submit(context.Background(), wirejudges.SubmitRequest{
		Judge: judge.String(), FollowUp: judged.String(), Result: readyResult(),
	})

	if err == nil || !strings.Contains(err.Error(), "no saved checkout") {
		t.Errorf("err = %v, want it to name the missing checkout", err)
	}
}

func TestSubmit_RefusesABacklogNameWhenTheProjectHasNoBacklog(t *testing.T) {
	wantRefusals(t, start(t, nil), map[string]broken{
		"a name": {backlogResult("later"), []string{"`backlog` must be empty: the project has no Backlog"}},
	}, backlogResult(""))
}
