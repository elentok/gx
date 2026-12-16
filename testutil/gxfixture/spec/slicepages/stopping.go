package slicepages

import (
	"fmt"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

const stoppingWait = 30 * time.Second

// stopping is the list scenario with Slice3 and then Slice2 removed from the
// queue while tickets 04 and 05 of Slice2 run: Slice2 is a stopping epic.
// Slice3 goes first, since removing the running Slice is the case under test.
func stopping() spec.Scenario {
	sc := list()
	sc.PostStart = func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
		for _, id := range []string{"04", "05"} {
			if err := waitQueueSession(env, project+":"+Slice2+"/"+id); err != nil {
				return nil, err
			}
		}
		for _, slice := range []string{Slice3, Slice2} {
			if out, err := env.Gx(env.Repo, "server", "queue", "remove", project+":"+slice); err != nil {
				return nil, fmt.Errorf("queue remove %s: %w\n%s", slice, err, out)
			}
		}
		return nil, nil
	}
	return sc
}

// waitQueueSession polls until the queue has a session for the ticket address.
func waitQueueSession(env output.PostStartEnv, addr string) error {
	for deadline := time.Now().Add(stoppingWait); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		list, err := env.Sessions()
		if err != nil {
			return err
		}
		for _, si := range list {
			if si.Queue && si.Ticket == addr {
				return nil
			}
		}
	}
	return fmt.Errorf("no queue session for %s", addr)
}
