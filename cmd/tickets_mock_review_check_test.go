package cmd

import (
	"path/filepath"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/testutil"
)

// The server runs this verb in the branch's build, from inside that checkout.
func TestExecute_MockReviewCheckWritesTheResultFile(t *testing.T) {
	for _, tc := range []struct {
		name, ticket string
		want         mockreview.Outcome
		cause        string
	}{
		{name: "nothing to check", ticket: "---\nid: \"01\"\ntype: mock-review\nstatus: claimed\n---\n# Mock review\n",
			want: mockreview.Clean},
		{name: "cannot run", ticket: "---\nid: \"01\"\ntype: task\nstatus: open\n---\n# Task\n",
			want: mockreview.CannotRun, cause: "the epic has no mock review ticket"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			epic := filepath.Join(t.TempDir(), "epic")
			testutil.WriteFile(t, epic, "issues/01-review.md", tc.ticket)
			result := filepath.Join(t.TempDir(), "result.json")
			repo := cmdtest.GxCheckout(t)
			args := mockreview.ChildArgs(epic, repo, result)
			// A verb that delegated would not reach the result file.
			del := cmdtest.FakeDelegation(args...)

			_, errOut, code, err := runDelegated(t, del, repo, args...)

			if err != nil || code != 0 {
				t.Fatalf("exit = %d, err = %v, stderr = %q", code, err, errOut)
			}
			got, err := mockreview.ReadResult(result)
			if err != nil {
				t.Fatal(err)
			}
			cause := ""
			if got.Cause != nil {
				cause = got.Cause.Error()
			}
			if got.Outcome != tc.want || cause != tc.cause {
				t.Errorf("result = %q, cause %q, want %q, %q", got.Outcome, cause, tc.want, tc.cause)
			}
		})
	}
}
