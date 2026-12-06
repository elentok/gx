// Package serverenv writes the file a fixture's `gx server start` reads its
// final environment from.
package serverenv

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Var is cmd/serverctl.ServerEnvFileVar.
const Var = "GX_SERVER_ENV_FILE"

// Path is the env file of the fixture rooted at root.
func Path(root string) string { return filepath.Join(root, "server-env.json") }

// Write writes env, the server's final environment, as the JSON
// list of KEY=value strings `gx server start` reads under Var.
func Write(root string, env []string) error {
	data, err := json.Marshal(env)
	if err != nil {
		return err
	}
	return os.WriteFile(Path(root), data, 0o600)
}
