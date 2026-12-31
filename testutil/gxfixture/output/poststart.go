package output

import (
	"context"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// PostStartEnv is what a scenario's PostStart hook works with once the server is up.
type PostStartEnv struct {
	Root, Repo, Store string
	// StateDir is the server's state dir. The server loads a project's stored
	// Comments on first use, so a PostStart hook may write them there.
	StateDir string
	// WebURL is the fixture's web address, ending in "/".
	WebURL string
	// Git runs git in dir; a non-zero exit is an error.
	Git func(dir string, args ...string) error
	// Gx runs the gx binary in dir against the fixture's store and returns its
	// combined output.
	Gx func(dir string, args ...string) ([]byte, error)
	// Sessions lists the server's sessions.
	Sessions func() ([]wire.SessionInfo, error)
	// Star stars the chat or epic with this key.
	Star func(key string) error
	// AdviseCleanup records advice on an Unclear cleanup row, as an agent does.
	AdviseCleanup func(ops.CleanupAdviseRequest) (ops.CleanupWriteResult, error)
}

// WithClient sets the hooks that call the server's socket.
func (e PostStartEnv) WithClient(ctx context.Context, cl *apiclient.Client) PostStartEnv {
	e.Sessions = func() ([]wire.SessionInfo, error) { return cl.Sessions.List(ctx) }
	e.AdviseCleanup = func(req ops.CleanupAdviseRequest) (ops.CleanupWriteResult, error) {
		return cl.Reads.AdviseCleanup(ctx, req)
	}
	return e
}
