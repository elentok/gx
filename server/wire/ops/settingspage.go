package ops

import "encoding/json"

// SettingsReadRequest asks for the settings of one target. Project is empty
// for the global config file.
type SettingsReadRequest struct {
	Project string `json:"project,omitempty"`
}

// SettingsReadResponse is the registry entries that apply to a target, with
// their current values.
type SettingsReadResponse struct {
	// Project is nil for a global read.
	Project *SettingsProject `json:"project,omitempty"`
	Entries []SettingsEntry  `json:"entries"`
	// PendingRestart lists the startup-only keys changed since the server started.
	PendingRestart []string `json:"pending_restart,omitempty"`
	// Categories is the page tree for the target: categories, sections and
	// groups in page order. One holding no entry of the read is absent.
	Categories []SettingsCategory `json:"categories"`
	// Redirects maps a retired section slug to the slug that now holds its keys.
	Redirects map[string]string `json:"redirects"`
	// NotificationKinds is the notification catalog in row order. The page
	// reads it here, never from a copy in TypeScript. Only the global read
	// carries it (and NotificationChannels): a project may not set the lists.
	NotificationKinds []NotificationKind `json:"notification_kinds"`
	// NotificationChannels are the five channels in display order.
	NotificationChannels []NotificationChannel `json:"notification_channels"`
}

// NotificationChannel is one channel with the config keys of its switch and
// kind list.
type NotificationChannel struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	SwitchKey string `json:"switch_key"`
	ListKey   string `json:"list_key"`
	// Section is the settings section page of the channel's own options.
	// Empty for a channel with none (Web toast).
	Section string `json:"section"`
}

// NotificationKind is one row of the notification catalog.
type NotificationKind struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Hint    string `json:"hint"`
	Default bool   `json:"default"`
}

// SettingsCategory is one category of the page tree and its sections.
type SettingsCategory struct {
	Name     string            `json:"name"`
	Sections []SettingsSection `json:"sections"`
}

// SettingsSection is one section of the page tree and its groups.
type SettingsSection struct {
	Name   string          `json:"name"`
	Slug   string          `json:"slug"`
	Groups []SettingsGroup `json:"groups"`
}

// SettingsGroup is one group of a section. A Table group renders its entries
// as a grid of tier rows and column columns.
type SettingsGroup struct {
	Name  string `json:"name"`
	Table bool   `json:"table,omitempty"`
}

// SettingsProject is a project's identity and the facts the page shows
// beside its settings.
type SettingsProject struct {
	Name string `json:"name"`
	Repo string `json:"repo,omitempty"`
	VCS  string `json:"vcs,omitempty"`
	// RepoChecksFile is the repo file whose checks are in force, which win over
	// the project's checks; empty when the repo holds none.
	RepoChecksFile string `json:"repo_checks_file,omitempty"`
	// RetiredKeys are the keys the project's file holds that gx no longer reads.
	RetiredKeys []string `json:"retired_keys,omitempty"`
}

// SettingsEntry is one setting: what it is and what the target's file holds.
type SettingsEntry struct {
	// Key is the display key path; Path is its segments.
	Key      string   `json:"key"`
	Path     []string `json:"path"`
	Type     string   `json:"type"`
	Section  string   `json:"section"`
	Category string   `json:"category"`
	Group    string   `json:"group"`
	// Tier and Column place a key of a table group (Models) in its table.
	Tier        string   `json:"tier,omitempty"`
	Column      string   `json:"column,omitempty"`
	Description string   `json:"description"`
	Enum        []string `json:"enum,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	Integer     bool     `json:"integer,omitempty"`
	Restart     bool     `json:"restart,omitempty"`
	Risky       bool     `json:"risky,omitempty"`
	ConfirmText string   `json:"confirm_text,omitempty"`
	ReadOnly    bool     `json:"read_only,omitempty"`
	// Identity marks an entry that names the project (name, repo, vcs).
	Identity bool `json:"identity,omitempty"`
	// Label replaces the name derived from the key path.
	Label string `json:"label,omitempty"`
	// RiskyOffOnly: only turning the value off (or resetting it) asks to confirm.
	RiskyOffOnly bool `json:"risky_off_only,omitempty"`
	// Override is how a project row relates to its global key: "cap",
	// "follows-global", or absent for a value that replaces the global one.
	Override string `json:"override,omitempty"`
	// Notice is a warning the page shows under the row, such as a removed value
	// that is read as another.
	Notice string `json:"notice,omitempty"`
	// Set: the target's file holds the key. Absent means the default (or the
	// global value, in a project) applies.
	Set bool `json:"set"`
	// Value is the file's value; never sent for a secret.
	Value json.RawMessage `json:"value,omitempty"`
	// Default is the built-in default, when the key has one.
	Default json.RawMessage `json:"default,omitempty"`
	// GlobalKey and GlobalValue are, in a project read, the global key the
	// entry overrides or caps and that key's current effective value.
	GlobalKey   string          `json:"global_key,omitempty"`
	GlobalValue json.RawMessage `json:"global_value,omitempty"`
	// SkipReasons (env-list only): one reason per item of Value, by index,
	// empty for an item a launch applies. Absent when no item is skipped.
	SkipReasons []string `json:"skip_reasons,omitempty"`
	// GlobalSkipReasons is SkipReasons for GlobalValue, in a project read.
	GlobalSkipReasons []string `json:"global_skip_reasons,omitempty"`
}

// SettingChange sets Key to Value, or removes Key when Remove is set. Key is
// the display key path (SettingsEntry.Key).
type SettingChange struct {
	Key    string          `json:"key"`
	Value  json.RawMessage `json:"value,omitempty"`
	Remove bool            `json:"remove,omitempty"`
}

// SettingsWriteRequest applies Changes together or not at all. Project is
// empty for the global config file.
type SettingsWriteRequest struct {
	Project string          `json:"project,omitempty"`
	Changes []SettingChange `json:"changes"`
}

// SettingsWriteResult says what a write did. A refusal is a result: it names
// the failing keys, and nothing was written.
type SettingsWriteResult struct {
	Refused bool     `json:"refused,omitempty"`
	Keys    []string `json:"keys,omitempty"`
	Reason  string   `json:"reason,omitempty"`
	// Values holds each changed key's saved value; null for a removed key.
	Values map[string]json.RawMessage `json:"values,omitempty"`
	// RestartNeeded lists the startup-only keys that wait for a restart.
	RestartNeeded []string `json:"restart_needed,omitempty"`
	// Notices are messages to show after the save, such as the harness switch.
	Notices []string `json:"notices,omitempty"`
}
