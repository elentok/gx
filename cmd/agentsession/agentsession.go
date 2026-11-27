// Package agentsession finds which coding-agent session a gx command runs in.
// `gx agent` and `gx tickets` share it.
package agentsession

import (
	"context"
	"fmt"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/wire"
)

const (
	Claude = "claude"
	Codex  = "codex"

	claudeEnvVar = "CLAUDE_CODE_SESSION_ID"
	codexEnvVar  = "CODEX_THREAD_ID"
)

// Detect's refusals; callers add the flag that overrides detection.
var (
	ErrNone      = fmt.Errorf("no agent session detected: set %s or %s", claudeEnvVar, codexEnvVar)
	ErrAmbiguous = fmt.Errorf("ambiguous agent session: both %s and %s are set", claudeEnvVar, codexEnvVar)
)

// Session is one agent's session id.
type Session struct {
	Agent string
	ID    string
}

// Source is what detection reads.
type Source struct {
	Getenv func(string) string
	// ReadSessionHarness reads a gx session's harness name; nil leaves two set
	// variables ambiguous.
	ReadSessionHarness func(gxSessionID string) (string, error)
}

// EnvVar is the variable that holds agent's session id.
func EnvVar(agent string) string {
	if agent == Codex {
		return codexEnvVar
	}
	return claudeEnvVar
}

// Detect returns the one session the env names. When both agents' variables are
// set, the harness of the surrounding gx session decides. It returns ErrNone or
// ErrAmbiguous when there is no single answer.
func Detect(src Source) (Session, error) {
	var found []Session
	for _, agent := range []string{Claude, Codex} {
		if id := src.Getenv(EnvVar(agent)); id != "" {
			found = append(found, Session{agent, id})
		}
	}
	switch len(found) {
	case 0:
		return Session{}, ErrNone
	case 1:
		return found[0], nil
	}

	gxSession := src.Getenv(holder.AgentSessionEnv)
	if gxSession == "" || src.ReadSessionHarness == nil {
		return Session{}, ErrAmbiguous
	}
	name, err := src.ReadSessionHarness(gxSession)
	if err != nil {
		return Session{}, err
	}
	// Both are set here, in the order the agents were scanned.
	if name == string(harness.Codex) {
		return found[1], nil
	}
	return found[0], nil
}

// ServerHarness reads a gx session's harness name from the server.
func ServerHarness(dirs config.Dirs, gxSessionID string) (string, error) {
	s, err := ServerSession(dirs, gxSessionID)
	if err != nil {
		return "", err
	}
	return s.Harness, nil
}

// ServerSession reads a gx session live from the server; one the server does
// not list is an error.
func ServerSession(dirs config.Dirs, gxSessionID string) (wire.SessionInfo, error) {
	cl, err := cmdbase.ServerClient(dirs)
	if err != nil {
		return wire.SessionInfo{}, err
	}
	sessions, err := cl.Sessions.List(context.Background())
	if err != nil {
		return wire.SessionInfo{}, fmt.Errorf("reading gx session %s: %w", gxSessionID, err)
	}
	for _, s := range sessions {
		if s.ID == gxSessionID {
			return s, nil
		}
	}
	return wire.SessionInfo{}, fmt.Errorf("gx session %s not found on the server", gxSessionID)
}
