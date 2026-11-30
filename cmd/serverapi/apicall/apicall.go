// Package apicall holds the server call helpers that cmd/serverapi and its verb
// sub-packages share.
package apicall

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire"
)

// notRunningMessage is the refusal every write gets when no server answers.
const notRunningMessage = "no server is running; start it with `gx server start`"

// RunTargets dials, makes a many-target write and prints it (see cmdbase.RunTargets).
func RunTargets(c *cobra.Command, d cmdbase.Env, jsonOut bool, targets []string,
	call func(context.Context, *apiclient.Client) (wire.TargetsResult, error),
	one func(io.Writer, wire.TargetResult) error,
) error {
	cl, err := d.Dial()()
	if err != nil {
		return err
	}
	return cmdbase.RunTargets(c.Context(), c.OutOrStdout(), jsonOut, targets, notRunningMessage,
		func(ctx context.Context) (wire.TargetsResult, error) { return call(ctx, cl) },
		func(err error) error { return fmt.Errorf("server write failed: %w", err) },
		one)
}

// Refusable is a web payload that can carry a refusal, so one runner serves every web command.
type Refusable[T any] interface {
	Refusal() (refused bool, reason, message string)
	Refuse(reason, message string) T
}

// WebClient dials the server and returns the command's context.
func WebClient(d cmdbase.Env, c *cobra.Command) (*apiclient.Client, context.Context, error) {
	cl, err := d.Dial()()
	if err != nil {
		return nil, nil, err
	}
	ctx := c.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	return cl, ctx, nil
}

// RunWebCall runs one web socket call and prints its result. A server that is
// not running comes back as a refusal, like the other socket reads; failure
// prefixes any other error.
func RunWebCall[T Refusable[T]](ctx context.Context, call func(context.Context) (T, error), failure string, jsonOut bool, w io.Writer, print func(T) error) error {
	res, err := call(ctx)
	switch {
	case apiclient.IsNotRunning(err):
		res = res.Refuse(wire.ReasonServerNotRunning, notRunningMessage)
	case err != nil:
		return fmt.Errorf("%s: %w", failure, err)
	}
	if jsonOut {
		if err := cmdbase.EncodeProvenance(w, res, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd)); err != nil {
			return err
		}
	}
	if refused, reason, message := res.Refusal(); refused {
		return fmt.Errorf("refused (%s): %s", reason, message)
	}
	if jsonOut {
		return nil
	}
	return print(res)
}
