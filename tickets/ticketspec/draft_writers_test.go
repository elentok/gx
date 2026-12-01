package ticketspec

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// writerPlan builds a draft plan with one implement ticket per writer number,
// then one verify ticket per verifyWriters number.
func writerPlan(writers []int, verifyWriters ...int) []byte {
	var b strings.Builder
	b.WriteString("tickets:\n")
	for i, w := range writers {
		fmt.Fprintf(&b, "  - {slug: t%d, title: T, writer: %d}\n", i, w)
	}
	for i, w := range verifyWriters {
		fmt.Fprintf(&b, "  - {slug: v%d, title: V, type: verify, writer: %d}\n", i, w)
	}
	return []byte(b.String())
}

func TestParseDraftPlan_WriterGroups(t *testing.T) {
	for name, tc := range map[string]struct {
		plan []byte
		want string // "" accepts the plan
	}{
		"under 4 without writers":   {writerPlan([]int{0, 0, 0}), ""},
		"under 4 refuses a writer":  {writerPlan([]int{0, 1, 0}), "t1: remove `writer`"},
		"verify does not count":     {writerPlan([]int{0, 0, 0}, 0), ""},
		"3 per writer":              {writerPlan([]int{1, 1, 1, 2}), ""},
		"4 for one writer":          {writerPlan([]int{1, 1, 1, 1}), "writer 1 has 4 tickets (t0, t1, t2, t3); the limit is 3"},
		"a verify ticket counts":    {writerPlan([]int{1, 1, 1, 2}, 1), "writer 1 has 4 tickets"},
		"4 or more need a writer":   {writerPlan([]int{1, 1, 0, 2}), "t2: name its `writer`"},
		"verify needs no writer":    {writerPlan([]int{1, 1, 2, 2}, 0), ""},
		"negative":                  {writerPlan([]int{-1}), "writer -1 must be 1 or more"},
		"writers need not be dense": {writerPlan([]int{2, 2, 7, 7}), ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseDraftPlan(tc.plan)
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("err = %v, want none", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestRenderDraftBody_KeepsWriterParts(t *testing.T) {
	ticket := DraftTicket{Title: "T", TestFiles: []string{"a_test.go"}}
	parts := WriterParts{
		WhatToBuild: "Build it.",
		Acceptance:  "- [ ] done",
		SeamDetails: "- the seam\n\n```text\n### Details\n```",
		LookDetails: "- the helper",
	}
	body := RenderDraftBody(ticket, "", parts)
	if got := ParseWriterParts(body); got != parts {
		t.Errorf("parts = %+v, want %+v\n%s", got, parts, body)
	}
	if strings.Contains(body, "none — the plan names no entry symbols") {
		t.Errorf("writer details replace the none line:\n%s", body)
	}
	if got := ParseWriterParts(RenderDraftBody(ticket, "", WriterParts{})); got != (WriterParts{}) {
		t.Errorf("skeleton parts = %+v, want none", got)
	}
}

func TestExtractClaims_CommandArguments(t *testing.T) {
	for name, tc := range map[string]struct {
		span string
		want []string // kind and target of each claim past the gx command itself
	}{
		"go-test":             {"gx brief go-test -run '^TestX$' -count 1 ./a ./b/...", []string{"test-pattern ^TestX$", "path a", "path b"}},
		"go-test equals":      {"gx brief go-test -run=TestX ./...", []string{"test-pattern TestX"}},
		"go test":             {"go test ./a -run TestX", []string{"test-pattern TestX", "path a"}},
		"no tests on purpose": {"go test -run '^$' -bench . ./a", []string{"path a"}},
		"placeholders":        {"gx brief go-test -run <name> ./<pkg>", nil},
		"vet":                 {"gx brief go-vet ./a", []string{"path a"}},
		"vitest":              {"gx brief -C webui vitest src/epic src/a.test.ts Name", []string{"path webui/src/epic", "path webui/src/a.test.ts"}},
		"playwright":          {"gx brief -C webui playwright disk.e2e.ts 76 77 --repeat-each 3 --workers=2", []string{"path webui/e2e/disk.e2e.ts", "flow 76", "flow 77"}},
		"playwright piped":    {"gx brief -C webui playwright --base main 5 | head", []string{"banned", "flow 5"}},
		"banned":              {"pnpm exec tsc", []string{"banned"}},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, c := range ExtractClaims("`"+tc.span+"`", nil) {
				switch c.Kind {
				case ClaimCommand:
				case ClaimTestPattern:
					got = append(got, "test-pattern "+c.Pattern)
				case ClaimPath:
					got = append(got, "path "+c.File)
				case ClaimFlow:
					got = append(got, fmt.Sprintf("flow %d", c.Flow))
				default:
					got = append(got, string(c.Kind))
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("claims = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLintClaims_AnUnwrittenBlockerLeavesAPlannableNamePending(t *testing.T) {
	env := LintEnv{GoTests: []string{}, Flows: map[int]bool{}}
	blocker := LintEntry{Name: "a", Type: "implement", Body: "## What to build\n\n" + DraftMarker + "\n"}
	dependent := LintEntry{Name: "b", Type: "implement", BlockedBy: []string{"a"},
		Body: "`gx brief go-test -run '^TestNew$'` and `pnpm exec tsc`"}
	r := LintClaims([]LintEntry{dependent}, []LintEntry{blocker}, env)
	if len(r.Pending) != 1 || !strings.Contains(r.Pending[0].Text, "unchecked until a is written") {
		t.Errorf("pending = %+v", r.Pending)
	}
	if len(r.Misses) != 1 || !strings.Contains(r.Misses[0].Text, "banned command") {
		t.Errorf("a name that can never be planned stays a miss: %+v", r.Misses)
	}
	blocker.Body = "## What to build\n\nIt adds `TestNew`.\n"
	r = LintClaims([]LintEntry{dependent}, []LintEntry{blocker}, env)
	if len(r.Planned) != 1 || len(r.Pending) != 0 {
		t.Errorf("planned = %+v, pending = %+v", r.Planned, r.Pending)
	}
}
