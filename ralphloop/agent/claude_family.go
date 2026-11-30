package agent

import "strings"

// ClaudeFamilies are the aliases Claude accepts for a model: an alias
// ("sonnet") and a full id ("claude-sonnet-5-5") share one.
var ClaudeFamilies = []string{"opus", "sonnet", "haiku", "fable"}

// ClaudeAlias returns the family alias of a full Claude model id, because
// Claude's subagent tool accepts nothing else. Any other name is returned as is.
func ClaudeAlias(model string) string {
	for _, f := range ClaudeFamilies {
		if strings.HasPrefix(model, "claude-"+f+"-") {
			return f
		}
	}
	return model
}
