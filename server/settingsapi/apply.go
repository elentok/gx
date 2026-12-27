// Package settingsapi is the one writer of settings files. Apply is pure: it
// takes bytes and returns bytes, so every caller shares one set of rules.
package settingsapi

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/check"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/config/agentenv"
	"github.com/elentok/gx/config/keyedit"
	"github.com/elentok/gx/config/registry"
	"github.com/elentok/gx/notifykind"
)

// Scope selects the file a change applies to.
type Scope int

const (
	ScopeGlobal Scope = iota
	ScopeProject
)

// Change sets Key to Value, or removes Key. Key is a registry key; in project
// scope the entry's project path is what is written.
type Change struct {
	Key    registry.KeyPath
	Value  json.RawMessage
	Remove bool
}

func parseSize(s string) (int64, error) {
	b, err := config.ParseByteSize(s)
	return int64(b), err
}

// Apply returns the new file bytes, or a *Refusal and no bytes.
func Apply(reg *registry.Registry, scope Scope, doc []byte, changes []Change) ([]byte, error) {
	changes, _ = normaliseChanges(reg, changes)
	for _, c := range changes {
		if err := checkChange(reg, scope, doc, c); err != nil {
			return nil, err
		}
	}
	if len(changes) > 1 {
		for _, c := range changes {
			out, err := edit(reg, scope, doc, []Change{c})
			if err == nil {
				err = validate(scope, out)
			}
			if err != nil {
				return nil, refuse(reasonOf(err), c.Key)
			}
		}
	}
	out, err := edit(reg, scope, doc, changes)
	if err != nil {
		return nil, err
	}
	if err := validate(scope, out); err != nil {
		keys := make([]registry.KeyPath, len(changes))
		for i, c := range changes {
			keys[i] = c.Key
		}
		return nil, refuse(reasonOf(err), keys...)
	}
	return out, nil
}

const agentRunnerKey = "agent-runner"

// normaliseChanges stores a removed agent-runner value (herdr) as auto, and
// turns a write of an empty env list (registry.TypeEnvList) into a removal. It
// returns the warning when it changed a value, and never edits the caller's slice.
func normaliseChanges(reg *registry.Registry, changes []Change) ([]Change, []string) {
	var notices []string
	out := append([]Change(nil), changes...)
	for i, c := range out {
		if c.Remove {
			continue
		}
		if e, ok := reg.Lookup(c.Key); ok && e.Type == registry.TypeEnvList {
			// a pointer tells a JSON null (nil) from an empty array
			var list *[]string
			if json.Unmarshal(c.Value, &list) == nil && list != nil && len(*list) == 0 {
				out[i] = Change{Key: c.Key, Remove: true}
			}
			continue
		}
		if c.Key.String() != agentRunnerKey {
			continue
		}
		v, notice := normaliseRunnerValue(c.Value)
		if notice == "" {
			continue
		}
		out[i].Value = v
		notices = append(notices, notice)
	}
	return out, notices
}

// normaliseRunnerValue maps a stored herdr to auto. The notice is empty when
// raw needed no change.
func normaliseRunnerValue(raw json.RawMessage) (json.RawMessage, string) {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return raw, ""
	}
	n, deprecated := agentrunner.Normalise(s)
	if !deprecated {
		return raw, ""
	}
	v, _ := json.Marshal(n)
	return v, agentrunner.HerdrRemovedWarning
}

func reasonOf(err error) string {
	if r, ok := errors.AsType[*Refusal](err); ok {
		return r.Reason
	}
	return err.Error()
}

func checkChange(reg *registry.Registry, scope Scope, doc []byte, c Change) error {
	e, ok := reg.Lookup(c.Key)
	if !ok {
		if c.Remove && isRetired(reg, c.Key) {
			return nil
		}
		return refuse("Unknown setting.", c.Key)
	}
	if e.ReadOnly {
		return refuse("This setting cannot be changed here.", c.Key)
	}
	if scope == ScopeProject && !e.AppliesToProject() {
		return refuse("This setting cannot be set per project.", c.Key)
	}
	if scope == ScopeGlobal && e.ProjectOnly {
		return refuse("This setting exists only in a project.", c.Key)
	}
	if c.Remove {
		return nil
	}
	if err := registry.CheckValue(e, c.Value, parseSize); err != nil {
		return refuse(err.Error(), c.Key)
	}
	if e.Type == registry.TypeEnvList {
		path := []string(e.Key)
		if scope == ScopeProject {
			path = e.ProjectPath()
		}
		// A missing or unreadable stored value is an empty list.
		var stored, next []string
		if raw, ok := lookup(doc, path); ok {
			_ = json.Unmarshal(raw, &stored)
		}
		_ = json.Unmarshal(c.Value, &next)
		if err := agentenv.CheckWrite(stored, next); err != nil {
			return refuse(err.Error(), c.Key)
		}
	}
	return nil
}

func isRetired(reg *registry.Registry, key registry.KeyPath) bool {
	return slices.ContainsFunc(reg.Retired(), func(k registry.RetiredKey) bool { return k.Key.Equal(key) })
}

func edit(reg *registry.Registry, scope Scope, doc []byte, changes []Change) ([]byte, error) {
	for _, c := range changes {
		e, ok := reg.Lookup(c.Key)
		path := []string(e.Key)
		switch {
		case !ok:
			path = c.Key // a retired key: checkChange lets only its removal through
		case scope == ScopeProject:
			path = e.ProjectPath()
		}
		var err error
		if c.Remove {
			doc, err = keyedit.Remove(doc, path)
		} else {
			var value any = c.Value
			if e.BoolMap {
				previous, _ := lookup(doc, path)
				var checked []string
				if err := json.Unmarshal(c.Value, &checked); err != nil {
					return nil, refuse(err.Error(), c.Key)
				}
				value = notifykind.Saved(checked, previous)
			}
			doc, err = keyedit.Set(doc, path, value)
		}
		if err != nil {
			return nil, refuse(err.Error(), c.Key)
		}
	}
	return doc, nil
}

func validate(scope Scope, doc []byte) error {
	if scope == ScopeGlobal {
		cfg, err := config.Parse(doc)
		if err != nil {
			return err
		}
		return agentrunner.ValidateSetting(cfg.AgentRunner)
	}
	pf, err := config.ParseProjectFile(doc)
	if err != nil {
		return err
	}
	if err := config.ValidateProjectFile(pf); err != nil {
		return err
	}
	if len(pf.Checks) > 0 {
		if _, err := check.ParseConfig(pf.Checks); err != nil {
			return err
		}
	}
	return nil
}
