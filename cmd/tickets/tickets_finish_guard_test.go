package tickets

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/testutil"
)

type finishFixture struct {
	wt, projectDir, ticket string
}

// newFinishFixture registers a bare repo as project p holding epic e (branch
// e) and ticket 01, with an iteration worktree on ralph-loop/e-item-01.
func newFinishFixture(t *testing.T) *finishFixture {
	t.Helper()
	repoDir, _ := cmdtest.MergeTestRepo(t, map[string]string{"e": "e"})
	projectDir := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "p", repoDir)
	wt := filepath.Join(repoDir, "item-01")
	testutil.MustGitExported(t, repoDir, "worktree", "add", "-b", "ralph-loop/e-item-01", wt, "e")
	testutil.MustGitExported(t, wt, "config", "user.email", "test@test.com")
	testutil.MustGitExported(t, wt, "config", "user.name", "Test")

	testutil.WriteFile(t, filepath.Join(projectDir, "e"), "ticket.md", "---\nstatus: open\n---\n\n# E\n")
	if err := os.MkdirAll(filepath.Join(projectDir, "e", "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	ticket := filepath.Join(projectDir, "e", "issues", "01-x.md")
	cmdtest.WriteTicketFile(t, ticket, "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\nBody.\n")
	cmdtest.WriteTicketFile(t, filepath.Join(projectDir, "e", "issues", "02-flaky.md"), "---\nid: \"02\"\nstatus: open\ntype: implement\n---\n\n# TestA TestB TestNew lint flake\n")
	cmdtest.WriteTicketFile(t, filepath.Join(projectDir, "e", "issues", "03-other.md"), "---\nid: \"03\"\nstatus: open\ntype: implement\n---\n\n# TestB flake\n")
	cmdtest.WriteTicketFile(t, filepath.Join(projectDir, "e", "issues", "04-unrelated.md"), "---\nid: \"04\"\nstatus: open\ntype: implement\n---\n\n# Something else\n\n## Problem\nNothing to do with the failures.\n")
	cmdtest.WriteTicketFile(t, filepath.Join(projectDir, "e", "issues", "05-parent.md"), "---\nid: \"05\"\nstatus: open\ntype: implement\n---\n\n# TestSuite hangs\n")
	return &finishFixture{wt: wt, projectDir: projectDir, ticket: ticket}
}

// record appends a check record for the worktree's current tree.
func (f *finishFixture) record(t *testing.T, exit int, kindFilter string, failed ...string) {
	t.Helper()
	tree, err := history.TreeID(f.wt)
	if err != nil {
		t.Fatal(err)
	}
	f.recordTree(t, tree, exit, kindFilter, failed...)
}

func (f *finishFixture) recordTree(t *testing.T, tree string, exit int, kindFilter string, failed ...string) {
	t.Helper()
	f.recordKinds(t, tree, exit, kindFilter, check.KindRecord{Kind: "test", Failed: failed})
}

// recordKinds appends a record with the given kinds, for runs that mix kinds
// or set a kind's Status.
func (f *finishFixture) recordKinds(t *testing.T, tree string, exit int, kindFilter string, kinds ...check.KindRecord) {
	t.Helper()
	f.appendRecord(t, check.Record{
		Run: "r", Time: "2026-01-02T03:04:05Z", Exit: exit, KindFilter: kindFilter, Branch: "ralph-loop/e-item-01", TreeID: tree,
		Kinds: kinds,
	})
}

// baseTree is the tree of the commit the iteration branch started from.
func (f *finishFixture) baseTree(t *testing.T) string {
	t.Helper()
	base, err := git.MergeBase(f.wt, "HEAD", "e")
	if err != nil {
		t.Fatal(err)
	}
	tree, err := git.RevParse(f.wt, base+"^{tree}")
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func (f *finishFixture) appendRecord(t *testing.T, rec check.Record) {
	t.Helper()
	cmdtest.AppendCheckRecord(t, check.ProjectForDirs(config.DirsFrom(cmdtest.EnvFor(t)), f.wt), rec)
}

func (f *finishFixture) finish(t *testing.T, extra ...string) error {
	t.Helper()
	d := testDeps(t, &bytes.Buffer{}, &bytes.Buffer{}, func() (string, error) { return f.wt, nil })
	return execute(t, append([]string{"tickets", "set", f.ticket, "--iteration-status=finished"}, extra...), d)
}

func (f *finishFixture) assertUnwritten(t *testing.T) {
	t.Helper()
	raw, err := os.ReadFile(f.ticket)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "iteration_status") {
		t.Errorf("refused call wrote the ticket: %q", raw)
	}
}

func TestExecute_TicketsSet_FinishGuard(t *testing.T) {
	t.Parallel()
	t.Run("commit with no record is refused", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		for _, extra := range [][]string{nil, {"--check-failures=02"}} {
			err := f.finish(t, extra...)
			if err == nil {
				t.Fatalf("%v: want a refusal", extra)
			}
			for _, want := range []string{"run `gx check` first", "--check-failures", "--known-failures", "recorded failed run"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%v: err = %v, want it to contain %q", extra, err, want)
				}
			}
			if strings.Contains(err.Error(), "file follow-ups") {
				t.Errorf("%v: err = %v, must not offer filing follow-ups", extra, err)
			}
			f.assertUnwritten(t)
		}
	})

	t.Run("the refusal names the record file, and another project's passing run", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		own, other := cmdtest.CheckRecordFile(t, "p"), cmdtest.CheckRecordFile(t, "elsewhere")
		err := f.finish(t)
		if err == nil || !strings.Contains(err.Error(), own) || strings.Contains(err.Error(), other) {
			t.Fatalf("err = %v, want a refusal naming %s only", err, own)
		}

		f.record(t, check.ExitPass, "")
		if err := os.Rename(own, other); err != nil {
			t.Fatal(err)
		}
		err = f.finish(t)
		if err == nil || !strings.Contains(err.Error(), own) || !strings.Contains(err.Error(), other) {
			t.Fatalf("err = %v, want a refusal naming %s and %s", err, own, other)
		}
		f.assertUnwritten(t)
	})

	t.Run("a project that cannot be resolved is refused with the cause", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		// Sorts before "p": the store lookup stops at the first read error.
		broken := filepath.Join(filepath.Dir(f.projectDir), "a-broken")
		testutil.Mkdir(t, broken)
		testutil.WriteFile(t, broken, "project.json", "{")
		err := f.finish(t)
		if err == nil || !strings.Contains(err.Error(), "cannot resolve the project") || !strings.Contains(err.Error(), "a-broken") {
			t.Fatalf("err = %v, want a refusal naming the cause", err)
		}
		f.assertUnwritten(t)
	})

	t.Run("passing run is accepted, also after committing", func(t *testing.T) {
		f := newFinishFixture(t)
		testutil.WriteFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitPass, "")
		testutil.MustGitExported(t, f.wt, "add", ".")
		testutil.MustGitExported(t, f.wt, "commit", "-m", "add a")
		if err := f.finish(t); err != nil {
			t.Fatalf("finish: %v", err)
		}
	})

	t.Run("no applicable checks counts as a pass", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitNone, "")
		if err := f.finish(t); err != nil {
			t.Fatalf("finish: %v", err)
		}
	})

	t.Run("a skipped run after a failed one does not clear the failure", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitFail, "", "TestA")
		f.record(t, check.ExitNone, "")
		if err := f.finish(t); err == nil {
			t.Fatal("want a refusal: the skip must not replace the failed run")
		}
		f.assertUnwritten(t)
		if err := f.finish(t, "--check-failures=02"); err != nil {
			t.Fatalf("follow-up named: %v", err)
		}
	})

	t.Run("known red needs a follow-up address", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.WriteTicketFile(t, f.ticket, "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\nBody.\n\n## Spec deviations\n\n- TestFoo is Known RED on the base, left alone.\n")
		err := f.finish(t)
		if err == nil || !strings.Contains(err.Error(), "TestFoo is Known RED") || !strings.Contains(err.Error(), "follow-up") {
			t.Fatalf("err = %v, want a refusal naming the line and asking for a follow-up", err)
		}
		f.assertUnwritten(t)

		cmdtest.WriteTicketFile(t, f.ticket, "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\nBody.\n\n## Spec deviations\n\n- TestFoo is known red on the base, tracked in p:follow-ups/12.\n")
		if err := f.finish(t); err != nil {
			t.Fatalf("line with an address: %v", err)
		}
	})

	t.Run("newest agent summary needs a Red-first bullet", func(t *testing.T) {
		f := newFinishFixture(t)
		entry := "\n## Iteration summaries\n\n### s1 — 2026-01-02T03:04:05Z — agent\n\n- Did: x\n- Went wrong: Nothing\n- Decisions: y\n- Left: none\n"
		cmdtest.WriteTicketFile(t, f.ticket, "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\nBody.\n"+entry)
		err := f.finish(t)
		if err == nil || !strings.Contains(err.Error(), "Red-first") {
			t.Fatalf("err = %v, want a refusal naming Red-first", err)
		}
		f.assertUnwritten(t)

		for _, value := range []string{"yes", "yes: FAIL ./cmd [build failed]"} {
			cmdtest.WriteTicketFile(t, f.ticket, "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\nBody.\n"+entry+"- Red-first: "+value+"\n")
			err = f.finish(t)
			if err == nil || !strings.Contains(err.Error(), "yes: <the failing assertion line>") {
				t.Fatalf("%q: err = %v, want a refusal naming the accepted forms", value, err)
			}
			f.assertUnwritten(t)
		}

		cmdtest.WriteTicketFile(t, f.ticket, "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\nBody.\n"+entry+"- Red-first: yes: a_test.go:1: got 1, want 2\n")
		if err := f.finish(t); err != nil {
			t.Fatalf("with Red-first: %v", err)
		}
	})

	t.Run("kind-filtered line does not count", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitPass, "test")
		if err := f.finish(t); err == nil {
			t.Fatal("want a refusal")
		}
		f.assertUnwritten(t)
	})

	t.Run("line for another tree does not count", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.recordTree(t, "0000000000000000000000000000000000000000", check.ExitPass, "")
		if err := f.finish(t); err == nil {
			t.Fatal("want a refusal")
		}
		f.assertUnwritten(t)
	})

	t.Run("a pass for an older tree is named as stale", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.recordTree(t, "abcdef0123456789abcdef0123456789abcdef01", check.ExitPass, "")
		err := f.finish(t)
		if err == nil {
			t.Fatal("want a refusal")
		}
		for _, want := range []string{"stale", "abcdef0", "2026-01-02T03:04:05Z", "rerun `gx check`"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("err = %v, want it to contain %q", err, want)
			}
		}
		if strings.Contains(err.Error(), "--commitless") {
			t.Errorf("err = %v, a pass as last record must not hint --commitless", err)
		}
	})

	t.Run("a skip as the last branch record hints --commitless false", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.recordTree(t, "abcdef0123456789abcdef0123456789abcdef01", check.ExitPass, "")
		f.recordTree(t, "1111111123456789abcdef0123456789abcdef01", check.ExitNone, "")
		err := f.finish(t)
		if err == nil || !strings.Contains(err.Error(), "--commitless false") {
			t.Fatalf("err = %v, want a --commitless false hint", err)
		}
	})

	t.Run("tests skipped for red guards refuse every waiver until a run with tests", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		tree, err := history.TreeID(f.wt)
		if err != nil {
			t.Fatal(err)
		}
		guards := check.KindRecord{Kind: "guards", Status: check.StatusFail}
		skipped := check.KindRecord{Kind: "test", Status: check.StatusSkip, SkipReason: check.SkipGuardsFailed}
		f.recordKinds(t, f.baseTree(t), check.ExitFail, "", guards) // waives guards
		f.recordKinds(t, tree, check.ExitFail, "", guards, skipped)
		for _, extra := range []string{"--commitless=false", "--check-failures=02", "--known-failures=02"} {
			if err := f.finish(t, extra); err == nil || !strings.Contains(err.Error(), "--tests-on-red-guards") {
				t.Fatalf("%s: err = %v, want a refusal naming the flag", extra, err)
			}
			f.assertUnwritten(t)
		}
		skipped.SkipReason = check.SkipLintFailed
		f.recordKinds(t, tree, check.ExitFail, "", guards, skipped)
		if err := f.finish(t); err == nil || !strings.Contains(err.Error(), "because lint failed") || !strings.Contains(err.Error(), "--tests-on-red-guards") {
			t.Fatalf("err = %v, want a refusal naming the lint skip and the flag", err)
		}
		f.recordKinds(t, tree, check.ExitFail, "", guards, check.KindRecord{Kind: "test", Status: check.StatusPass})
		if err := f.finish(t); err != nil {
			t.Fatalf("after a run with tests: %v", err)
		}
	})

	t.Run("failing line needs one address per failing test", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitFail, "", "TestA", "TestB")
		if err := f.finish(t); err == nil {
			t.Fatal("no addresses: want a refusal")
		}
		if err := f.finish(t, "--check-failures=02"); err == nil {
			t.Fatal("one address for two tests: want a refusal")
		}
		if err := f.finish(t, "--check-failures=02,99"); err == nil {
			t.Fatal("unknown address: want a refusal")
		}
		f.assertUnwritten(t)
		if err := f.finish(t, "--check-failures=02,03"); err != nil {
			t.Fatalf("two existing addresses: %v", err)
		}
	})

	t.Run("refusal names the open follow-up that mentions the failed test", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		issues := filepath.Join(f.projectDir, "follow-ups", "issues")
		if err := os.MkdirAll(issues, 0o755); err != nil {
			t.Fatal(err)
		}
		testutil.WriteFile(t, filepath.Join(f.projectDir, "follow-ups"), "ticket.md", "---\nstatus: open\n---\n\n# Follow-ups\n")
		cmdtest.WriteTicketFile(t, filepath.Join(issues, "07-hang.md"), "---\nid: \"07\"\nstatus: open\ntype: research\n---\n\n# check-lock hangs\n\n## Problem\nTestScenarios_Start/check-lock hangs.\n")
		cmdtest.WriteTicketFile(t, filepath.Join(issues, "08-done.md"), "---\nid: \"08\"\nstatus: done\ntype: research\n---\n\n# TestScenarios_Start is fixed\n")
		f.record(t, check.ExitFail, "", "TestScenarios_Start/check-lock")
		err := f.finish(t)
		if err == nil || !strings.Contains(err.Error(), "known flake: p:follow-ups/07") || strings.Contains(err.Error(), "follow-ups/08") {
			t.Fatalf("want a refusal naming only p:follow-ups/07, got %v", err)
		}
		f.record(t, check.ExitFail, "", "TestUnrelated")
		if err := f.finish(t); err == nil || strings.Contains(err.Error(), "known flake") {
			t.Fatalf("unmatched test: want a refusal without a known-flake line, got %v", err)
		}
	})

	t.Run("refusal for several failures names --known-failures", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitFail, "", "TestA", "TestB")
		err := f.finish(t, "--check-failures=02")
		if msg := fmt.Sprint(err); !strings.Contains(msg, "--known-failures") || strings.Index(msg, "--known-failures") > strings.Index(msg, "--check-failures") {
			t.Fatalf("want a refusal naming --known-failures first, got %v", err)
		}
		f.record(t, check.ExitFail, "", "TestA")
		if err := f.finish(t); err == nil || strings.Contains(err.Error(), "--known-failures") {
			t.Fatalf("one failure: want a refusal without the hint, got %v", err)
		}
	})

	t.Run("failures already red on the base are waived", func(t *testing.T) {
		f := newFinishFixture(t)
		f.recordTree(t, f.baseTree(t), check.ExitFail, "", "TestA")
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitFail, "", "TestA")
		if err := f.finish(t); err != nil {
			t.Fatalf("only the base's failure: %v", err)
		}
		f.record(t, check.ExitFail, "", "TestA", "TestB")
		if err := f.finish(t); err == nil || !strings.Contains(err.Error(), "at least 1 follow-up") {
			t.Fatalf("one new failure: want a refusal needing 1 address, got %v", err)
		}
		if err := f.finish(t, "--check-failures=02"); err != nil {
			t.Fatalf("one address for the new failure: %v", err)
		}
	})

	t.Run("a dirty-tree run at the base head does not waive", func(t *testing.T) {
		f := newFinishFixture(t)
		base, err := git.MergeBase(f.wt, "HEAD", "e")
		if err != nil {
			t.Fatal(err)
		}
		testutil.WriteFile(t, f.wt, "a.txt", "wip")
		tree, err := history.TreeID(f.wt)
		if err != nil {
			t.Fatal(err)
		}
		f.appendRecord(t, check.Record{Head: base, Exit: check.ExitFail, Branch: "ralph-loop/e-item-01", TreeID: tree,
			Kinds: []check.KindRecord{{Kind: "test", Failed: []string{"TestA"}}}})
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitFail, "", "TestA")
		if err := f.finish(t); err == nil || !strings.Contains(err.Error(), "at least 1 follow-up") {
			t.Fatalf("want a refusal needing 1 address, got %v", err)
		}
		f.assertUnwritten(t)
	})

	t.Run("a base-tree run from another head and branch waives", func(t *testing.T) {
		f := newFinishFixture(t)
		f.appendRecord(t, check.Record{Head: "1111111123456789abcdef0123456789abcdef01", Exit: check.ExitFail, Branch: "other", TreeID: f.baseTree(t),
			Kinds: []check.KindRecord{{Kind: "test", Failed: []string{"TestA"}}}})
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitFail, "", "TestA")
		if err := f.finish(t); err != nil {
			t.Fatalf("finish: %v", err)
		}
	})

	t.Run("kinds that record no test names are waived by kind", func(t *testing.T) {
		lint := check.KindRecord{Kind: "lint", Status: check.StatusFail}
		test := check.KindRecord{Kind: "test", Status: check.StatusFail}
		// setup records the base run, commits, and returns a recorder for the current tree.
		setup := func(t *testing.T, base ...check.KindRecord) (*finishFixture, func(...check.KindRecord)) {
			f := newFinishFixture(t)
			f.recordKinds(t, f.baseTree(t), check.ExitFail, "", base...)
			cmdtest.CommitFile(t, f.wt, "a.txt", "a")
			tree, err := history.TreeID(f.wt)
			if err != nil {
				t.Fatal(err)
			}
			return f, func(kinds ...check.KindRecord) { f.recordKinds(t, tree, check.ExitFail, "", kinds...) }
		}

		t.Run("lint red on the base is waived", func(t *testing.T) {
			f, now := setup(t, lint)
			now(lint)
			var stdout bytes.Buffer
			d := testDeps(t, &stdout, &bytes.Buffer{}, func() (string, error) { return f.wt, nil })
			if err := execute(t, []string{"tickets", "set", f.ticket, "--iteration-status=finished"}, d); err != nil {
				t.Fatalf("finish: %v", err)
			}
			if !strings.Contains(stdout.String(), "1 pre-existing failure(s) red on the base, waived") {
				t.Errorf("stdout = %q", stdout.String())
			}
		})

		t.Run("many waived failures print the result first and one waived line with the log", func(t *testing.T) {
			var names []string
			for i := range 72 {
				names = append(names, fmt.Sprintf("pkg.TestN%d", i))
			}
			base := check.KindRecord{Kind: "test", Status: check.StatusFail, Failed: names}
			f, now := setup(t, base)
			now(check.KindRecord{Kind: "test", Status: check.StatusFail, Failed: names, Log: "/logs/check-test.log"})
			var stdout, stderr bytes.Buffer
			d := testDeps(t, &stdout, &stderr, func() (string, error) { return f.wt, nil })
			if err := execute(t, []string{"tickets", "set", f.ticket, "--iteration-status=finished"}, d); err != nil {
				t.Fatalf("finish: %v", err)
			}
			lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
			if len(lines) != 2 || !strings.Contains(lines[0], ": updated (") {
				t.Fatalf("stdout = %q, want the updated line first, then one waived line", stdout.String())
			}
			if want := "72 pre-existing failure(s) red on the base, waived; the check log lists them: /logs/check-test.log"; lines[1] != want {
				t.Errorf("waived line = %q, want %q", lines[1], want)
			}
			if strings.Contains(stderr.String(), "pre-existing") {
				t.Errorf("stderr lists waived failures: %q", stderr.String())
			}
		})

		t.Run("the waived line lists only the logs of waived failures", func(t *testing.T) {
			lintLogged := check.KindRecord{Kind: "lint", Status: check.StatusFail, Log: "/logs/lint.log"}
			testLogged := check.KindRecord{Kind: "test", Status: check.StatusFail, Failed: []string{"TestA"}, Log: "/logs/test.log"}
			sharedLint := lintLogged
			sharedLint.Log = testLogged.Log
			for _, tc := range []struct {
				name  string
				base  []check.KindRecord
				now   []check.KindRecord
				extra []string
				want  string
			}{
				{"fresh first kind is not listed", []check.KindRecord{testLogged}, []check.KindRecord{lintLogged, testLogged}, []string{"--check-failures=02"}, "/logs/test.log"},
				{"two waived kinds in record order", []check.KindRecord{lintLogged, testLogged}, []check.KindRecord{lintLogged, testLogged}, nil, "/logs/lint.log, /logs/test.log"},
				{"a shared log is listed once", []check.KindRecord{sharedLint, testLogged}, []check.KindRecord{sharedLint, testLogged}, nil, "/logs/test.log"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					f, now := setup(t, tc.base...)
					now(tc.now...)
					var stdout bytes.Buffer
					d := testDeps(t, &stdout, &bytes.Buffer{}, func() (string, error) { return f.wt, nil })
					if err := execute(t, append([]string{"tickets", "set", f.ticket, "--iteration-status=finished"}, tc.extra...), d); err != nil {
						t.Fatalf("finish: %v", err)
					}
					if want := "the check log lists them: " + tc.want + "\n"; !strings.HasSuffix(stdout.String(), want) {
						t.Errorf("stdout = %q, want it to end with %q", stdout.String(), want)
					}
				})
			}
		})

		t.Run("lint passing on the base is fresh", func(t *testing.T) {
			f, now := setup(t, check.KindRecord{Kind: "lint", Status: check.StatusPass})
			now(lint)
			if err := f.finish(t); err == nil {
				t.Fatal("want a refusal")
			}
			if err := f.finish(t, "--check-failures=02"); err != nil {
				t.Fatalf("one address: %v", err)
			}
		})

		t.Run("lint absent on the base is fresh", func(t *testing.T) {
			f, now := setup(t, check.KindRecord{Kind: "test", Failed: []string{"TestA"}, Status: check.StatusFail})
			now(lint)
			if err := f.finish(t); err == nil {
				t.Fatal("want a refusal")
			}
		})

		t.Run("named base failure does not waive a nameless one", func(t *testing.T) {
			f, now := setup(t, check.KindRecord{Kind: "test", Failed: []string{"TestA"}, Status: check.StatusFail})
			now(test)
			if err := f.finish(t); err == nil {
				t.Fatal("want a refusal")
			}
		})

		t.Run("fresh named test plus waived lint needs one address", func(t *testing.T) {
			f, now := setup(t, lint)
			now(lint, check.KindRecord{Kind: "test", Failed: []string{"TestNew"}, Status: check.StatusFail})
			if err := f.finish(t); err == nil || !strings.Contains(err.Error(), "at least 1 follow-up") {
				t.Fatalf("want a refusal needing 1 address, got %v", err)
			}
			if err := f.finish(t, "--check-failures=02"); err != nil {
				t.Fatalf("one address: %v", err)
			}
		})
	})

	t.Run("known failures: one address covers the failing set", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitFail, "", "TestA", "TestB")
		if err := f.finish(t, "--known-failures=99"); err == nil {
			t.Fatal("unknown address: want a refusal")
		}
		f.assertUnwritten(t)
		if err := f.finish(t, "--known-failures=02"); err != nil {
			t.Fatalf("one known address for two tests: %v", err)
		}
	})

	t.Run("known failures must name the failing tests", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitFail, "", "TestA", "TestSuite/sub")
		for _, addr := range []string{"04", "02"} {
			err := f.finish(t, "--known-failures="+addr)
			if err == nil || !strings.Contains(err.Error(), "TestSuite/sub") {
				t.Fatalf("--known-failures=%s: want a refusal listing the uncovered test, got %v", addr, err)
			}
		}
		f.assertUnwritten(t)
		if err := f.finish(t, "--known-failures=02,05"); err != nil {
			t.Fatalf("names TestA and the subtest's parent: %v", err)
		}
	})

	t.Run("check failures must name the failing tests", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitFail, "", "TestA")
		if err := f.finish(t, "--check-failures=04"); err == nil || !strings.Contains(err.Error(), "TestA") {
			t.Fatalf("unrelated follow-up: want a refusal listing TestA, got %v", err)
		}
		f.assertUnwritten(t)
	})

	t.Run("failing line naming no tests needs one address", func(t *testing.T) {
		f := newFinishFixture(t)
		cmdtest.CommitFile(t, f.wt, "a.txt", "a")
		f.record(t, check.ExitFail, "")
		if err := f.finish(t); err == nil {
			t.Fatal("want a refusal")
		}
		if err := f.finish(t, "--check-failures=02"); err != nil {
			t.Fatalf("one address: %v", err)
		}
	})

	t.Run("no commits skips the guard", func(t *testing.T) {
		f := newFinishFixture(t)
		if err := f.finish(t); err != nil {
			t.Fatalf("finish: %v", err)
		}
	})

	// The transcript's work is 50000 tokens: its peak minus its first call.
	for _, tt := range []struct {
		name, wentWrong, overrun, session string
		budget                            int
		refused                           bool
	}{
		{name: "over budget with a cause only in Went wrong is refused", wentWrong: "the fixture was flaky", session: "s1", budget: 20_000, refused: true},
		{name: "over budget with Nothing beyond in Went wrong is refused", wentWrong: "Nothing beyond the choices", session: "s1", budget: 20_000, refused: true},
		{name: "over budget with an Overrun of Nothing beyond is refused", wentWrong: "Nothing", overrun: "Nothing beyond the choices", session: "s1", budget: 20_000, refused: true},
		{name: "over budget with an Overrun of none is refused", wentWrong: "Nothing", overrun: "none.", session: "s1", budget: 20_000, refused: true},
		{name: "over budget with an Overrun cause is accepted", wentWrong: "Nothing", overrun: "read the whole spec", session: "s1", budget: 20_000},
		{name: "twice the budget is accepted", wentWrong: "Nothing", session: "s1", budget: 25_000},
		{name: "no budget is accepted", wentWrong: "Nothing", session: "s1"},
		{name: "no transcript is accepted", wentWrong: "Nothing", session: "gone", budget: 20_000},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFinishFixture(t)
			entry := "### s1 — 2026-01-02T03:04:05Z — agent\n\n- Went wrong: " + tt.wentWrong + "\n- Red-first: yes: a_test.go:1: got 1, want 2\n"
			if tt.overrun != "" {
				entry += "- Overrun: " + tt.overrun + "\n"
			}
			f.writeBudgetTicket(t, tt.session, tt.budget, entry)
			err := f.finish(t, "--commitless=true")
			if !tt.refused {
				if err != nil {
					t.Fatalf("finish: %v", err)
				}
				return
			}
			for _, want := range []string{"work 50000 of 20000 expected (2.5x)", "`--overrun` must name what cost the extra tokens", "gx tickets summary add p:e/01", "--red-first '...' --overrun '...'"} {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("err = %v, want a refusal containing %q", err, want)
				}
			}
			f.assertUnwritten(t)
		})
	}

	t.Run("over budget with no agent entry is accepted", func(t *testing.T) {
		f := newFinishFixture(t)
		f.writeBudgetTicket(t, "s1", 20_000, "### s1 — 2026-01-02T03:04:05Z — gx\n\n- Went wrong: none recorded\n")
		if err := f.finish(t); err != nil {
			t.Fatalf("finish: %v", err)
		}
	})
}

// writeBudgetTicket gives ticket 01 a budget, a session and the summaries, and
// writes the transcript of session s1 under the test's home.
func (f *finishFixture) writeBudgetTicket(t *testing.T, session string, budget int, summaries string) {
	t.Helper()
	cmdtest.WriteTicketFile(t, f.ticket, fmt.Sprintf("---\nid: \"01\"\nstatus: claimed\ntype: implement\nexpected_context_window: %d\nsession_ids: [%s]\n---\nBody.\n\n## Iteration summaries\n\n%s", budget, session, summaries))
	home := cmdtest.EnvValue(cmdtest.EnvFor(t), "HOME")
	testutil.WriteFile(t, filepath.Join(home, ".claude", "projects", "cwd"), "s1.jsonl",
		`{"type":"assistant","timestamp":"2026-01-02T03:04:05Z","message":{"usage":{"input_tokens":10000}}}`+"\n"+
			`{"type":"assistant","timestamp":"2026-01-02T03:04:06Z","message":{"usage":{"input_tokens":60000}}}`+"\n")
}

func TestFinishGuard_RedFirstNoNeedsAllowedCase(t *testing.T) {
	entry := func(id, redFirst string) string {
		return "\n### " + id + " — 2026-01-02T03:04:05Z — agent\n\n- Did: x\n- Went wrong: Nothing\n- Decisions: y\n- Left: none\n- Red-first: " + redFirst + "\n"
	}
	body := func(summaries ...string) string {
		return "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\nBody.\n\n## Test seams\n\n- `runX` in x_test.go\n\n## Iteration summaries\n" + strings.Join(summaries, "")
	}
	for _, c := range []struct {
		name    string
		entries []string
		refused bool
	}{
		{"bad newest", []string{entry("s1", "no: ordering")}, true},
		{"allowed newest", []string{entry("s1", "no: interrupted, not run")}, false},
		{"older bad", []string{entry("s1", "no: ordering"), entry("s2", "no: test-only change")}, false},
	} {
		f := newFinishFixture(t)
		cmdtest.WriteTicketFile(t, f.ticket, body(c.entries...))
		err := f.finish(t)
		if c.refused != (err != nil && strings.Contains(err.Error(), "premise rejected")) || !c.refused && err != nil {
			t.Errorf("%s: err = %v, refused = %v", c.name, err, c.refused)
		}
	}
}
