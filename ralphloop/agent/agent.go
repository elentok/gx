// Package agent holds the identity of the coding agent behind an iteration,
// its model tiers and its launch arguments. It is a leaf: it imports no other
// ralphloop package.
package agent

import (
	"fmt"
	"slices"
)

// DefaultSmartZone is the context-token ceiling used when none is configured.
// It backstops the gx-implement skill's own proactive fork at ForkPoint, so a
// session that misses it still gets paused before it runs away.
const DefaultSmartZone = SmartZoneCeiling

// SmartZoneCeiling is the one context-token ceiling for every model; `gx agent
// context-window --fits` shares it so chaining decisions match the pause point.
const SmartZoneCeiling = 130_000

// The limits below the ceiling: where gx interrupts an implement or a verify
// session, and where an implement session should fork.
const (
	ImplementInterrupt = SmartZoneCeiling - 10_000
	VerifyInterrupt    = SmartZoneCeiling - 20_000
	ForkPoint          = SmartZoneCeiling - 25_000
)

// ContextLevel names a band of the context-token scale.
type ContextLevel string

const (
	LevelGreen  ContextLevel = "green"
	LevelYellow ContextLevel = "yellow"
	LevelOrange ContextLevel = "orange"
	LevelRed    ContextLevel = "red"
)

// The badge levels are fixed: they do not move with the smart zone.
const (
	ContextYellowFrom = 75_000
	ContextOrangeFrom = 100_000
)

// LevelForTokens maps a context-token count to its level; red starts at
// SmartZoneCeiling.
func LevelForTokens(tokens int) ContextLevel {
	switch {
	case tokens < ContextYellowFrom:
		return LevelGreen
	case tokens < ContextOrangeFrom:
		return LevelYellow
	case tokens < SmartZoneCeiling:
		return LevelOrange
	default:
		return LevelRed
	}
}

// DefaultWorkerSkill is the skill each iteration invokes when none is
// configured.
const DefaultWorkerSkill = "gx-implement"

// VerifySkill is the skill launched for type: verify tickets.
const VerifySkill = "gx-verify-epic"

// PRTextSkill is the skill launched for type: pr-text tickets.
const PRTextSkill = "gx-pr-text"

// CIFixSkill is the skill launched for type: ci-fix tickets.
const CIFixSkill = "gx-ci-fix"

// MergeSkill is the skill launched for type: merge tickets. It carries its
// flag: the prompt appends the ticket address (same form as server/recovery).
const MergeSkill = "gx-merge --ticket"

// AgentKind identifies the coding agent that drives an iteration.
type AgentKind string

const (
	AgentClaude AgentKind = "claude"
	AgentCodex  AgentKind = "codex"
)

// AgentFor maps a harness name to its agent kind: "codex" is Codex, anything
// else reads as Claude.
func AgentFor(harnessName string) AgentKind {
	if harnessName == string(AgentCodex) {
		return AgentCodex
	}
	return AgentClaude
}

func (a AgentKind) valid() bool {
	return a == AgentClaude || a == AgentCodex
}

// ValidateAgentKind reports whether agent names a supported iteration agent.
func ValidateAgentKind(agent AgentKind) error {
	if agent == "" {
		return nil
	}
	if !agent.valid() {
		return fmt.Errorf("invalid agent %q: must be claude or codex", agent)
	}
	return nil
}

// JudgeLaunch names what one Judge's launch is bound to. An empty Model or
// Effort passes no flag.
type JudgeLaunch struct {
	Model, Effort string
	// Exe is the gx executable that serves the Judge's tools.
	Exe             string
	Judge, FollowUp string
	Socket          string
	// Checkout and Env are for Codex alone. Env is what the Judge's tools
	// resolve gx's dirs from; nil is this process's own.
	Checkout string
	Env      []string
}

// ShortCacheEnv sets Claude's short prompt cache lifetime for a session and its subagents.
func ShortCacheEnv() []string {
	return []string{
		"CLAUDE_CODE_PROMPT_CACHE_TTL=5m",
		"CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL=5m",
	}
}

// JudgeEnv is what a Claude Judge's launch adds to the environment.
func JudgeEnv() []string {
	// Give the Judge's tools time to start. Its short run uses the short cache lifetime.
	return append([]string{"MCP_TIMEOUT=120000"}, ShortCacheEnv()...)
}

// Tier names one of the three model/effort pairs configured per agent.
type Tier string

const (
	TierLight     Tier = "light"
	TierWorker    Tier = "worker"
	TierStrongest Tier = "strongest"
)

// AllTiers lists every tier, in picker order.
var AllTiers = []Tier{TierLight, TierWorker, TierStrongest}

// Valid reports whether t is one of AllTiers.
func (t Tier) Valid() bool { return slices.Contains(AllTiers, t) }
