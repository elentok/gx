package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/config/agentenv"
	"github.com/elentok/gx/config/keyedit"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/notifykind"
)

// NotificationKindsMarkerKey is the top-level key that says the one-time kind
// list migration ran, or that the file was made by a gx that needs none.
const NotificationKindsMarkerKey = "notification-kinds-migrated"

// upgradeKinds is what each channel sent before kind lists existed. Telegram
// and Slack sent everything but the (new) Long ticket.
func upgradeKinds() []struct {
	channel string
	kinds   []string
} {
	var all []string
	for _, id := range notifykind.IDs() {
		if id != notifykind.LongTicket {
			all = append(all, id)
		}
	}
	return []struct {
		channel string
		kinds   []string
	}{
		{"push", []string{notifykind.SessionAlert, notifykind.DesignQuestion, notifykind.PausedTicket}},
		{"desktop", []string{notifykind.SessionAlert, notifykind.DesignQuestion}},
		{"web-toast", []string{}},
		{"telegram", all},
		{"slack", slices.Clone(all)},
	}
}

// MigrateNotificationKinds upgrades config file bytes that have no marker:
// it writes each channel's kind list that is not set yet, then the marker.
// It returns the bytes unchanged when no migration applies (marked, not a JSON
// object) and reports changed=false then.
func MigrateNotificationKinds(data []byte) (out []byte, changed bool) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil || top == nil {
		return data, false
	}
	if _, ok := top[NotificationKindsMarkerKey]; ok {
		return data, false
	}
	var channels map[string]map[string]json.RawMessage
	if raw, ok := top["notification-channels"]; ok {
		// A block of another shape is reported by parse; leave the file alone.
		if err := json.Unmarshal(raw, &channels); err != nil {
			return data, false
		}
	}
	out = data
	for _, u := range upgradeKinds() {
		if _, set := channels[u.channel]["kinds"]; set {
			continue
		}
		var err error
		if out, err = keyedit.Set(out, []string{"notification-channels", u.channel, "kinds"}, u.kinds); err != nil {
			return data, false
		}
	}
	out, err := keyedit.Set(out, []string{NotificationKindsMarkerKey}, true)
	if err != nil {
		return data, false
	}
	return out, true
}

// MigrateTabEnv moves server.tab-env into agents.env. Entries that agentenv
// refuses are returned as skipped. Existing agents.env entries stay in front
// and win over an old entry of the same name; for a name repeated in the old
// list the last entry wins. Data that is not a JSON object, or a tab-env or
// agents.env of another shape, is returned unchanged with changed=false.
func MigrateTabEnv(data []byte) (out []byte, skipped []agentenv.Skipped, changed bool) {
	var top struct {
		Server map[string]json.RawMessage `json:"server"`
		Agents map[string]json.RawMessage `json:"agents"`
	}
	if json.Unmarshal(data, &top) != nil {
		return data, nil, false
	}
	rawOld, ok := top.Server["tab-env"]
	if !ok {
		return data, nil, false
	}
	var old, existing []string
	if json.Unmarshal(rawOld, &old) != nil || old == nil {
		return data, nil, false
	}
	rawEnv, hadEnv := top.Agents["env"]
	if hadEnv && json.Unmarshal(rawEnv, &existing) != nil {
		return data, nil, false
	}
	taken := map[string]bool{}
	for _, e := range existing {
		name, _, _ := strings.Cut(e, "=")
		taken[name] = true
	}
	last := map[string]int{}
	for i, e := range old {
		name, _, err := agentenv.Parse(e)
		if err != nil {
			skipped = append(skipped, agentenv.Skipped{Entry: e, Reason: err.Error()})
			continue
		}
		last[name] = i
	}
	merged := slices.Clone(existing)
	for i, e := range old {
		if name, _, err := agentenv.Parse(e); err == nil && last[name] == i && !taken[name] {
			merged = append(merged, e)
		}
	}
	out, err := keyedit.Remove(data, []string{"server", "tab-env"})
	if err != nil {
		return data, nil, false
	}
	if len(merged) > 0 {
		if out, err = keyedit.Set(out, []string{"agents", "env"}, merged); err != nil {
			return data, nil, false
		}
	}
	return out, skipped, true
}

// ReadMigrated reads the config file at path and migrates it in place when it
// is an upgrade. A missing file is a new install: nothing is written and the
// read error is returned as is. A failed write is not fatal: the upgraded
// bytes are returned anyway, and the next load tries again. A checkout build
// never writes (see checkoutBuild). Only the notification kinds result is
// written: the server.tab-env move is applied to the returned bytes only, and
// the server writes it (ReadMigratedForServer).
func ReadMigrated(path string) ([]byte, error) {
	out, _, err := readMigrated(path, false)
	return out, err
}

// ReadMigratedForServer is ReadMigrated for the server process: it writes both
// migrations and returns the skipped server.tab-env entries for its log. A
// failed write is not fatal. A checkout build never writes.
func ReadMigratedForServer(path string) ([]byte, []agentenv.Skipped, error) {
	return readMigrated(path, true)
}

// readMigrated returns the migrated bytes. writeTabEnv says whether the
// server.tab-env move is written too, or only applied to the returned bytes.
func readMigrated(path string, writeTabEnv bool) ([]byte, []agentenv.Skipped, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	out, changed := MigrateNotificationKinds(data)
	if !changed {
		out = data
	}
	toWrite := out
	out, skipped, _ := MigrateTabEnv(out)
	if writeTabEnv {
		toWrite = out
	}
	if !bytes.Equal(toWrite, data) && checkoutBuild == "" {
		writeThroughSymlink(path, toWrite)
	}
	return out, skipped, nil
}

// writeThroughSymlink writes to the symlink's target, so the link survives.
// A failed write is not fatal: the next load tries again.
func writeThroughSymlink(path string, data []byte) {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	_ = fsutil.WriteFileAtomic(target, data)
}
