package output

import "github.com/elentok/gx/server/wire"

// PostStartEnv is what a scenario's PostStart hook works with once the server is up.
type PostStartEnv struct {
	Root, Repo, Store string
	// StateDir is the server's state dir. The server loads a project's stored
	// Comments on first use, so a PostStart hook may write them there.
	StateDir string
	// Git runs git in dir; a non-zero exit is an error.
	Git func(dir string, args ...string) error
	// Gx runs the gx binary in dir against the fixture's store and returns its
	// combined output.
	Gx func(dir string, args ...string) ([]byte, error)
	// Sessions lists the server's sessions.
	Sessions func() ([]wire.SessionInfo, error)
}
