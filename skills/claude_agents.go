package skills

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// claudeAgents is not part of Bundle: every Bundle file goes into both skill
// roots, and an agent definition belongs only in Claude Code's agents root.
//
//go:embed claudeagents
var claudeAgents embed.FS

// ClaudeAgentsDir is the folder under skills/ that holds the agent files. It is
// not a skill.
const ClaudeAgentsDir = "claudeagents"

// ClaudeAgentsID identifies the agent files' manifest, kept apart from the
// bundle's so that a conflict in one never blocks the other.
const ClaudeAgentsID = "gx-claude-agents"

// ClaudeAgentsSource is the manifest's Source for a managed-copy install.
const ClaudeAgentsSource = "gx built-in Claude agents"

// ClaudeAgentsRoot is Claude Code's user agent discovery root under home.
func ClaudeAgentsRoot(home string) string {
	return filepath.Join(home, ".claude", "agents")
}

func claudeAgentNames() ([]string, error) {
	entries, err := fs.ReadDir(claudeAgents, ClaudeAgentsDir)
	if err != nil {
		return nil, fmt.Errorf("read embedded agents: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

// ExtractClaudeAgents is ExtractBundle for the agent files. Their RelPath is
// relative to the agents root.
func ExtractClaudeAgents(dir string) ([]SourceFile, error) {
	names, err := claudeAgentNames()
	if err != nil {
		return nil, err
	}
	sources := make([]SourceFile, 0, len(names))
	for _, name := range names {
		data, err := claudeAgents.ReadFile(path.Join(ClaudeAgentsDir, name))
		if err != nil {
			return nil, fmt.Errorf("read embedded %s: %w", name, err)
		}
		abs := filepath.Join(dir, name)
		if err := os.WriteFile(abs, data, 0644); err != nil {
			return nil, fmt.Errorf("write %s: %w", abs, err)
		}
		sources = append(sources, SourceFile{RelPath: name, AbsPath: abs})
	}
	return sources, nil
}

// DevClaudeAgentFiles is DevSourceFiles for the agent files.
func DevClaudeAgentFiles(root string) ([]SourceFile, error) {
	names, err := claudeAgentNames()
	if err != nil {
		return nil, err
	}
	sources := make([]SourceFile, 0, len(names))
	for _, name := range names {
		abs := filepath.Join(root, "skills", ClaudeAgentsDir, name)
		if _, err := os.Stat(abs); err != nil {
			return nil, fmt.Errorf("%s is missing skills/%s/%s: %w", root, ClaudeAgentsDir, name, err)
		}
		sources = append(sources, SourceFile{RelPath: name, AbsPath: abs})
	}
	return sources, nil
}
