package limits

import (
	"context"
	"fmt"
	"io"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire"
)

// runServerWrite runs one server write: with --json the result or refusal is
// the output; otherwise a refusal is an error and print shows the result.
// refusal points at T's refusal fields, which no interface can reach.
func runServerWrite[T any](
	ctx context.Context,
	dial func() (*apiclient.Client, error),
	w io.Writer,
	jsonOut bool,
	write func(context.Context, *apiclient.Client) (T, error),
	refusal func(*T) (refused *bool, reason, message *string),
	print func(io.Writer, T) error,
) error {
	if ctx == nil {
		ctx = context.Background()
	}
	cl, err := dial()
	if err != nil {
		return err
	}
	res, err := write(ctx, cl)
	switch {
	case apiclient.IsNotRunning(err):
		var down T
		refused, reason, message := refusal(&down)
		*refused, *reason, *message = true, wire.ReasonServerNotRunning, "no server is running; start it with `gx server start`"
		res = down
	case err != nil:
		return fmt.Errorf("server write failed: %w", err)
	}
	refused, reason, message := refusal(&res)
	if jsonOut {
		return cmdbase.EncodeProvenanceRefusal(w, res, *refused)
	}
	if *refused {
		return fmt.Errorf("refused (%s): %s", *reason, *message)
	}
	return print(w, res)
}
