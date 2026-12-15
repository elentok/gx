package designflows

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
)

// running is a started fixture; the scenario helpers in this package's test
// files are methods on it.
type running struct{ *fixturetest.Running }

// web is a client of the fixture's web server.
type web = fixturetest.Web

func start(t *testing.T, scenario string) *running {
	t.Helper()
	return &running{fixturetest.Start(t, scenario)}
}

func startWith(t *testing.T, scenario string, env []string, flags ...string) *running {
	t.Helper()
	return &running{fixturetest.StartWith(t, scenario, env, flags...)}
}

// launch is startWith with the kill cleanup handed to register, for a fixture
// that outlives one test.
func launch(t *testing.T, register func(func()), scenario string, env []string, flags ...string) *running {
	t.Helper()
	return &running{fixturetest.Launch(t, register, scenario, env, flags...)}
}

const project = limitseed.Project

// postWhenIdle is post, retried while the server still reports the session as
// working: its status lags the fake's turn, as promptWhenIdle describes.
func (r *running) postWhenIdle(t *testing.T, id, path string, body any) {
	t.Helper()
	w := r.Web(t)
	deadline := time.Now().Add(20 * time.Second)
	for {
		data, ok := w.Try(t, path, body)
		if ok {
			return
		}
		if !strings.Contains(data, "session-not-idle") || time.Now().After(deadline) {
			t.Fatalf("POST %s refused: %s", path, data)
		}
		r.waitIdle(t, id)
	}
}

func TestMain(m *testing.M) {
	os.Exit(fixturetest.Run(m, func() (func(), error) {
		// The shared fixtures' seeding is slow, so they start here, outside
		// every test's time limit. A -run that skips their tests skips them.
		var kills []func()
		teardown := func() {
			for _, k := range kills {
				k()
			}
		}
		for _, p := range prestarts {
			if !fixturetest.RunMatches(p.tests...) {
				continue
			}
			if p.raw == nil { // a read-only view: Run stops it, readView hands it out
				if err := fixturetest.PrestartShared(p.scenario, p.tests...); err != nil {
					return teardown, err
				}
				continue
			}
			r, err := fixturetest.LaunchProc(func(func()) {}, p.scenario, nil)
			if r != nil {
				*p.raw = &running{r}
				kills = append(kills, r.Kill)
			}
			if err != nil {
				return teardown, fmt.Errorf("%s fixture: %v", p.scenario, err)
			}
		}
		return teardown, nil
	}))
}

// prestarts is every fixture TestMain starts, by scenario, for the tests that
// only read it. A scenario starts once, unless a -run skips all its tests.
// raw is set for a fixture whose tests need the whole *running (stderr
// attached, gx calls); the rest are read-only views.
var prestarts = []struct {
	scenario string
	tests    []string
	raw      **running
}{
	{"agents-blocked", []string{
		"TestBlockedScenario_EachKindOfQuestionListsItsCard", "TestBlockedScenario_TheAskingQueueAgentListsATicketAskCard",
		"TestBlockedScenario_BlockedSessionsSettleBlocked", "TestBlockedScenario_RemainingStatesExist", "TestBlockedScenario_ChatsHoldThePillsAndOutput",
	}, &blocked},
	{"workspaces", []string{
		"TestWorkspacesScenario_SeedsADraftWithNoMembership", "TestWorkspacesScenario_SeedsWorkspacesHoldsAgentsAndACardPerSection",
		"TestWorkspacesScenario_ServesClaudeLimitsAndTwoPausedEpicFixAgentsOneWorking", "TestWorkspacesScenario_SeedsFixAgentsAndAnInvestigateAgentInOtherAndUnderEpics",
	}, &workspaces},
	{"project-names", []string{
		"TestProjectNamesScenario_SeedsJudgeRows", "TestProjectNamesScenario_SeedsAgentsAndTheHomeWorkspace",
		"TestProjectNamesScenario_SeedsTheDefaultWorkspaceCards", "TestProjectNamesScenario_SeedsChatsAndDrafts",
	}, &projectNames},
	{"paused", []string{"TestPausedScenario_OneTicketPerRecoveryPath", "TestPausedScenario_EachPauseHasTheRoundOfItsKind"}, nil},
	{"design", []string{"TestDesignScenario_HasATimedDoneTicket", "TestDesignScenario_StampsTheMapsDesignStart"}, nil},
}

// readView is the shared read-only fixture of a nil-raw scenario in prestarts.
func readView(t *testing.T, scenario string) *fixturetest.View {
	t.Helper()
	return fixturetest.SharedView(t, scenario)
}
