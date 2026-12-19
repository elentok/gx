package marketingflows

import (
	"os"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

const scenario = "marketing"

type marketingView struct {
	running *fixturetest.Running
	client  *apiclient.Client
}

var (
	sharedMarketing marketingView
	startErr        error
)

func TestMain(m *testing.M) {
	os.Exit(fixturetest.Run(m, func() (func(), error) {
		if !fixturetest.RunMatches("TestMarketing", "TestMarketingSidebarWords", "TestMarketingWaitingAndJudging", "TestMarketingRunningTickets", "TestMarketingDesigns", "TestMarketingSeededStamps", "TestMarketingAuditLogSlices", "TestMarketingAuditLogSidebar", "TestMarketingWeeklyGatewaySpend") {
			return nil, nil
		}
		var stop func()
		sharedMarketing.running, startErr = fixturetest.LaunchProc(func(cleanup func()) {
			stop = cleanup
		}, scenario, nil)
		if startErr == nil {
			sharedMarketing.client = apiclient.New(sharedMarketing.running.Socket)
		}
		return stop, nil
	}))
}

func start(t *testing.T) marketingView {
	t.Helper()
	if startErr != nil {
		t.Fatalf("start %s fixture: %v", scenario, startErr)
	}
	if sharedMarketing.running == nil {
		t.Fatalf("the shared %s fixture was not prestarted for %s", scenario, t.Name())
	}
	sharedMarketing.running.AttachStderr(t)
	return sharedMarketing
}
