package serverctl

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/elentok/gx/config"
)

// ServerEnvFileVar names a file holding the exact environment a detached
// server starts under, as a JSON list of KEY=value strings. gxfixture sets it
// so `gx server restart` keeps the fixture server's env. It is honored in every
// build: a bare `gx` run from the printed fixture env is the release binary.
const ServerEnvFileVar = "GX_SERVER_ENV_FILE"

// serverSpawnEnv is the env a detached server gets: the caller's, or the
// ServerEnvFileVar file's when set. An unreadable file is an error, never a
// fallback to the caller's env.
func serverSpawnEnv(dirs config.Dirs) ([]string, error) {
	path := dirs.Getenv(ServerEnvFileVar)
	if path == "" {
		return dirs.Environ(), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s=%s: %w", ServerEnvFileVar, path, err)
	}
	var env []string
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("%s=%s: not a JSON list of KEY=value strings: %w", ServerEnvFileVar, path, err)
	}
	return env, nil
}
