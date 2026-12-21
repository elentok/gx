package schedules

import (
	"slices"
	"testing"
)

func TestCheckArgs_PassTheLockStampBesideTheOutput(t *testing.T) {
	t.Parallel()
	want := []string{"check", "--full", "--lock-stamp", "/state/run-1.log.lock"}
	if got := checkArgs("/state/run-1.log"); !slices.Equal(got, want) {
		t.Errorf("checkArgs = %v, want %v", got, want)
	}
	if got := checkArgs(""); !slices.Equal(got, []string{"check", "--full"}) {
		t.Errorf("without an output checkArgs = %v, want no stamp", got)
	}
}
