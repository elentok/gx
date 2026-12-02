package claudelogin_test

import (
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/claudelogin"
)

func TestRetryDelaysDefaultToOneTwoAndFourMinutes(t *testing.T) {
	t.Parallel()
	l := claudelogin.New(claudelogin.Deps{StateDir: t.TempDir(), Options: claudelogin.Options{Off: true}})
	want := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}
	if got := l.RetryDelays(); !slices.Equal(got, want) {
		t.Errorf("RetryDelays = %v, want %v", got, want)
	}
}
