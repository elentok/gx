// Package modelrows builds the model picker's rows from the harnesses' cached
// model lists.
package modelrows

import (
	"cmp"

	"github.com/elentok/gx/commandlist"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/modelrules"
	"github.com/elentok/gx/server/wire"
)

// Response builds the reply from the cache's current list. Refreshing is read
// last, so a read that started a refresh says so.
func Response(cache *commandlist.ModelCache, harnessName, shown, effort string) wire.SessionModelsResponse {
	list, _ := cache.Models(harnessName)
	entries, _ := cache.Entries(harnessName)
	codex := harnessName == string(harness.Codex)

	out := wire.SessionModelsResponse{Models: []wire.SessionModelRow{}, Aliases: []wire.ModelAlias{}}
	seen := map[string]bool{}
	current := ResolvedID(entries, shown)
	for _, m := range list {
		id := cmp.Or(m.ID, m.Value)
		if m.Hidden || m.Value == "default" || seen[id] {
			continue
		}
		seen[id] = true
		out.Models = append(out.Models, modelRow(entries, id, m.Efforts, m.DefaultEffort, effort, codex, id == current))
	}
	if current != "" && !seen[current] {
		efforts, codexDefault := skippedEfforts(list, current)
		out.Models = append(out.Models, modelRow(entries, current, efforts, codexDefault, effort, codex, true))
	}

	if claude, ok := cache.Models(string(harness.Claude)); ok {
		claudeEntries, _ := cache.Entries(string(harness.Claude))
		for _, m := range claude {
			if m.Hidden || m.Value == "default" || m.ID == "" || m.Value == m.ID {
				continue
			}
			out.Aliases = append(out.Aliases, wire.ModelAlias{Alias: m.Value, ID: m.ID, Latest: latestID(claudeEntries, m.ID)})
		}
	}
	out.DefaultModel, out.DefaultEffort = defaultModel(list, codex)
	out.Refreshing = cache.Refreshing(harnessName)
	return out
}

// skippedEfforts are the efforts of the list row for id. Claude's "default" row is left out of the
// reply but can be the current model, and it still knows that model's efforts.
func skippedEfforts(list []commandlist.Model, id string) (efforts []string, codexDefault string) {
	for _, m := range list {
		if cmp.Or(m.ID, m.Value) == id {
			return m.Efforts, m.DefaultEffort
		}
	}
	return nil, ""
}

// ResolvedID is the resolved id of a launch value, or the value itself when the
// list does not know it.
func ResolvedID(list []modelrules.Entry, value string) string {
	if e, ok := modelrules.Resolve(list, value); ok && e.ID != "" {
		return e.ID
	}
	return value
}

func modelRow(entries []modelrules.Entry, id string, efforts []string, codexDefault, currentEffort string, codex, current bool) wire.SessionModelRow {
	row := wire.SessionModelRow{
		ID: id, Current: current, Efforts: append([]string{}, efforts...),
		Latest:       latestID(entries, id),
		SwitchEffort: modelrules.Effort(currentEffort, efforts, codex, codexDefault),
	}
	if family, v, ok := modelrules.ParseID(id); ok {
		row.Family = family
		row.Version = &wire.ModelVersion{Major: v.Major, Minor: v.Minor}
	}
	return row
}

// latestID is the resolved id of the latest model of id's family, or "".
func latestID(entries []modelrules.Entry, id string) string {
	latest, ok := modelrules.Latest(id, entries)
	if !ok {
		return ""
	}
	return ResolvedID(entries, latest)
}

// defaultModel is the resolved id and default effort of the model a launch
// with no model runs: Claude's "default" row, or Codex's isDefault row.
func defaultModel(list []commandlist.Model, codex bool) (id, effort string) {
	for _, m := range list {
		if (codex && m.IsDefault) || (!codex && m.Value == "default") {
			return m.ID, m.DefaultEffort
		}
	}
	return "", ""
}

// SameModel reports whether two configured models are one, comparing a launch
// value with a resolved id through list.
func SameModel(list []modelrules.Entry, a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return a == b || ResolvedID(list, a) == ResolvedID(list, b)
}

// LatestFamily is the family of the latest model. latest may be an alias, so
// it parses the resolved id of its list entry when there is one.
func LatestFamily(list []modelrules.Entry, latest string) string {
	id := latest
	for _, e := range list {
		if e.Value == latest && e.ID != "" {
			id = e.ID
			break
		}
	}
	family, _, _ := modelrules.ParseID(id)
	return family
}

// LatestEffort is the effort a switch to latest would run with.
func LatestEffort(models *commandlist.ModelCache, harnessName, latest, current string) string {
	all, _ := models.Models(harnessName)
	for _, m := range all {
		if m.Value == latest {
			return modelrules.Effort(current, m.Efforts, harnessName == string(harness.Codex), m.DefaultEffort)
		}
	}
	return ""
}
