package sessions_test

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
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
	turnDurationLine  = servertest.TurnDurationLine
	testFlushInterval = servertest.FlushInterval
)

type slackHook = rigs.SlackHook

var (
	report                 = servertest.Report
	readMeta               = servertest.ReadMeta
	waitForHolder          = servertest.WaitForHolder
	waitForSnapshot        = rigs.WaitForSnapshot
	waitForSession         = servertest.WaitForSession
	startFakeSession       = servertest.StartFakeSession
	appendLines            = servertest.AppendLines
	waitFor                = servertest.Await
	newSlackHook           = rigs.NewSlackHook
	startBannerSession     = servertest.StartBannerSession
	reach                  = servertest.Reach
	waitAlerts             = servertest.WaitAlerts
	openTUI                = servertest.OpenTUI
	reportFocus            = servertest.ReportFocus
	startGrillingSessionIn = rigs.StartGrillingSessionIn
	storeWithMapStep       = rigs.StoreWithMapStep
	writeAssistantMessage  = rigs.WriteAssistantMessage
	clearByInput           = rigs.ClearByInput
	startWebDesign         = rigs.StartWebDesign
	sessionToken           = rigs.SessionToken
	rowToken               = rigs.RowToken
	webSessionWrite        = rigs.WebSessionWrite
	webTargetWrite         = rigs.WebTargetWrite
)

type designsFixture struct {
	h    *servertest.Harness
	ctx  context.Context
	evs  <-chan wire.Event
	repo string
	base string
	ck   *http.Cookie
}

// startDesigns starts a server with a map epic "map" and a plain epic "plain"
// in project proj, whose repo is the trunk checkout, with the web mux up.
func startDesigns(t *testing.T, opts ...func(*server.Config)) designsFixture {
	t.Helper()
	d := rigs.StartDesigns(t, opts...)
	return designsFixture{h: d.H, ctx: d.Ctx, evs: d.Evs, repo: d.Repo, base: d.Base, ck: d.Ck}
}
