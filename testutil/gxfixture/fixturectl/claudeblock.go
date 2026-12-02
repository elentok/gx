package fixturectl

import (
	"context"
	"fmt"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// BlockClaudeLogin changes the fake login and waits for the server at socket to
// show the blocked state, so that work queued afterwards starts no Claude agent.
func BlockClaudeLogin(ctx context.Context, socket string, login output.ClaudeLoginOutput, block spec.ClaudeLoginBlock) error {
	info := output.Output{ClaudeLogin: &login}
	// The advance makes the next periodic check due now.
	for _, a := range append(block.Actions, [2]string{"advance", "5m"}) {
		if err := ApplyClaude(info, a[0], a[1]); err != nil {
			return fmt.Errorf("claude %s %s: %w", a[0], a[1], err)
		}
	}
	cl := apiclient.New(socket)
	var err error
	if !testutil.Poll(20*time.Second, 100*time.Millisecond, func() bool {
		snap, serr := cl.Snapshot(ctx)
		err = serr
		return serr == nil && snap.ClaudeLogin != nil && snap.ClaudeLogin.State == block.State
	}) {
		return fmt.Errorf("the Claude login never showed %s (last snapshot error: %v)", block.State, err)
	}
	return nil
}
