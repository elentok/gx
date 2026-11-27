package watchflows_test

import (
	"os"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
)

const (
	chatPollTestInterval = servertest.ChatPollTestInterval
	chatLine             = servertest.ChatLine
	codexMessageLine     = servertest.CodexMessageLine
	turnDurationLine     = servertest.TurnDurationLine
)

var (
	report              = servertest.Report
	readMeta            = servertest.ReadMeta
	waitForHolder       = servertest.WaitForHolder
	waitForSession      = servertest.WaitForSession
	waitSessionState    = servertest.WaitSessionState
	writeTranscript     = servertest.WriteTranscript
	appendLines         = servertest.AppendLines
	waitFor             = servertest.Await
	chatEventWithin     = servertest.ChatEventWithin
	codexEventWithin    = rigs.CodexEventWithin
	startIdleSwitchable = rigs.StartIdleSwitchable
)

// The servertest harness runs this test binary as its session holder and as
// the fake herdr; without both calls the binary re-runs the suite in every
// child and forks without end.
func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	os.Exit(m.Run())
}
