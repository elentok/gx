package tickets

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

func TestExecute_TicketsSet_FinishGuardHintedAddressAccepted(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"open", "done"} {
		for _, flag := range []string{"--check-failures", "--known-failures"} { // plus the original address
			t.Run(status+" "+flag, func(t *testing.T) {
				f := promotedFixture(t, status)
				err := f.finish(t)
				m := regexp.MustCompile(`known flake: (\S+) `).FindAllStringSubmatch(fmt.Sprint(err), -1)
				if len(m) != 1 || m[0][1] != "p:ready/01" {
					t.Fatalf("hint = %v, want p:ready/01", err)
				}
				for _, a := range []string{m[0][1], "p:follow-ups/10"} {
					if err := f.finish(t, flag+"="+a); err != nil {
						t.Errorf("address %s: %v", a, err)
					}
				}
			})
		}
	}
}

// ready/02 is made from two archived follow-ups naming TestA and TestB.
func TestExecute_TicketsSet_FinishGuardBatchTicketCoversEachFollowUp(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, addrs, failed, want string }{
		{"one address for two tests", "p:ready/02", "TestA,TestB", ""},
		{"ticket and its original count once", "p:ready/02,p:follow-ups/11", "TestA,TestB", ""},
		{"a test no follow-up names", "p:ready/02,p:follow-ups/01", "TestA,TestB,TestC", "TestC"},
		{"too few addresses for three tests", "p:ready/02", "TestA,TestB,TestC", "at least 3"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFinishFixture(t)
			testutil.EnsureEpicTicketMD(t, filepath.Join(f.projectDir, "follow-ups-archived"))
			testutil.EnsureEpicTicketMD(t, filepath.Join(f.projectDir, "ready"))
			for id, test := range map[string]string{"11": "TestA", "12": "TestB"} {
				testutil.WriteFile(t, f.projectDir, "follow-ups-archived/issues/"+id+"-x.md", "---\nid: \""+id+"\"\nstatus: cancelled\ntype: research\noriginal_address: [\"p:follow-ups/"+id+"\"]\n---\n\n# Flake\n\n## Problem\n\n"+test+" flakes.\n\n## Resolution\n\n- reason: promoted\n")
			}
			testutil.WriteFile(t, f.projectDir, "ready/issues/02-fix.md", "---\nid: \"02\"\nstatus: open\ntype: implement\noriginal_address: [\"p:follow-ups/11\", \"p:follow-ups/12\"]\n---\n\n# Fix both\n")
			f.followUp(t, "01", "Something else flakes.")
			cmdtest.CommitFile(t, f.wt, "a.txt", "a")
			f.record(t, check.ExitFail, "", strings.Split(c.failed, ",")...)
			err := f.finish(t, "--check-failures="+c.addrs)
			if (c.want == "") != (err == nil) || !strings.Contains(fmt.Sprint(err), c.want) && c.want != "" {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if c.want != "" {
				f.assertUnwritten(t)
			}
		})
	}
}
