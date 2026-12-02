package serverenv_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/testutil/serverenv"
)

// config has the server.Config fields Isolate fills.
type config struct {
	Env                []string
	SessionsDir        string
	ConversationsDir   string
	LimitsReadInterval time.Duration
}

func TestIsolate_TurnsLimitsTimerOffAndDropsCodexHome(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())

	got := serverenv.Isolate(t, config{})

	if got.LimitsReadInterval >= 0 {
		t.Errorf("LimitsReadInterval = %v, want negative (timer off)", got.LimitsReadInterval)
	}
	if i := slices.IndexFunc(got.Env, func(kv string) bool { return strings.HasPrefix(kv, "CODEX_HOME=") }); i >= 0 {
		t.Errorf("Env holds %q, want no inherited CODEX_HOME", got.Env[i])
	}
}

func TestIsolate_KeepsTheTestsOwnLimitsInterval(t *testing.T) {
	got := serverenv.Isolate(t, config{LimitsReadInterval: time.Hour})

	if got.LimitsReadInterval != time.Hour {
		t.Errorf("LimitsReadInterval = %v, want %v", got.LimitsReadInterval, time.Hour)
	}
}
