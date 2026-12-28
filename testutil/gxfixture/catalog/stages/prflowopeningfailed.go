package stages

import (
	"context"
	"fmt"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func init() {
	// pr-flow-opening-failed: as pr-flow-opening, but origin refuses the push.
	// A page's Stop opening PR is held, so Stopping… can be seen.
	sc := WithPRDesign(spec.PRFlowAwaiting())
	sc.FakeGH.RefusePushes = []string{spec.PRFlowEpic}
	sc.Env = append(sc.Env, "GX_HOLD_STOP_OPENING=2m")
	Scenarios["pr-flow-opening-failed"] = withPostStart(sc, failPROpen)
}

// failPROpen finishes the PR text and runs Create PR, so the refused push shows
// once the fixture is ready, not only after the watcher's next poll.
func failPROpen(env output.PostStartEnv, sc spec.Scenario) error {
	if err := finishPRText(env, sc); err != nil {
		return err
	}
	// The verb fails on the refusal it is run for, so the server's detail decides.
	out, verbErr := env.Gx(env.Repo, "server", "epics", "create-pr", stageAddr(sc))
	// The reason is stored at once, but the notice waits for the server's index
	// to see the PR text ticket.
	reads := apiclient.New(server.SocketPath(env.StateDir)).Reads
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		d, err := reads.EpicDetail(context.Background(), stageAddr(sc))
		if err == nil && d.PRNotice != "" {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("no failed-open notice: state %q, %w, create-pr %w\n%s", d.State, err, verbErr, out)
		}
	}
}
