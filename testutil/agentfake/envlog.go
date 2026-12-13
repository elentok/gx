package agentfake

import (
	"encoding/json"
	"os"
	"strings"
)

// EnvLogEnv names the file every fake agent launch appends one line to: its
// harness, working directory, argv and whole env. One file serves all agents,
// since a reader does not know the conversation id of a Judge or a
// merge-conflict agent.
const EnvLogEnv = "GX_AGENTFAKE_ENV_LOG"

// EnvLaunch is one agent launch in the env log.
type EnvLaunch struct {
	Harness string            `json:"harness"`
	Cwd     string            `json:"cwd"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

// LogEnvLaunch appends the launch to the env log; it does nothing when
// EnvLogEnv is unset.
func LogEnvLaunch(harness string, args []string) error {
	path := os.Getenv(EnvLogEnv)
	if path == "" {
		return nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	env := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	return appendJSONLine(path, EnvLaunch{Harness: harness, Cwd: cwd, Args: args, Env: env})
}

// ReadEnvLaunches is every launch in the env log at path, in order.
func ReadEnvLaunches(path string) ([]EnvLaunch, error) {
	var out []EnvLaunch
	err := readJSONLines(path, func(raw []byte) error {
		var l EnvLaunch
		if err := json.Unmarshal(raw, &l); err != nil {
			return err
		}
		out = append(out, l)
		return nil
	})
	return out, err
}
