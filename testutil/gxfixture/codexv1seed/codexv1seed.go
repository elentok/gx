// Package codexv1seed finishes the seeding of the codex-v1 scenario.
package codexv1seed

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/output"
)

// The scenario's maps, by address: one with an exited Design on V1Model, one
// with a live idle Design, and one still to be started.
const (
	ExitedMap = limitseed.Project + ":v1-exited"
	LiveMap   = limitseed.Project + ":v1-live"
	ReadyMap  = limitseed.Project + ":v1-ready"
)

// V1Model is the Codex model the model list marks v1.
const V1Model = "gpt-5.6-codex"

// Seed is the scenario's PostStart hook. It marks V1Model only once the Designs
// are open, because a v1 model refuses a Design's start.
func Seed(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
	sessions, err := env.Sessions()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(sessions, func(s wire.SessionInfo) bool { return s.Ticket == ExitedMap })
	if i < 0 {
		return nil, fmt.Errorf("no session on %s", ExitedMap)
	}
	cl := apiclient.New(server.SocketPath(filepath.Join(env.Root, "state", "gx")))
	res, err := cl.Sessions.Stop(context.Background(), sessions[i].ID)
	if err != nil || res.Refused {
		return nil, fmt.Errorf("stop the Design on %s: %v %s", ExitedMap, err, res.Message)
	}
	home := filepath.Join(env.Root, "home", ".codex")
	if err := os.MkdirAll(home, 0o755); err != nil {
		return nil, err
	}
	list := fmt.Sprintf(`{"models":[{"slug":%q,"multi_agent_version":"v1"}]}`, V1Model)
	return nil, os.WriteFile(filepath.Join(home, "models_cache.json"), []byte(list), 0o644)
}
