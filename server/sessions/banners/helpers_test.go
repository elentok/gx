package banners_test

import (
	"os"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
)

// The servertest harness runs this test binary as its session holder;
// without the call the binary re-runs the suite in every child and forks
// without end.
func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	os.Exit(m.Run())
}

// Aliases for the helpers that live in servertest, so the callers here keep
// their short names.
const (
	apiError401       = rigs.APIError401
	apiErrorNoStatus  = rigs.APIErrorNoStatus
	apiError403       = rigs.APIError403
	apiErrorEdge      = rigs.APIErrorEdge
	reply             = rigs.Reply
	testFlushInterval = servertest.FlushInterval
)

type slackHook = rigs.SlackHook

var (
	report                 = servertest.Report
	readMeta               = servertest.ReadMeta
	waitForSession         = servertest.WaitForSession
	waitForHolder          = servertest.WaitForHolder
	waitForSubmitted       = servertest.WaitForSubmitted
	waitForScreen          = servertest.WaitForScreen
	writeTranscript        = servertest.WriteTranscript
	startFakeSessionWith   = servertest.StartFakeSessionWith
	stopFakeSession        = servertest.StopFakeSession
	failureNow             = rigs.FailureNow
	waitForFailure         = rigs.WaitForFailure
	waitFor                = servertest.Await
	newSlackHook           = rigs.NewSlackHook
	idleWithAction         = servertest.IdleWithAction
	withAlerts             = servertest.WithAlerts
	startBannerSession     = servertest.StartBannerSession
	reach                  = servertest.Reach
	waitAlerts             = servertest.WaitAlerts
	openTUI                = servertest.OpenTUI
	reportFocus            = servertest.ReportFocus
	startGrillingSessionIn = rigs.StartGrillingSessionIn
	writeAssistantMessage  = rigs.WriteAssistantMessage
)
