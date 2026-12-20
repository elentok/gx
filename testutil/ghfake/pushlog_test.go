package ghfake

import "testing"

// failRecorder notes a Fatalf instead of ending the test, so a test can expect
// the git helper to fail.
type failRecorder struct {
	testing.TB
	failed bool
}

func (f *failRecorder) Fatalf(string, ...any) { f.failed = true }

func TestPushLog_LogsPushesAfterInstallAndRefusesListedBranches(t *testing.T) {
	o := NewOrigin(t, "main")
	git(t, o.Local, nil, "branch", "refused")
	git(t, o.Local, nil, "branch", "allowed")
	if err := InstallPushLog(o.Bare, []string{"refused"}); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadPushLog(o.Bare); err != nil || len(got) != 0 {
		t.Fatalf("log before any push = %+v, %v", got, err)
	}
	rec := &failRecorder{TB: t}
	git(rec, o.Local, nil, "push", "-q", "origin", "refused")
	if !rec.failed {
		t.Fatal("push to a refused branch was accepted")
	}
	git(t, o.Local, nil, "push", "-q", "origin", "allowed")
	got, err := ReadPushLog(o.Bare)
	if err != nil || len(got) != 2 {
		t.Fatalf("log = %+v, %v; want two entries", got, err)
	}
	if !got[0].Refused || got[0].Ref != "refs/heads/refused" {
		t.Errorf("first = %+v, want a refused push of refused", got[0])
	}
	if got[1].Refused || got[1].Ref != "refs/heads/allowed" || got[1].New == "" {
		t.Errorf("second = %+v, want an accepted push of allowed", got[1])
	}
}
