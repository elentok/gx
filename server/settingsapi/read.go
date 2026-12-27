package settingsapi

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/config/agentenv"
	"github.com/elentok/gx/config/registry"
	"github.com/elentok/gx/notifykind"
	"github.com/elentok/gx/server/wire/ops"
)

// Read returns the entries that apply to the target with the values its file
// holds. Secrets carry only whether they are set. pendingRestart is passed
// through for the page's "Restart needed" notice.
func (w *Writer) Read(t Target, pendingRestart []string) (ops.SettingsReadResponse, error) {
	resp := ops.SettingsReadResponse{PendingRestart: pendingRestart, Entries: []ops.SettingsEntry{}}
	globalDoc, err := readDoc(w.GlobalPath)
	if err != nil {
		return resp, err
	}

	var targetDoc []byte
	var entries []registry.Entry
	if t.Project == "" {
		targetDoc = globalDoc
		for _, e := range w.Registry.All() {
			if !e.ProjectOnly {
				entries = append(entries, e)
			}
		}
	} else {
		dir, err := w.ProjectDir(t.Project)
		if err != nil {
			return resp, err
		}
		if targetDoc, err = readDoc(filepath.Join(dir, config.ProjectFileName)); err != nil {
			return resp, err
		}
		if resp.Project, err = projectInfo(w.Registry, t.Project, targetDoc); err != nil {
			return resp, err
		}
		// The project view's order is the sidebar's: Project, the overridable sections, Checks.
		for _, s := range w.Registry.ProjectView() {
			entries = append(entries, s.Entries...)
		}
	}

	for _, e := range entries {
		entry := buildEntry(e, t.Project != "", targetDoc, globalDoc)
		if e.Key.String() == "checks" && resp.Project != nil && resp.Project.RepoChecksFile != "" {
			_, data, err := check.RepoChecks(resp.Project.Repo)
			if err != nil {
				return resp, err
			}
			if _, err := check.ParseConfig(data); err != nil {
				return resp, err
			}
			entry.Value, entry.Set, entry.ReadOnly = data, true, true
		}
		resp.Entries = append(resp.Entries, entry)
	}
	resp.Categories = buildTree(entries)
	resp.Redirects = registry.RetiredSlugs()
	if t.Project == "" {
		resp.NotificationKinds = []ops.NotificationKind{}
		for _, k := range notifykind.All() {
			resp.NotificationKinds = append(resp.NotificationKinds, ops.NotificationKind{ID: k.ID, Name: k.Name, Hint: k.Hint, Default: k.Default})
		}
		resp.NotificationChannels = []ops.NotificationChannel{}
		for _, c := range notifykind.Channels() {
			resp.NotificationChannels = append(resp.NotificationChannels, ops.NotificationChannel{
				ID: c.ID, Label: c.Label,
				SwitchKey: "notification-channels." + c.ID + ".enabled",
				ListKey:   "notification-channels." + c.ID + ".kinds",
				Section:   string(channelSections[c.ID]),
			})
		}
	}
	return resp, nil
}

// channelSections names each channel's own settings section. Web toast has none.
var channelSections = map[string]registry.Section{
	"desktop":  registry.SectionDesktop,
	"telegram": registry.SectionTelegram,
	"slack":    registry.SectionSlack,
	"push":     registry.SectionPush,
}

// buildTree is the registry tree cut down to the categories, sections and
// groups that hold one of the entries.
func buildTree(entries []registry.Entry) []ops.SettingsCategory {
	used := map[registry.Place]bool{}
	for _, e := range entries {
		used[e.Place()] = true
	}
	out := []ops.SettingsCategory{}
	for _, c := range registry.Tree() {
		cat := ops.SettingsCategory{Name: string(c.Name), Sections: []ops.SettingsSection{}}
		for _, s := range c.Sections {
			sec := ops.SettingsSection{Name: s.Name.String(), Slug: s.Name.Slug(), Groups: []ops.SettingsGroup{}}
			for _, g := range s.Groups {
				if used[registry.Place{Category: c.Name, Section: s.Name, Group: g.Name}] {
					sec.Groups = append(sec.Groups, ops.SettingsGroup{Name: g.Name, Table: g.Table})
				}
			}
			if len(sec.Groups) > 0 {
				cat.Sections = append(cat.Sections, sec)
			}
		}
		if len(cat.Sections) > 0 {
			out = append(out, cat)
		}
	}
	return out
}

func buildEntry(e registry.Entry, project bool, targetDoc, globalDoc []byte) ops.SettingsEntry {
	path := e.Key
	if project {
		path = e.ProjectPath()
	}
	out := ops.SettingsEntry{
		Key: e.Key.String(), Path: e.Key, Type: typeName(e.Type), Section: e.Section.String(),
		Category: string(e.Category), Group: e.Group, Tier: string(e.Tier), Column: string(e.Column),
		Description: e.Description, Enum: e.Enum, Min: e.Min, Max: e.Max, Integer: e.Integer,
		Restart: e.Restart, Risky: e.Risky, ConfirmText: e.ConfirmText, ReadOnly: e.ReadOnly, Identity: e.Identity,
		Label: e.Label, RiskyOffOnly: e.RiskyOffOnly, Override: string(e.Override),
	}
	raw, set := lookup(targetDoc, path)
	out.Set = set
	if set && !e.WriteOnly() {
		out.Value = raw
		if e.Key.String() == agentRunnerKey {
			out.Value, out.Notice = normaliseRunnerValue(raw)
		}
		if e.BoolMap {
			// The page reads the checked ids, whichever form the file holds.
			if ids, _, err := notifykind.Checked(raw); err == nil {
				out.Value, _ = json.Marshal(ids)
			}
		}
	}
	if e.Type == registry.TypeEnvList {
		out.SkipReasons = skipReasons(out.Value)
	}
	if v, ok := config.DefaultValue(e.Key); ok {
		out.Default, _ = json.Marshal(v)
	}
	if e.Tier == registry.TierJudge && e.Column == registry.ColumnModel {
		out.Default = judgeModelDefault(e.Key, project, targetDoc, globalDoc)
	}
	if project {
		out.GlobalKey, out.GlobalValue = globalValue(e, globalDoc)
		if e.Type == registry.TypeEnvList {
			out.GlobalSkipReasons = skipReasons(out.GlobalValue)
		}
		if e.Override == registry.OverrideAdd {
			out.Default = json.RawMessage(`[]`)
		}
		// The Identity row reads the entry, not Project.VCS: an unset vcs means git.
		if e.Key.String() == "vcs" && !set {
			out.Default = json.RawMessage(`"git"`)
		}
	}
	return out
}

// skipReasons is agentenv.SkipReasons over a stored list, or nil when the value
// is not a list of text or no item is skipped.
func skipReasons(raw json.RawMessage) []string {
	var items []string
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	reasons := agentenv.SkipReasons(items)
	for _, r := range reasons {
		if r != "" {
			return reasons
		}
	}
	return nil
}

// judgeModelDefault is the worker model an unset judge model resolves to. An
// empty project worker model does not override the global one, but an empty
// global one is a real "no flag" setting.
func judgeModelDefault(judge registry.KeyPath, project bool, targetDoc, globalDoc []byte) json.RawMessage {
	worker := registry.Key("agents", judge[1], "model")
	if project {
		var model string
		if raw, ok := lookup(targetDoc, worker); ok && json.Unmarshal(raw, &model) == nil && model != "" {
			return raw
		}
	}
	if raw, ok := lookup(globalDoc, worker); ok {
		return raw
	}
	v, _ := config.DefaultValue(worker)
	raw, _ := json.Marshal(v)
	return raw
}

// globalValue is the current effective value of the global key a project
// entry overrides or caps: the global file's value, else the default.
func globalValue(e registry.Entry, globalDoc []byte) (string, json.RawMessage) {
	key := e.GlobalKey
	if len(key) == 0 {
		if !e.ProjectOverridable {
			return "", nil
		}
		key = e.Key
	}
	if raw, ok := lookup(globalDoc, key); ok {
		return key.String(), raw
	}
	if v, ok := config.DefaultValue(key); ok {
		raw, _ := json.Marshal(v)
		return key.String(), raw
	}
	return key.String(), nil
}

func projectInfo(reg *registry.Registry, name string, doc []byte) (*ops.SettingsProject, error) {
	pf, err := config.ParseProjectFile(doc)
	if err != nil {
		return nil, err
	}
	// An unset vcs means git: only a repo-less project writes "none".
	info := &ops.SettingsProject{Name: name, VCS: "git"}
	if pf.Name != nil {
		info.Name = *pf.Name
	}
	if pf.VCS != nil {
		info.VCS = *pf.VCS
	}
	if pf.Repo != nil {
		info.Repo = *pf.Repo
		if info.RepoChecksFile, _, err = check.RepoChecks(info.Repo); err != nil {
			return nil, err
		}
	}
	for _, k := range reg.Retired() {
		if _, ok := lookup(doc, k.Key); ok {
			info.RetiredKeys = append(info.RetiredKeys, k.Key.String())
		}
	}
	return info, nil
}

// readDoc reads a settings file; a missing file reads as an empty document.
func readDoc(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []byte("{}"), nil
	}
	return data, err
}

// lookup finds the raw value at a key path. Segments are matched whole: a
// segment may itself contain dots.
func lookup(doc []byte, path registry.KeyPath) (json.RawMessage, bool) {
	cur := json.RawMessage(doc)
	for _, seg := range path {
		var m map[string]json.RawMessage
		if json.Unmarshal(cur, &m) != nil {
			return nil, false
		}
		next, ok := m[seg]
		if !ok {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

var typeNames = map[registry.ValueType]string{
	registry.TypeBool: "bool", registry.TypeNumber: "number", registry.TypeDuration: "duration",
	registry.TypeSize: "size", registry.TypeEnum: "enum", registry.TypeString: "string",
	registry.TypeStringList: "string-list", registry.TypeNumberList: "number-list",
	registry.TypeSecret: "secret", registry.TypeChecks: "checks", registry.TypeEnvList: "env-list",
	registry.TypeText: "text",
}

func typeName(t registry.ValueType) string { return typeNames[t] }
