package limits

import (
	"context"
	"fmt"
	"io"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire"
)

// serverWriteResult is a server write result that carries its own refusal.
type serverWriteResult[R any] interface {
	Refusal() (refused bool, reason, message string)
	WithRefusal(reason, message string) R
}

// runServerWrite runs one server write: with --json the result or refusal is
// the output; otherwise a refusal is an error and print shows the result.
func runServerWrite[T serverWriteResult[T]](
	ctx context.Context,
	dial func() (*apiclient.Client, error),
	w io.Writer,
	jsonOut bool,
	write func(context.Context, *apiclient.Client) (T, error),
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
		res = down.WithRefusal(wire.ReasonServerNotRunning, "no server is running; start it with `gx server start`")
	case err != nil:
		return fmt.Errorf("server write failed: %w", err)
	}
	refused, reason, message := res.Refusal()
	if jsonOut {
		return cmdbase.EncodeProvenanceRefusal(w, res, refused)
	}
	if refused {
		return fmt.Errorf("refused (%s): %s", reason, message)
	}
	return print(w, res)
}
