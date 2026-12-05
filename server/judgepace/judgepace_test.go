package judgepace_test

import (
	"testing"

	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/judgepace"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/settings"
)

func TestAsk_ALimitOfOneStartIsSingular(t *testing.T) {
	t.Parallel()
	st := &settings.Holder{}
	st.Store(&settings.Settings{JudgeStartsPerHour: 1})
	noUsage := func(agent.AgentKind) limits.NewestUsage { return limits.NewestUsage{} }
	pace := judgepace.Open(t.TempDir(), st, noUsage, nil)
	if err := pace.RecordStart(); err != nil {
		t.Fatal(err)
	}

	want := "the hourly limit of 1 start is reached"
	if got := pace.Ask(agent.AgentKind("claude")).Why; got != want {
		t.Errorf("Why = %q, want %q", got, want)
	}
}
