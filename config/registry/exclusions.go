package registry

import "slices"

const (
	reasonTUIOnly = "TUI only, not shown on the web page"
	reasonInert   = "valid in config.json but read by nothing outside config/, so a web save would change nothing"
	reasonIgnored = "accepted in project.json, ignored"
)

// RetiredKey names a config key gx no longer reads. A file that sets it still
// loads, and the Settings page may remove it but not set it. A retired key is
// not an Exclusion: it outlives its struct field.
type RetiredKey struct {
	Key    KeyPath
	Reason string
}

// RetiredKeys lists every retired key.
func RetiredKeys() []RetiredKey {
	return []RetiredKey{{Key: Key("skills", "pr-text"), Reason: reasonIgnored}}
}

// Retired lists the retired keys r has no entry for. An entry wins over the
// list, so a key keeps working until its entry is removed.
func (r *Registry) Retired() []RetiredKey {
	return slices.DeleteFunc(RetiredKeys(), func(k RetiredKey) bool {
		_, ok := r.Lookup(k.Key)
		return ok
	})
}

// Exclusions lists config keys deliberately left out of the registry.
func Exclusions() []Exclusion {
	out := []Exclusion{
		{Key: Key("$schema"), Project: true, Reason: "not a setting"},
		{Key: Key("agents", "resume-on-start"), Reason: "legacy alias"},
		{Key: Key("notification-kinds-migrated"), Reason: "written by gx, not a setting"},
		{Key: Key("server", "web", "cookie-rotation"),
			Reason: "false turns off web login cookie rotation only; true when absent; set in config.json only, no Settings page entry"},
		{Key: Key("notifications"), Project: true,
			Reason: "accepted in project.json, deliberately not editable on the web (secrets); ProjectFile still loads it and the page leaves an existing block untouched"},
	}
	for _, k := range []string{"restore-sessions-on-start", "banners", "sounds", "claude-args", "fix-agent-remote-control", "leader-key", "focus-sidebar-key"} {
		out = append(out, Exclusion{Key: Key("agents", k), Project: true, Reason: reasonIgnored})
	}
	// Only the TUI process reads these; the server hardcodes the skill names,
	// so a web save would show "Saved" and change nothing.
	for _, k := range []string{"implement", "code-review"} {
		out = append(out,
			Exclusion{Key: Key("skills", k), Reason: reasonInert},
			Exclusion{Key: Key("skills", k), Project: true, Reason: reasonInert})
	}
	for _, k := range []KeyPath{
		Key("execution-queue", "retry-storm-launches"), Key("execution-queue", "spin-cycles"),
		Key("execution-queue", "spin-window"), Key("budget", "notification-thresholds"),
		Key("evolve.deep-read-cap"),
	} {
		out = append(out, Exclusion{Key: k, Reason: reasonInert})
	}
	for _, c := range []struct{ key, colour string }{{"cost-orange-limit", "orange"}, {"cost-red-limit", "red"}} {
		out = append(out, Exclusion{
			Key:    Key("budget", c.key),
			Reason: "colour limits for the header cost, set in the file only; no Settings page entry",
			Schema: &SchemaHint{
				Description: "The header cost turns " + c.colour + " above this amount in dollars. " +
					"If the orange limit is at or above the red limit, gx uses both defaults.",
				JSONType: "number",
			},
		})
	}
	for _, k := range []KeyPath{
		Key("use-nerdfont-icons"), Key("image-diffs"), Key("stage-diff-context-lines"),
		Key("input-modal-bottom"), Key("name-aliases"),
		Key("log"), Key("log", "important-refs"), Key("log", "hide-refs"),
		Key("agents", "leader-key"), Key("agents", "focus-sidebar-key"),
	} {
		out = append(out, Exclusion{Key: k, Reason: reasonTUIOnly})
	}
	return out
}
