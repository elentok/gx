package fixturectl

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/gxfixture/output"
)

const restartTimeout = 60 * time.Second

func parseRestart(value string) (func(output.Output) error, error) {
	if value != "" {
		return nil, fmt.Errorf("takes no value, got %q", value)
	}
	return restartServer, nil
}

// restartServer restarts the fixture's server as the web does, and returns once
// a new process answers. It talks to the fixture's socket only, so it cannot
// reach another server, unlike `gx server restart`.
func restartServer(info output.Output) error {
	ctx, cancel := context.WithTimeout(context.Background(), restartTimeout)
	defer cancel()
	c := apiclient.New(info.Socket)
	old, err := c.Handshake(ctx)
	if err != nil {
		return err
	}
	check, err := c.Admin.RestartCheck(ctx)
	if err != nil {
		return fmt.Errorf("restart check: %w", err)
	}
	res, err := c.Admin.Restart(ctx, ops.NewRestartRequest(check))
	if err != nil {
		return fmt.Errorf("restart: %w", err)
	}
	if res.Refused || !res.Started {
		return fmt.Errorf("restart refused (%s): %s", res.Reason, res.Message)
	}
	for {
		// The socket is down between the two servers, so an error is not final.
		h, err := c.Handshake(ctx)
		if err == nil && h.Pid != old.Pid {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.Join(fmt.Errorf("no new server after %s (restart log: %s)", restartTimeout, res.RestartLog), err)
		case <-time.After(100 * time.Millisecond):
		}
	}
}
