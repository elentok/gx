package prompt_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/elentok/gx/server/servertest/rigs"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/holderattach"
	"github.com/elentok/gx/server/wire"
)

// Aliases for the helpers that live in servertest, so the callers here keep
// their short names.
const (
	runEndText     = rigs.RunEndText
	countdownDelay = rigs.CountdownDelay
)

var (
	readMeta              = servertest.ReadMeta
	report                = servertest.Report
	screenHas             = servertest.ScreenHas
	waitForHolder         = servertest.WaitForHolder
	waitForOwnInput       = holderattach.WaitForOwnInput
	attachToSession       = holderattach.AttachToSession
	waitForScreen         = servertest.WaitForScreen
	waitForSession        = servertest.WaitForSession
	waitUntil             = servertest.WaitUntil
	storeWithMapStep      = rigs.StoreWithMapStep
	writeAssistantMessage = rigs.WriteAssistantMessage
	startAdvancing        = rigs.StartAdvancing
	endTurn               = rigs.EndTurn
	sessionSnapshot       = rigs.SessionSnapshot
	autoSends             = rigs.AutoSends
	startFakeSession      = servertest.StartFakeSession
	idleWithAction        = servertest.IdleWithAction
	startFakeSessionWith  = servertest.StartFakeSessionWith
	submitted             = servertest.Submitted
	waitForSubmitted      = servertest.WaitForSubmitted
	waitAlerts            = servertest.WaitAlerts
	withAlerts            = servertest.WithAlerts
	writeTranscript       = servertest.WriteTranscript
)

// designsFixture wraps rigs.DesignsFixture with lower-case fields.
type designsFixture struct {
	h    *servertest.Harness
	ctx  context.Context
	evs  <-chan wire.Event
	repo string
	base string
	ck   *http.Cookie
}

func fromShared(d rigs.DesignsFixture) designsFixture {
	return designsFixture{h: d.H, ctx: d.Ctx, evs: d.Evs, repo: d.Repo, base: d.Base, ck: d.Ck}
}

// shared is the servertest fixture the shared methods run on.
func (f designsFixture) shared() rigs.DesignsFixture {
	return rigs.DesignsFixture{H: f.h, Ctx: f.ctx, Evs: f.evs, Repo: f.repo, Base: f.base, Ck: f.ck}
}

func (f promptFixture) keys(t *testing.T, req wire.SessionKeysRequest) wire.SessionResult {
	t.Helper()
	return f.fixture().Keys(t, req)
}

func seedSession(t *testing.T, f promptFixture, id, state string) {
	t.Helper()
	rigs.SeedSession(t, f.fixture(), id, state)
}

func sessionSnapshotOf(t *testing.T, f designsFixture, id string) wire.SessionInfo {
	t.Helper()
	return rigs.SessionSnapshotOf(t, f.shared(), id)
}
