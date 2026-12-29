package config

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/config/registry"
)

// projectKeys is the whitelist of project.json keys, derived from the registry's
// project paths, the exclusions still accepted in project.json and the retired
// keys. A nested
// map whitelists the sub-keys of an object key; nil means the key is a leaf or
// free-form below.
var projectKeys = deriveProjectKeys(registry.Default())

func deriveProjectKeys(r *registry.Registry) map[string]map[string]bool {
	keys := map[string]map[string]bool{}
	add := func(p registry.KeyPath) {
		top := p[0]
		if len(p) == 1 {
			keys[top] = nil
			return
		}
		if sub, seen := keys[top]; seen && sub == nil {
			return
		}
		if keys[top] == nil {
			keys[top] = map[string]bool{}
		}
		keys[top][p[1]] = true
	}
	for _, e := range r.ForProject() {
		add(e.ProjectPath())
	}
	for _, x := range registry.Exclusions() {
		if x.Project {
			add(x.Key)
		}
	}
	for _, k := range registry.RetiredKeys() {
		add(k.Key)
	}
	return keys
}

// checkProjectKeys rejects any key outside the whitelist, naming it. Global-only
// keys are errors too: silently ignoring one would hide a misplaced setting.
func checkProjectKeys(data []byte) error {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil // the typed parse reports malformed JSON
	}
	var bad []string
	for key, raw := range top {
		sub, ok := projectKeys[key]
		if !ok {
			bad = append(bad, key)
			continue
		}
		if sub == nil {
			continue
		}
		var nested map[string]json.RawMessage
		if json.Unmarshal(raw, &nested) != nil {
			continue
		}
		for k := range nested {
			if !sub[k] {
				bad = append(bad, key+"."+k)
			}
		}
	}
	if len(bad) == 0 {
		return nil
	}
	slices.Sort(bad)
	return fmt.Errorf("key not allowed in project.json: %s", strings.Join(bad, ", "))
}

// WithProject returns c with the project's overrides layered on top. c is a
// value, so the global config is untouched. An empty string or nil slice in an
// override means "not set" and keeps the global value.
func (c Config) WithProject(pf ProjectFile) Config {
	if pf.ExecutionQueue != nil && pf.ExecutionQueue.MaxAgentsPerEpic != nil {
		c.ExecutionQueue.MaxConcurrentTicketsPerEpic = clampExecutionQueueLimit(*pf.ExecutionQueue.MaxAgentsPerEpic)
	}
	if pf.ExecutionQueue != nil && pf.ExecutionQueue.MaxOneOffAgents != nil {
		c.ExecutionQueue.MaxOneOffAgents = clampExecutionQueueLimit(*pf.ExecutionQueue.MaxOneOffAgents)
	}
	if b := pf.FixBatch; b != nil {
		c.FixBatch = c.FixBatch.overlay(b.MaxFollowUps, b.MaxWorkTokens, b.MaxEpicTickets)
	}
	if d := pf.DiskSpace; d != nil && d.CleanupCommand != nil {
		// An empty list is "off for this project", unlike the nil-means-unset
		// rule below.
		c.DiskSpace.CleanupCommand = slices.Clone(*d.CleanupCommand)
	}
	if a := pf.Agents; a != nil {
		c.Agents.WritableDirectories = append(slices.Clone(c.Agents.WritableDirectories), a.WritableDirectories...)
		c.Agents.ProjectEnv = slices.Clone(a.Env)
		if a.CodexPassEnv != nil {
			c.Agents.CodexPassEnv = a.CodexPassEnv
		}
		c.Agents.Claude = overlayAgent(c.Agents.Claude, a.Claude)
		c.Agents.Codex = overlayAgent(c.Agents.Codex, a.Codex)
		c.Agents.DefaultHarness = firstNonEmpty(a.DefaultHarness, c.Agents.DefaultHarness)
	}
	if s := pf.Skills; s != nil {
		c.Skills.Implement = firstNonEmpty(s.Implement, c.Skills.Implement)
		if s.CodeReview != nil {
			c.Skills.CodeReview = s.CodeReview
		}
		if s.CIFix != nil {
			c.Skills.CIFix = s.CIFix
		}
	}
	// A present key wins even when empty, unlike the strings above.
	if n := pf.PromptNotes; n != nil && n.PRText != nil {
		c.PromptNotes.PRText = *n.PRText
	}
	if n := pf.Notifications; n != nil {
		// Replaces the whole block: a destination is transport + target, so
		// merging per transport would mix one project's token with another's chat.
		c.Notifications = *n
	}
	return c
}

func overlayAgent(base, over AgentConfig) AgentConfig {
	base.Model = firstNonEmpty(over.Model, base.Model)
	base.Effort = firstNonEmpty(over.Effort, base.Effort)
	base.Light = overlayTier(base.Light, over.Light)
	base.Strongest = overlayTier(base.Strongest, over.Strongest)
	base.Judge = overlayTier(base.Judge, over.Judge)
	return base
}

func overlayTier(base, over TierConfig) TierConfig {
	base.Model = firstNonEmpty(over.Model, base.Model)
	base.Effort = firstNonEmpty(over.Effort, base.Effort)
	return base
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
