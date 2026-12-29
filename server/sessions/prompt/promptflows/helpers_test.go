package promptflows_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/holderattach"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

// firstPromptGrace is the short resend wait. Only a test that exercises a
// nudge, a retype, a give-up or a start timeout asks for it, by name.
const firstPromptGrace = rigs.FirstPromptGrace

// longPromptGrace is the default resend wait: longer than any test wait
// (servertest.WaitForSubmitted waits 10s), so a loaded machine cannot make
// the server retype an answer the test is still waiting to see.
const longPromptGrace = 30 * time.Second

const (
	runEndText     = rigs.RunEndText
	countdownDelay = rigs.CountdownDelay
)

type grillingFixture = rigs.GrillingFixture

var (
	readMeta               = servertest.ReadMeta
	report                 = servertest.Report
	submitted              = servertest.Submitted
	waitForHolder          = servertest.WaitForHolder
	waitForOwnInput        = holderattach.WaitForOwnInput
	attachToSession        = holderattach.AttachToSession
	nextOwner              = holderattach.NextOwner
	ownerWait              = holderattach.OwnerWait
	waitForSession         = servertest.WaitForSession
	waitForSubmitted       = servertest.WaitForSubmitted
	waitUntil              = servertest.WaitUntil
	storeWithMapStep       = rigs.StoreWithMapStep
	writeAssistantMessage  = rigs.WriteAssistantMessage
	clearByInput           = rigs.ClearByInput
	startAdvancing         = rigs.StartAdvancing
	startHeldAdvancing     = rigs.StartHeldAdvancing
	endTurn                = rigs.EndTurn
	sessionSnapshot        = rigs.SessionSnapshot
	autoSends              = rigs.AutoSends
	startWebDesign         = rigs.StartWebDesign
	webSessionWrite        = rigs.WebSessionWrite
	sessionToken           = rigs.SessionToken
	startGrillingSessionIn = rigs.StartGrillingSessionIn
	wantEntry              = rigs.PastedEntry
)

// sentHas reports whether the fake program was sent text as a submitted line.
// A box-ful fake clears a submitted line from its screen, so the log is the record.
func sentHas(t *testing.T, f *grillingFixture, text string) bool {
	t.Helper()
	return strings.Contains(submitted(t, f.Conv), strconv.Quote(text))
}

// waitForSent waits until every text was submitted, in order.
func waitForSent(t *testing.T, f *grillingFixture, texts ...string) {
	t.Helper()
	waitUntil(t, "the sent lines "+strings.Join(texts, ", "), func() bool {
		log := submitted(t, f.Conv)
		for _, text := range texts {
			i := strings.Index(log, strconv.Quote(text))
			if i < 0 {
				return false
			}
			log = log[i+len(strconv.Quote(text)):]
		}
		return true
	})
}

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

func (f designsFixture) shared() rigs.DesignsFixture {
	return rigs.DesignsFixture{H: f.h, Ctx: f.ctx, Evs: f.evs, Repo: f.repo, Base: f.base, Ck: f.ck}
}

// promptFixture is a design session on a fake program with an input box,
// Idle, whose transcript lives under cfg.
type promptFixture struct {
	designsFixture
	id, conv, transcript string
}

func startPromptSession(t *testing.T) promptFixture {
	t.Helper()
	return fromPrompt(rigs.StartPromptSession(t, longPromptGrace))
}

// startPromptSessionWithShortGrace is for a test that exercises a nudge, a
// retype or a give-up.
func startPromptSessionWithShortGrace(t *testing.T) promptFixture {
	t.Helper()
	return fromPrompt(rigs.StartPromptSession(t, firstPromptGrace))
}

// fixture is the servertest fixture the shared methods run on.
func (f promptFixture) fixture() rigs.PromptFixture {
	return rigs.PromptFixture{DesignsFixture: f.shared(), ID: f.id, Conv: f.conv, Transcript: f.transcript}
}

func fromPrompt(p rigs.PromptFixture) promptFixture {
	return promptFixture{designsFixture: fromShared(p.DesignsFixture), id: p.ID, conv: p.Conv, transcript: p.Transcript}
}

func (f promptFixture) prompt(t *testing.T, text string) wire.SessionResult {
	t.Helper()
	return f.fixture().Prompt(t, text)
}
