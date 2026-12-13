package config

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	defaultClaudeModel  = "sonnet"
	defaultClaudeEffort = "medium"
	defaultCodexModel   = "gpt-6.1-sol"
	defaultCodexEffort  = "medium"

	defaultClaudeLightModel      = "haiku"
	defaultClaudeStrongestModel  = "opus"
	defaultClaudeStrongestEffort = "high"
	defaultCodexLightModel       = "gpt-6-luna"
	defaultCodexLightEffort      = "medium"
	defaultCodexStrongestModel   = "gpt-6-astra"
	defaultCodexStrongestEffort  = "high"
	defaultJudgeEffort           = "medium"
)

// TierConfig is the model and effort of one tier. An empty field means
// "inherit the agent CLI's own setting": gx passes no flag for that knob.
type TierConfig struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

// AgentConfig controls which models and effort levels a coding agent runs
// under. Model and Effort are the worker tier; Light and Strongest are the
// other two. Judge is not a tier a ticket can pick: its empty model means the
// worker model, while its empty effort still means no flag.
type AgentConfig struct {
	Model     string     `json:"model"`
	Effort    string     `json:"effort"`
	Light     TierConfig `json:"light"`
	Strongest TierConfig `json:"strongest"`
	Judge     TierConfig `json:"judge"`
}

// AgentsConfig holds per-agent model/effort settings, keyed by agent name,
// and the settings of interactive (Agents tab) sessions.
type AgentsConfig struct {
	Claude AgentConfig `json:"claude"`
	Codex  AgentConfig `json:"codex"`

	// DefaultHarness is the harness new sessions use: claude or codex. Empty
	// means claude.
	DefaultHarness string `json:"default-harness,omitempty"`

	// LeaderKey lists the keys that start a leader sequence in the Agents tab.
	// The file accepts one key string or a list.
	LeaderKey []string `json:"leader-key"`
	// FocusSidebarKey lists the keys that leave the Agents terminal for the
	// sidebar, read like LeaderKey.
	FocusSidebarKey []string            `json:"focus-sidebar-key"`
	ResumeOnStart   bool                `json:"restore-sessions-on-start"`
	Banners         AgentsBannersConfig `json:"banners"`
	Sounds          AgentsSoundsConfig  `json:"sounds"`
	ClaudeArgs      []string            `json:"claude-args,omitempty"`

	// WritableDirectories extends each agent's writable paths. Project entries
	// are added to the global list, rather than replacing it.
	WritableDirectories []string `json:"writable-directories"`
	// Env is the NAME=value list set on every agent. In a project's file it
	// is the project's own list, which WithProject moves to ProjectEnv: the
	// rules need the two lists apart.
	Env        []string `json:"env,omitempty"`
	ProjectEnv []string `json:"-"`
	// CodexPassEnv makes Codex pass every variable to its shell commands. A
	// pointer, so a project file can say "off" as well as "on"; never nil after
	// DefaultAgentsConfig.
	CodexPassEnv *bool `json:"codex-pass-env,omitempty"`
	// FixAgentRemoteControl starts Claude fix-agent sessions with
	// --remote-control.
	FixAgentRemoteControl bool `json:"fix-agent-remote-control"`
	// CodexAppServerPilot applies to new plain web chats only.
	CodexAppServerPilot bool `json:"-"`
}

// CodexPassEnvOn reads CodexPassEnv, where nil is off.
func (a AgentsConfig) CodexPassEnvOn() bool { return a.CodexPassEnv != nil && *a.CodexPassEnv }

// AgentsBannersConfig switches interactive-session OS banners.
type AgentsBannersConfig struct {
	Enabled bool `json:"enabled"`
}

// AgentsSoundsConfig controls interactive-session sounds. Done and Attention
// are paths relative to the config dir; empty means the built-in sound.
type AgentsSoundsConfig struct {
	Enabled   bool   `json:"enabled"`
	Done      string `json:"done,omitempty"`
	Attention string `json:"attention,omitempty"`
}

// DefaultLeaderKey is the Agents tab leader key when none is configured.
const DefaultLeaderKey = "ctrl+a"

// DefaultFocusSidebarKey is the Agents tab focus-sidebar key when none is
// configured.
const DefaultFocusSidebarKey = "ctrl+q"

// Harness names accepted by agents.default-harness.
const (
	HarnessClaude = "claude"
	HarnessCodex  = "codex"
)

// validateDefaultHarness accepts "" (unset), claude and codex.
func validateDefaultHarness(v string) error {
	switch v {
	case "", HarnessClaude, HarnessCodex:
		return nil
	}
	return fmt.Errorf("agents.default-harness must be %s or %s, got %q", HarnessClaude, HarnessCodex, v)
}

// DefaultAgentsConfig returns the agents defaults.
func DefaultAgentsConfig() AgentsConfig {
	return AgentsConfig{
		DefaultHarness: HarnessClaude,
		Claude: AgentConfig{
			Model: defaultClaudeModel, Effort: defaultClaudeEffort,
			Light:     TierConfig{Model: defaultClaudeLightModel},
			Strongest: TierConfig{Model: defaultClaudeStrongestModel, Effort: defaultClaudeStrongestEffort},
			Judge:     TierConfig{Effort: defaultJudgeEffort},
		},
		Codex: AgentConfig{
			Model: defaultCodexModel, Effort: defaultCodexEffort,
			Light:     TierConfig{Model: defaultCodexLightModel, Effort: defaultCodexLightEffort},
			Strongest: TierConfig{Model: defaultCodexStrongestModel, Effort: defaultCodexStrongestEffort},
			Judge:     TierConfig{Effort: defaultJudgeEffort},
		},
		LeaderKey:       []string{DefaultLeaderKey},
		FocusSidebarKey: []string{DefaultFocusSidebarKey},
		ResumeOnStart:   false,
		Banners:         AgentsBannersConfig{Enabled: true},
		Sounds:          AgentsSoundsConfig{Enabled: true},
		CodexPassEnv:    new(bool),
	}
}

// parseKeys reads a key setting as one key or a list of keys. It returns
// false for anything else, or for a blank key, so the caller keeps the default.
func parseKeys(raw json.RawMessage) ([]string, bool) {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		raw, _ = json.Marshal([]string{one})
	}
	var keys []string
	if json.Unmarshal(raw, &keys) != nil || len(keys) == 0 {
		return nil, false
	}
	for i, k := range keys {
		keys[i] = strings.TrimSpace(k)
		if keys[i] == "" {
			return nil, false
		}
	}
	return keys, true
}
