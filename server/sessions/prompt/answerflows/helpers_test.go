package prompt_test

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

// Aliases for the helpers that live in servertest, so the callers here keep
// their short names.
const runEndText = rigs.RunEndText

type grillingFixture = rigs.GrillingFixture

var (
	report                 = servertest.Report
	submitted              = servertest.Submitted
	waitForHolder          = servertest.WaitForHolder
	waitForScreen          = servertest.WaitForScreen
	waitForSession         = servertest.WaitForSession
	waitForSubmitted       = servertest.WaitForSubmitted
	storeWithMapStep       = rigs.StoreWithMapStep
	writeAssistantMessage  = rigs.WriteAssistantMessage
	writeRounds            = rigs.WriteRounds
	endTurn                = rigs.EndTurn
	sessionSnapshot        = rigs.SessionSnapshot
	autoSends              = rigs.AutoSends
	startGrillingSessionIn = rigs.StartGrillingSessionIn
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

func sessionSnapshotOf(t *testing.T, f designsFixture, id string) wire.SessionInfo {
	t.Helper()
	return rigs.SessionSnapshotOf(t, f.shared(), id)
}

// promptFixture is a design session on a fake program with an input box,
// Idle, whose transcript lives under cfg.
type promptFixture struct {
	designsFixture
	id, conv, transcript string
}

func startPromptSession(t *testing.T) promptFixture {
	t.Helper()
	return startPromptSessionWithGrace(t, rigs.FirstPromptGrace)
}

// startPromptSessionWithGrace is startPromptSession with a longer wait for a
// typed prompt's turn to start, for a test that must act inside it.
func startPromptSessionWithGrace(t *testing.T, grace time.Duration) promptFixture {
	t.Helper()
	return fromPrompt(rigs.StartPromptSession(t, grace))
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

func (f promptFixture) answer(t *testing.T, req wire.SessionAnswerRequest) wire.SessionResult {
	t.Helper()
	req.ID = f.id
	res, err := f.h.Client.Sessions.Answer(f.ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// launchFixture wraps rigs.LaunchFixture.
type launchFixture struct{ rigs.LaunchFixture }

func startLaunchSessionWith(t *testing.T, tune func(*server.Config), env ...string) launchFixture {
	t.Helper()
	return launchFixture{rigs.StartLaunchSession(t, os.Getenv("PATH"), tune, env...)}
}
