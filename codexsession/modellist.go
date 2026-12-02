package codexsession

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

type listedModel struct {
	Slug              string `json:"slug"`
	MultiAgentVersion string `json:"multi_agent_version"`
}

// MultiAgentV1 reports whether the model list of the Codex home marks model as
// a v1 multi-agent model. Codex rewrites the list, so it is read on each call.
// A list that cannot be read marks nothing: gx must not block a start on a file
// Codex owns.
func MultiAgentV1(home, model string) bool {
	data, err := os.ReadFile(filepath.Join(home, "models_cache.json"))
	if model == "" || err != nil {
		return false
	}
	var list struct {
		Models []listedModel `json:"models"`
	}
	if json.Unmarshal(data, &list) != nil {
		return false
	}
	return slices.Contains(list.Models, listedModel{Slug: model, MultiAgentVersion: "v1"})
}
