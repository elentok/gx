package stages

import (
	"path/filepath"
	"strings"

	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func init() {
	// pr-flow-writing: the pr-text ticket is claimed by a fake agent that holds.
	sc := spec.PRFlowAwaiting()
	sc.Hold = true
	Scenarios["pr-flow-writing"] = withPostStart(sc, func(env output.PostStartEnv, sc spec.Scenario) error {
		path, err := startPRText(env, sc)
		if err != nil {
			return err
		}
		if err := queueVerb(env, sc, "add"); err != nil {
			return err
		}
		id, _, _ := strings.Cut(filepath.Base(path), "-")
		return waitClaimed(env, stageAddr(sc)+"/"+id)
	})
}
