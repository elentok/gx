package ticketspec

import (
	"strings"
	"testing"
)

func TestClaimProblems(t *testing.T) {
	for name, tc := range map[string]struct{ claim, want string }{
		"spec claim with a command":    {"{id: C1, claim: x, command: c, commit: a, status: verified}", ""},
		"a fact with file and func":    {"{id: C1, claim: x, file: a.go, func: F, commit: a, status: verified, tickets: [t]}", ""},
		"a fact about a non-code file": {"{id: C1, claim: x, file: a.yaml, commit: a, status: verified, tickets: [t]}", ""},
		"needs a run, no proof yet":    {"{id: C1, claim: x, commit: a, status: not-verified, needs_run: true, tickets: [t]}", ""},
		"no proof":                     {"{id: C1, claim: x, commit: a, status: verified}", "name its proof"},
		"no commit":                    {"{id: C1, claim: x, command: c, status: verified}", "commit is required"},
		"writer cannot say wrong":      {"{id: C1, claim: x, command: c, commit: a, status: wrong}", "verified or not-verified"},
		"verified yet needs a run":     {"{id: C1, claim: x, commit: a, status: verified, needs_run: true}", "needs_run goes with"},
		"fact without file":            {"{id: C1, claim: x, command: c, commit: a, status: verified, tickets: [t]}", "names its file"},
		"code fact without func":       {"{id: C1, claim: x, file: a.go, commit: a, status: verified, tickets: [t]}", "names its func"},
		"unknown ticket":               {"{id: C1, claim: x, file: a.md, commit: a, status: verified, tickets: [z]}", `"z" is not a ticket`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseDraftPlan([]byte("tickets:\n  - {slug: t, title: T}\nclaims:\n  - " + tc.claim + "\n"))
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("err = %v, want none", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestRecordPass_ASecondWrongVerdictGetsItsOwnRecordAndPassesAreCapped(t *testing.T) {
	p := DraftPlan{Claims: []CodeClaim{{ID: "C1", Claim: "a", Command: "c", Commit: "a", Status: ClaimVerified}}}
	wrong := []ClaimResult{{ID: "C1", Status: ClaimWrong, Proof: "no"}}
	for pass := 1; pass <= MaxClaimPasses; pass++ {
		if err := p.RecordPass(wrong); err != nil {
			t.Fatalf("pass %d: %v", pass, err)
		}
		p.Claims[0].Claim += "a"
	}
	if got := []string{p.WrongClaims[0].Ref, p.WrongClaims[1].Ref, p.WrongClaims[3].Ref}; strings.Join(got, " ") != "C1 C1.2 C1.4" {
		t.Errorf("refs = %v", got)
	}
	if err := p.RecordPass(wrong); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("a pass over the limit: %v", err)
	}
	for _, line := range p.ClaimToDo(nil) {
		if strings.HasPrefix(line, "checker pass") {
			t.Errorf("past the limit a pass is still asked: %s", line)
		}
	}
}

func TestClaimToDo_ADesignFixIsAskedBeforeTheReview(t *testing.T) {
	p := DraftPlan{WrongClaims: []WrongClaim{{Ref: "C1", ID: "C1", Fix: "drop the cache", Design: true}}}
	got := p.ClaimToDo(nil)
	if len(got) != 1 || !strings.Contains(got[0], "ask the person now") {
		t.Errorf("to do = %v", got)
	}
}

func TestRenderDraftBody_FactsDoNotCountForFileOverlap(t *testing.T) {
	p, err := ParseDraftPlan([]byte(`tickets:
  - {slug: a, title: A}
  - {slug: b, title: B}
claims:
  - {id: C1, claim: Seeds a store., file: testutil/seed.go, func: Seed, commit: abc, status: verified, tickets: [a, b]}
`))
	if err != nil {
		t.Fatal(err)
	}
	got := p.FileOverlapMisses("/tmp/demo-impl", func(t DraftTicket) string {
		t.Facts, _ = p.FactsFor(t.Slug, func(CodeClaim) bool { return true })
		return RenderDraftBody(t, "", WriterParts{})
	})
	if len(got) != 0 {
		t.Errorf("a shared fact file is an overlap: %v", got)
	}
}

// The Creates line informs the writer. It plans nothing, so a ticket passes the
// same claim lint with this gx as with one that does not know the line.
func TestRenderDraftBody_TheCreatesLineIsNoClaim(t *testing.T) {
	body := RenderDraftBody(DraftTicket{Title: "T", Creates: []string{"a/new_test.go", "gx tickets export"}}, "",
		WriterParts{WhatToBuild: "Work.", Acceptance: "- [ ] done"})
	if claims := ExtractClaims(body, []string{"a"}); len(claims) != 0 {
		t.Errorf("claims = %v", claims)
	}
	if !strings.Contains(body, "- Creates: a/new_test.go, gx tickets export\n") {
		t.Errorf("body lacks the Creates line:\n%s", body)
	}
}
