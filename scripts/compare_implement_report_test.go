package scripts_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	oldSkillBody = "# gx Implement\n\nFork at 105K. This old text is the long one."
	newSkillBody = "# gx Implement\n\nThe new text."
)

// reportTicket is one seeded implement ticket with its single session.
type reportTicket struct {
	epic, id, parent string
	status, agent    string // defaults: done, claude
	model            string // default: Sonnet 5.6
	text             string // the launched skill text
	input, output    int
	checkExit        int
	noTranscript     bool
	noCheck          bool
	kind             string // default: implement
	original         string // original_address, kept when a ticket moves
	body             string
	reads            []string // guidance files read, 283 characters each, with no edit after
}

type reportStore struct {
	compareFixture
	repo             string
	oldRev, newRev   string
	checks           strings.Builder
	seeded, sessions int
}

func newReportStore(t *testing.T) *reportStore {
	t.Helper()
	s := &reportStore{home: t.TempDir(), data: t.TempDir(), repo: t.TempDir()}
	gitIn(t, s.repo, "init", "-q")
	commit := func(body string, index, tracker, rules int) string {
		writeFile(t, filepath.Join(s.repo, "skills", "gx-implement", "SKILL.md"), "---\nname: gx-implement\n---\n\n"+body+"\n")
		writeFile(t, filepath.Join(s.repo, ".ai", "index.md"), strings.Repeat("i", index))
		writeFile(t, filepath.Join(s.repo, "skills", "gx-local-tracker.md"), strings.Repeat("t", tracker))
		writeFile(t, filepath.Join(s.repo, "skills", "gx-test-guidelines", "SKILL.md"), strings.Repeat("r", rules))
		gitIn(t, s.repo, "add", "-A")
		gitIn(t, s.repo, "commit", "-qm", "skill")
		return gitIn(t, s.repo, "rev-parse", "HEAD")
	}
	s.oldRev, s.newRev = commit(oldSkillBody, 1000, 2000, 400), commit(newSkillBody, 500, 1500, 300)
	return s
}

func (s *reportStore) add(t *testing.T, tk reportTicket) {
	t.Helper()
	if tk.status == "" {
		tk.status = "done"
	}
	if tk.agent == "" {
		tk.agent = "claude"
	}
	if tk.model == "" {
		tk.model = "claude-sonnet-5-6"
	}
	if tk.kind == "" {
		tk.kind = "implement"
	}
	s.sessions++
	session := fmt.Sprintf("00000000-0000-0000-0000-%012d", s.sessions)
	writeFile(t, filepath.Join(s.data, "gx", "tickets", "gx", tk.epic, "issues", tk.id+"-x.md"),
		fmt.Sprintf("---\nid: %q\ntype: %s\nstatus: %s\nagent: %s\nparent: %q\noriginal_address: %s\ndone_at: 2026-12-28T10:00:00Z\nsession_ids:\n    - %s\n---\n%s\n",
			tk.id, tk.kind, tk.status, tk.agent, tk.parent, tk.original, session, tk.body))
	if !tk.noTranscript {
		at := "2026-12-22T09:00:00Z"
		if tk.text == newSkillBody {
			at = "2026-12-26T09:00:00Z"
		}
		var calls, results []map[string]any
		for i, name := range tk.reads {
			id := fmt.Sprintf("t%d-%s", i, session)
			calls = append(calls, toolUse(id, "Read", "file_path", "/repo/"+name))
			results = append(results, resultLine(at, id, strings.Repeat("a", 283)))
		}
		lines := []map[string]any{
			userLine(at, map[string]any{"type": "text", "text": "Base directory for this skill: /h/.claude/skills/gx-implement\n\n" + tk.text}),
			replyLine(at, "m-"+session, tk.model, tokenUsage{input: tk.input, output: tk.output}, calls...),
		}
		s.transcript(t, session+".jsonl", append(lines, results...)...)
	}
	if !tk.noCheck {
		fmt.Fprintf(&s.checks, `{"link":"ticket","epic":%q,"ticket":%q,"exit":%d}`+"\n", tk.epic, tk.id, tk.checkExit)
		writeFile(t, filepath.Join(s.data, "gx", "check", "gx.jsonl"), s.checks.String())
	}
}

// planned adds one planned ticket in its own epic per index in [0, epics).
func (s *reportStore) planned(t *testing.T, epics int, tk reportTicket) {
	t.Helper()
	for range epics {
		s.seeded++
		tk.epic, tk.id = fmt.Sprintf("epic-%03d", s.seeded), "01"
		s.add(t, tk)
	}
}

func (s *reportStore) report(t *testing.T) string {
	t.Helper()
	cmd := s.command(t)
	cmd.Args = append(cmd.Args, "--repo", s.repo, s.oldRev, s.newRev)
	cmd.Env = append(cmd.Env, "PATH="+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the report run must exit successfully: %v\n%s", err, out)
	}
	return string(out)
}

func wantLines(t *testing.T, out string, patterns ...string) {
	t.Helper()
	for _, pattern := range patterns {
		if !regexp.MustCompile(`(?m)^\s*` + pattern + `$`).MatchString(out) {
			t.Errorf("no line matches %q in\n%s", pattern, out)
		}
	}
}

func TestCompareImplementReport_ShowsSidesTrimAndSigns(t *testing.T) {
	s := newReportStore(t)
	s.planned(t, 10, reportTicket{text: oldSkillBody, input: 30_000, output: 100_000})
	s.planned(t, 10, reportTicket{text: newSkillBody, input: 20_000, output: 200_000})
	// epic-011 is the first after ticket; epic-012 the second.
	s.add(t, reportTicket{epic: "epic-011", id: "01b", parent: "01", text: newSkillBody, output: 100_000})
	s.add(t, reportTicket{epic: "epic-012", id: "02", text: newSkillBody, input: 20_000, output: 200_000, checkExit: 1})

	out := s.report(t)

	wantLines(t, out,
		`Before: 1 distinct text, 10 planned tickets`,
		`text [0-9a-f]{16} \(60 characters, first launched 2026-12-22\): 10 tickets`,
		`After: 1 distinct text, 11 planned tickets`,
		`text [0-9a-f]{16} \(29 characters, first launched 2026-12-26\): 11 tickets`,
		`Note: the before side has fewer than 200 planned tickets`,
		`Note: the after side has fewer than 200 planned tickets`,
		`Left out by model or harness: 0 planned tickets`,
		`launched skill size: before 60 characters, after 29, difference -31`,
		`first-call tokens: before 30000, after 20000, difference -10000`,
		`cost per planned ticket with its forks: before \$1\.06, after \$2\.13, difference \+\$1\.07, 95% interval \[\+\$0\.98, \+\$1\.\d\d\], epics 10 and 10: clearly worse`,
		`share that forked: before 0\.0%, after 9\.1%, difference \+9\.1 points, 95% interval \[\+0\.0, \+\d+\.\d\] points, epics 10 and 10: no large harm seen; cannot tell if it is lower`,
		`share with a failed gx check: before 0\.0%, after 9\.1%, difference \+9\.1 points, 95% interval \[\+0\.0, \+\d+\.\d\] points, epics 10 and 10: no large harm seen`,
	)
	if strings.Contains(out, "quality is the same") {
		t.Errorf("the report must never claim equal quality:\n%s", out)
	}
	if again := s.report(t); again != out {
		t.Errorf("second report =\n%s\nwant the same as the first\n%s", again, out)
	}
}

func TestCompareImplementReport_CountsForksWithTheirParent(t *testing.T) {
	s := newReportStore(t)
	s.planned(t, 1, reportTicket{text: oldSkillBody, output: 100_000})
	after := reportTicket{text: newSkillBody, output: 100_000}
	s.planned(t, 3, after) // epic-002, 003, 004
	fork := func(epic, id, parent, status string) {
		s.add(t, reportTicket{epic: epic, id: id, parent: parent, status: status, model: "claude-opus-5-6", text: newSkillBody, output: 100_000})
	}
	fork("epic-002", "01b", "01", "done")
	fork("epic-002", "01c", "01b", "done")
	fork("epic-003", "01b", "01", "cancelled")
	fork("epic-004", "01b", "01", "open")

	out := s.report(t)

	// Opus 5.6 output is twice the Sonnet price: the family costs 1 + 2 + 2, the other ticket 1.
	wantLines(t, out,
		`After: 1 distinct text, 2 planned tickets`,
		`Not counted yet, with an unfinished fork: 1 planned ticket`,
		`cost per planned ticket with its forks: before \$1\.00, after \$3\.00, .*`,
		`share that forked: before 0\.0%, after 50\.0%, .*`,
	)
}

func (s *reportStore) review(t *testing.T, epic string) {
	t.Helper()
	s.add(t, reportTicket{epic: epic, id: "09", kind: "code-review", text: "none", noTranscript: true, noCheck: true})
}

// reviewed adds planned tickets in their own epics, each with a finished review.
func (s *reportStore) reviewed(t *testing.T, epics int, tk reportTicket) []string {
	t.Helper()
	var names []string
	for range epics {
		s.planned(t, 1, tk)
		names = append(names, fmt.Sprintf("epic-%03d", s.seeded))
		s.review(t, names[len(names)-1])
	}
	return names
}

// unrun adds a ticket that is only read from the store.
func (s *reportStore) unrun(t *testing.T, tk reportTicket) {
	t.Helper()
	tk.noTranscript, tk.noCheck = true, true
	s.add(t, tk)
}

func TestCompareImplementReport_ShowsReviewSigns(t *testing.T) {
	s := newReportStore(t)
	before := reportTicket{text: oldSkillBody, output: 100_000}
	after := reportTicket{text: newSkillBody, output: 100_000}
	s.reviewed(t, 10, before)
	for i, epic := range s.reviewed(t, 10, after) {
		s.unrun(t, reportTicket{epic: epic, id: "10", parent: "09"})
		s.unrun(t, reportTicket{epic: epic, id: "10b", parent: "10"})
		s.unrun(t, reportTicket{epic: epic, id: "11", parent: "09", status: "cancelled"})
		followUp := reportTicket{epic: "follow-ups", id: fmt.Sprintf("%d", 100+i), status: "open", body: "From gx:" + epic + "/09."}
		if i%2 == 0 {
			followUp.epic, followUp.original, followUp.id = "ready-follow-ups-2", "gx:follow-ups/"+followUp.id, fmt.Sprintf("%d", 200+i)
		}
		s.unrun(t, followUp)
		s.unrun(t, reportTicket{epic: "follow-ups", id: fmt.Sprintf("%d", 300+i), status: "open", body: "From gx:" + epic + "/09a."})
	}
	s.planned(t, 1, after) // no finished review
	mixed := s.reviewed(t, 1, before)[0]
	s.add(t, reportTicket{epic: mixed, id: "02", text: newSkillBody, output: 100_000})

	out := s.report(t)

	wantLines(t, out,
		`review fix tickets per planned ticket: before 0\.00, after 2\.00, difference \+2\.00, 95% interval \[\+2\.00, \+2\.00\], epics 10 and 10: clearly worse`,
		`review follow-ups per planned ticket: before 0\.00, after 1\.00, difference \+1\.00, 95% interval \[\+1\.00, \+1\.00\], epics 10 and 10: clearly worse`,
		`left out of both, epics with no finished review: 1, with planned tickets on both sides: 1`,
		`Gate: clearly worse: review fix tickets per planned ticket, review follow-ups per planned ticket\. .*`,
	)
}

func TestCompareImplementReport_ShowsOtherGuidanceFiles(t *testing.T) {
	s := newReportStore(t)
	s.planned(t, 1, reportTicket{text: oldSkillBody, reads: []string{".ai/index.md", "skills/gx-test-guidelines/SKILL.md"}})
	s.planned(t, 1, reportTicket{text: oldSkillBody})
	s.planned(t, 1, reportTicket{text: newSkillBody})
	s.planned(t, 1, reportTicket{text: newSkillBody}) // epic-004
	s.add(t, reportTicket{epic: "epic-004", id: "01b", parent: "01", text: newSkillBody, reads: []string{"skills/gx-local-tracker.md"}})
	s.planned(t, 1, reportTicket{text: newSkillBody}) // epic-005
	s.add(t, reportTicket{epic: "epic-005", id: "01b", parent: "01", text: newSkillBody, noTranscript: true})

	out := s.report(t)

	wantLines(t, out,
		`\.ai/index\.md: before 1000 characters x 50\.0% = 500, after 500 characters x 0\.0% = 0`,
		`skills/gx-local-tracker\.md: before 2000 characters x 0\.0% = 0, after 1500 characters x 50\.0% = 750`,
		`skills/gx-test-guidelines/SKILL\.md: before 400 characters x 50\.0% = 200, after 300 characters x 0\.0% = 0`,
		`guidance tokens read before the first edit \(estimate, 2\.83 characters per token\): before 100, after 0`,
		`left out of these four, missing transcript: before 0, after 1`,
	)
}

func TestCompareImplementReport_Edges(t *testing.T) {
	before := reportTicket{text: oldSkillBody, input: 1000, output: 100_000}
	after := reportTicket{text: newSkillBody, input: 1000, output: 100_000}
	for _, tc := range []struct {
		name string
		seed func(t *testing.T, s *reportStore)
		want []string
		not  string
	}{
		{
			name: "no saved text holds the new body",
			seed: func(t *testing.T, s *reportStore) { s.planned(t, 1, before) },
			want: []string{`Cannot compare: no saved skill text holds the body at the new revision\.`},
			not:  "Warning signs",
		},
		{
			name: "one side is empty",
			seed: func(t *testing.T, s *reportStore) { s.planned(t, 1, after) },
			want: []string{`Cannot compare: the before side has no Sonnet 5\.6 planned tickets\.`},
			not:  "Warning signs",
		},
		{
			name: "fewer than 10 epics on one side",
			seed: func(t *testing.T, s *reportStore) {
				s.reviewed(t, 10, before)
				s.reviewed(t, 9, reportTicket{text: newSkillBody, output: 900_000, checkExit: 1})
			},
			want: []string{
				`review fix tickets per planned ticket: .* epics 10 and 9: too few epics to judge`,
				`review follow-ups per planned ticket: .* epics 10 and 9: too few epics to judge`,
				`Gate: too few epics to judge`,
				`cost per planned ticket with its forks: .* epics 10 and 9: too few epics to judge`,
				`share that forked: .* epics 10 and 9: too few epics to judge`,
				`share with a failed gx check: .* epics 10 and 9: too few epics to judge`,
			},
			not: "no large harm seen",
		},
		{
			name: "wholly lower cost",
			seed: func(t *testing.T, s *reportStore) {
				s.planned(t, 10, before)
				s.planned(t, 10, reportTicket{text: newSkillBody, output: 50_000})
			},
			want: []string{
				`cost per planned ticket with its forks: .* difference -\$0\.50, .*: clearly lower`,
				`Gate: no large harm seen; too few epics to judge: review fix tickets per planned ticket, review follow-ups per planned ticket`,
			},
		},
		{
			name: "left out by model, harness or neither side",
			seed: func(t *testing.T, s *reportStore) {
				s.planned(t, 1, before)
				s.planned(t, 1, after)
				s.planned(t, 1, reportTicket{text: newSkillBody, model: "claude-opus-5-6"})
				s.planned(t, 1, reportTicket{text: newSkillBody, agent: "codex", noTranscript: true})
				s.planned(t, 1, reportTicket{text: "# Another text without a fork point"})
			},
			want: []string{
				`After: 1 distinct text, 1 planned ticket`,
				`Left out by model or harness: 2 planned tickets`,
				`On neither side: 1 planned ticket`,
			},
		},
		{
			name: "missing transcript and check record in a fork",
			seed: func(t *testing.T, s *reportStore) {
				s.planned(t, 1, before)
				s.planned(t, 2, after) // epic-002, 003
				s.add(t, reportTicket{epic: "epic-002", id: "01b", parent: "01", text: newSkillBody, noTranscript: true})
				s.add(t, reportTicket{epic: "epic-003", id: "01b", parent: "01", text: newSkillBody, noCheck: true})
			},
			want: []string{
				`cost per planned ticket with its forks: .* epics 1 and 1: too few epics to judge`,
				`left out, missing transcript: before 0, after 1`,
				`share with a failed gx check: .* epics 1 and 1: too few epics to judge`,
				`left out, missing check record: before 0, after 1`,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newReportStore(t)
			tc.seed(t, s)

			out := s.report(t)

			wantLines(t, out, tc.want...)
			if tc.not != "" && strings.Contains(out, tc.not) {
				t.Errorf("report must not hold %q:\n%s", tc.not, out)
			}
		})
	}
}
