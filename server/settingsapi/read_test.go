package settingsapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/config/registry"
	"github.com/elentok/gx/notifykind"
	"github.com/elentok/gx/server/wire/ops"
)

const (
	testToken   = "123456:SECRET-TOKEN-VALUE"
	testWebhook = "https://hooks.slack.example/SECRET-WEBHOOK"
)

func TestReadChecksUsesRepoFile(t *testing.T) {
	t.Parallel()
	w, repo := readFixture(t, `{}`, `{"repo":"REPO","checks":{"lint":false}}`)
	if err := os.MkdirAll(filepath.Join(repo, ".gx"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := `{"format":"format {files}","test":{"changed":"test changed","full":"test all"}}`
	writeFile(t, filepath.Join(repo, ".gx", "checks.json"), want)
	resp, err := w.Read(Target{Project: "proj"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := entryByKey(t, resp, "checks")
	if string(e.Value) != want || !e.Set || !e.ReadOnly {
		t.Fatalf("checks = %+v, want read-only repo checks %s", e, want)
	}
}

func entryByKey(t *testing.T, resp ops.SettingsReadResponse, key string) ops.SettingsEntry {
	t.Helper()
	for _, e := range resp.Entries {
		if e.Key == key {
			return e
		}
	}
	t.Fatalf("no entry %s", key)
	return ops.SettingsEntry{}
}

func hasKey(resp ops.SettingsReadResponse, key string) bool {
	for _, e := range resp.Entries {
		if e.Key == key {
			return true
		}
	}
	return false
}

// readFixture builds a writer over a global file and one project "proj".
func readFixture(t *testing.T, global, project string) (w *Writer, repo string) {
	t.Helper()
	dir := t.TempDir()
	repo = filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(dir, "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	gpath := filepath.Join(dir, "config.json")
	writeFile(t, gpath, global)
	writeFile(t, filepath.Join(projDir, config.ProjectFileName),
		strings.Replace(project, "REPO", repo, 1))
	w = newWriter(gpath)
	w.ProjectDir = func(string) (string, error) { return projDir, nil }
	return w, repo
}

func TestReadGlobalHidesSecretsAndShowsChatID(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{
		"notifications":{"telegram":{"bot-token":"`+testToken+`","chat-id":"4242"},"slack":{"webhook-url":"`+testWebhook+`"}},
		"execution-queue":{"max-agents":3}}`, `{}`)
	resp, err := w.Read(Target{}, []string{"server.web.listen"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(resp)
	if strings.Contains(string(raw), testToken) || strings.Contains(string(raw), testWebhook) {
		t.Fatalf("secret leaked: %s", raw)
	}
	for _, key := range []string{"notifications.telegram.bot-token", "notifications.slack.webhook-url"} {
		e := entryByKey(t, resp, key)
		if !e.Set || e.Value != nil {
			t.Errorf("%s: set=%v value=%s", key, e.Set, e.Value)
		}
	}
	if e := entryByKey(t, resp, "notifications.telegram.chat-id"); string(e.Value) != `"4242"` {
		t.Errorf("chat-id = %s", e.Value)
	}
	if len(resp.PendingRestart) != 1 || resp.PendingRestart[0] != "server.web.listen" {
		t.Errorf("pending = %v", resp.PendingRestart)
	}
	for _, e := range w.Registry.All() {
		if !e.ProjectOnly && !hasKey(resp, e.Key.String()) {
			t.Errorf("global read misses %s", e.Key)
		}
	}
}

func TestReadHerdrSettingShowsAutoWithNotice(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{"agent-runner":"herdr"}`, `{}`)
	resp, err := w.Read(Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range resp.Entries {
		switch {
		case e.Key == "agent-runner":
			if string(e.Value) != `"auto"` || e.Notice != agentrunner.HerdrRemovedWarning {
				t.Errorf("agent-runner = %s, notice %q", e.Value, e.Notice)
			}
		case e.Notice != "":
			t.Errorf("%s has notice %q", e.Key, e.Notice)
		}
	}
}

func TestReadGlobalListsTheNotificationCatalog(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{}`, `{}`)
	resp, err := w.Read(Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, k := range resp.NotificationKinds {
		ids = append(ids, k.ID)
		if k.Name == "" || k.Hint == "" || k.Default == (k.ID == notifykind.LongTicket) {
			t.Errorf("kind = %+v", k)
		}
	}
	if !slices.Equal(ids, notifykind.IDs()) {
		t.Errorf("kinds = %v, want the catalog in row order", ids)
	}
	var chans []string
	for _, c := range resp.NotificationChannels {
		chans = append(chans, c.ID+"|"+c.Label+"|"+c.SwitchKey+"|"+c.ListKey)
		if e := entryByKey(t, resp, c.ListKey); !slices.Equal(e.Enum, ids) {
			t.Errorf("%s kinds Enum = %v", c.ID, e.Enum)
		}
		entryByKey(t, resp, c.SwitchKey)
	}
	wantChans := []string{
		"desktop|Desktop|notification-channels.desktop.enabled|notification-channels.desktop.kinds",
		"web-toast|Web toast|notification-channels.web-toast.enabled|notification-channels.web-toast.kinds",
		"telegram|Telegram|notification-channels.telegram.enabled|notification-channels.telegram.kinds",
		"slack|Slack|notification-channels.slack.enabled|notification-channels.slack.kinds",
		"push|Push|notification-channels.push.enabled|notification-channels.push.kinds",
	}
	if !slices.Equal(chans, wantChans) {
		t.Errorf("channels = %v, want %v", chans, wantChans)
	}
}

func TestReadProjectCarriesNoNotificationCatalog(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{}`, `{"name":"proj","repo":"REPO"}`)
	resp, err := w.Read(Target{Project: "proj"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.NotificationKinds) != 0 || len(resp.NotificationChannels) != 0 {
		t.Errorf("project read carries kinds %d, channels %d", len(resp.NotificationKinds), len(resp.NotificationChannels))
	}
}

func TestReadShowsJudgeAndFixBatchDefaults(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{}`, `{}`)
	resp, err := w.Read(Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"execution-queue.max-judges":                "2",
		"execution-queue.judge-starts-per-hour":     "6",
		"execution-queue.judge-five-hour-stop-mark": "70",
		"execution-queue.judge-weekly-stop-mark":    "80",
		"execution-queue.judge-spend-stop-mark":     "80",
		"fix-batch.max-follow-ups":                  "4",
		"fix-batch.max-work-tokens":                 "77000",
	} {
		if e := entryByKey(t, resp, key); string(e.Default) != want || e.Set {
			t.Errorf("%s: default = %s, set = %v, want default %s", key, e.Default, e.Set, want)
		}
	}
	for _, key := range []string{"execution-queue.judge-five-hour-stop-mark", "execution-queue.judge-weekly-stop-mark", "execution-queue.judge-spend-stop-mark"} {
		if e := entryByKey(t, resp, key); e.Min == nil || *e.Min != 1 || e.Max == nil || *e.Max != 98 {
			t.Errorf("%s: min = %v, max = %v, want 1 and 98", key, e.Min, e.Max)
		}
	}
}

func TestReadCarriesMaximum(t *testing.T) {
	t.Parallel()
	max := 98.0
	w, _ := readFixture(t, `{}`, `{}`)
	w.Registry = registry.New(
		registry.Entry{Key: registry.Key("execution-queue", "max-judges"), Type: registry.TypeNumber, Max: &max},
		registry.Entry{Key: registry.Key("execution-queue", "max-agents"), Type: registry.TypeNumber},
	)
	resp, err := w.Read(Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := entryByKey(t, resp, "execution-queue.max-judges").Max; got == nil || *got != max {
		t.Fatalf("max = %v, want %v", got, max)
	}
	if got := entryByKey(t, resp, "execution-queue.max-agents").Max; got != nil {
		t.Fatalf("max = %v, want nil", *got)
	}
}

func TestReadDistinguishesSetFromDefault(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{"execution-queue":{"max-agents":3}}`, `{}`)
	resp, err := w.Read(Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	set := entryByKey(t, resp, "execution-queue.max-agents")
	if !set.Set || string(set.Value) != "3" || set.Default == nil {
		t.Errorf("set entry = %+v", set)
	}
	unset := entryByKey(t, resp, "execution-queue.waiting-slot-grace")
	if unset.Set || unset.Value != nil || unset.Default == nil {
		t.Errorf("unset entry = %+v", unset)
	}
	if e := entryByKey(t, resp, "server.web.listen"); !e.Restart || !e.Risky || e.ConfirmText == "" {
		t.Errorf("flags lost: %+v", e)
	}
}

func TestReadJudgeDefaultsFollowTheWorkerModel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, global, project  string
		target                 Target
		harness, wantModel     string
		wantGlobalValueOfJudge string
	}{
		{"global claude default", `{}`, `{}`, Target{}, "claude", `"sonnet"`, ""},
		{"global codex default", `{}`, `{}`, Target{}, "codex", `"gpt-6.1-sol"`, ""},
		{"global worker model", `{"agents": {"claude": {"model": "g"}}}`, `{}`, Target{}, "claude", `"g"`, ""},
		{"project view follows the global worker model", `{"agents": {"claude": {"model": "g"}}}`, `{}`,
			Target{Project: "proj"}, "claude", `"g"`, `""`},
		{"project view follows the project worker model", `{"agents": {"claude": {"model": "g"}}}`,
			`{"agents": {"claude": {"model": "p"}}}`, Target{Project: "proj"}, "claude", `"p"`, `""`},
		{"an empty global worker model stays empty", `{"agents": {"claude": {"model": ""}}}`, `{}`,
			Target{Project: "proj"}, "claude", `""`, `""`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, _ := readFixture(t, tc.global, tc.project)
			resp, err := w.Read(tc.target, nil)
			if err != nil {
				t.Fatal(err)
			}
			model := entryByKey(t, resp, "agents."+tc.harness+".judge.model")
			if string(model.Default) != tc.wantModel {
				t.Errorf("judge model default = %s, want %s", model.Default, tc.wantModel)
			}
			if string(model.GlobalValue) != tc.wantGlobalValueOfJudge {
				t.Errorf("judge model global value = %s, want %s", model.GlobalValue, tc.wantGlobalValueOfJudge)
			}
			effort := entryByKey(t, resp, "agents."+tc.harness+".judge.effort")
			if string(effort.Default) != `"medium"` {
				t.Errorf("judge effort default = %s, want medium", effort.Default)
			}
		})
	}
}

func TestReadProjectListsOnlyProjectKeys(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{"execution-queue":{"max-agents":6},"disk-space":{"cleanup-command":["x"]}}`,
		`{"name":"proj","repo":"REPO","vcs":"git","max-agents":2,
		"notifications":{"telegram":{"chat-id":"9"}}}`)
	resp, err := w.Read(Target{Project: "proj"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range resp.Entries {
		def, _ := w.Registry.Lookup(registry.KeyPath(e.Path))
		if !def.AppliesToProject() {
			t.Errorf("project read lists %s", e.Key)
		}
		if def.Category == registry.CategoryNotifications {
			t.Errorf("project read lists notifications key %s", e.Key)
		}
	}
	for _, key := range []string{"evolve.deep-read-cap", "notifications.telegram.chat-id", "server.web.listen"} {
		if hasKey(resp, key) {
			t.Errorf("project read lists %s", key)
		}
	}
	if resp.Project == nil || resp.Project.Name != "proj" || resp.Project.VCS != "git" {
		t.Errorf("project = %+v", resp.Project)
	}
	if first, last := resp.Entries[0].Section, resp.Entries[len(resp.Entries)-1].Section; first != "Project" || last != "Checks" {
		t.Errorf("entries run from %q to %q, want Project to Checks", first, last)
	}

	cap := entryByKey(t, resp, "project.max-agents")
	if !cap.Set || string(cap.Value) != "2" || cap.GlobalKey != "execution-queue.max-agents" || string(cap.GlobalValue) != "6" {
		t.Errorf("max-agents = %+v", cap)
	}
	if cap.Label != "Max live agents for this project" || cap.Override != "cap" {
		t.Errorf("max-agents label/override = %q/%q", cap.Label, cap.Override)
	}
	over := entryByKey(t, resp, "disk-space.cleanup-command")
	if over.Set || string(over.GlobalValue) != `["x"]` {
		t.Errorf("cleanup-command = %+v", over)
	}
}

func TestReadProjectUnsetVCSFallsBackToGit(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{`{"name":"proj"}`: "git", `{"name":"proj","vcs":"none"}`: "none"} {
		w, _ := readFixture(t, `{}`, doc)
		resp, err := w.Read(Target{Project: "proj"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Project.VCS != want {
			t.Errorf("vcs for %s = %q, want %q", doc, resp.Project.VCS, want)
		}
		// The Identity row renders the entry, so it must carry the same value.
		e := entryByKey(t, resp, "vcs")
		shown := string(e.Value)
		if !e.Set {
			shown = string(e.Default)
		}
		if shown != `"`+want+`"` {
			t.Errorf("vcs entry for %s shows %s, want %q", doc, shown, want)
		}
	}
}

func TestReadProjectMarksIdentityEntries(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{}`, `{"name":"proj","repo":"REPO"}`)
	resp, err := w.Read(Target{Project: "proj"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range resp.Entries {
		want := e.Key == "name" || e.Key == "repo" || e.Key == "vcs"
		if e.Identity != want {
			t.Errorf("%s identity = %v, want %v", e.Key, e.Identity, want)
		}
	}
	if got := entryByKey(t, resp, "repo").Label; got != "Repository" {
		t.Errorf("repo label = %q", got)
	}
}

func TestReadProjectChecksRepoFileFlag(t *testing.T) {
	t.Parallel()
	w, repo := readFixture(t, `{}`, `{"name":"proj","repo":"REPO"}`)
	resp, err := w.Read(Target{Project: "proj"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Project.RepoChecksFile != "" {
		t.Error("repo file flagged before it exists")
	}
	if err := os.MkdirAll(filepath.Join(repo, ".gx"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, ".gx", "checks.json"), `{}`)
	resp, err = w.Read(Target{Project: "proj"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Project.RepoChecksFile != ".gx/checks.json" {
		t.Error("repo file not flagged")
	}
}

func TestReadProjectChecksMainFile(t *testing.T) {
	t.Parallel()
	w, repo := readFixture(t, `{}`, `{"name":"proj","repo":"REPO"}`)
	if err := os.MkdirAll(filepath.Join(repo, ".gx"), 0o755); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(repo, ".gx", "config.json")

	writeFile(t, main, `{"size-limits":{}}`)
	resp, err := w.Read(Target{Project: "proj"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if e := entryByKey(t, resp, "checks"); resp.Project.RepoChecksFile != "" || e.ReadOnly {
		t.Errorf("main file without checks: file = %q, checks = %+v", resp.Project.RepoChecksFile, e)
	}

	writeFile(t, main, `{"checks":{"lint":false}}`)
	resp, err = w.Read(Target{Project: "proj"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := entryByKey(t, resp, "checks")
	if resp.Project.RepoChecksFile != ".gx/config.json" || string(e.Value) != `{"lint":false}` || !e.ReadOnly {
		t.Errorf("file = %q, checks = %+v", resp.Project.RepoChecksFile, e)
	}
}

func TestReadProjectListsRetiredKeys(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, doc string
		want      []string
	}{
		{"set", `{"skills":{"pr-text":"mine"}}`, []string{"skills.pr-text"}},
		{"absent", `{"skills":{"implement":"x"}}`, nil},
	} {
		w, _ := readFixture(t, `{}`, tt.doc)
		w.Registry = registry.Default()
		resp, err := w.Read(Target{Project: "proj"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(resp.Project.RetiredKeys, tt.want) {
			t.Errorf("%s: retired keys = %v, want %v", tt.name, resp.Project.RetiredKeys, tt.want)
		}
	}
}

func TestReadProjectEmptyPRTextNotesIsSet(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{"prompt-notes":{"pr-text":"global"}}`, `{"prompt-notes":{"pr-text":""}}`)
	resp, err := w.Read(Target{Project: "proj"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := entryByKey(t, resp, "prompt-notes.pr-text")
	if e.Type != "text" || !e.Set || string(e.Value) != `""` {
		t.Fatalf("notes = %+v, want a set empty text", e)
	}
}

func TestReadCarriesTree(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{}`, `{"name":"proj","repo":"REPO"}`)
	resp, err := w.Read(Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range w.Registry.All() {
		if e.ProjectOnly {
			continue
		}
		got := entryByKey(t, resp, e.Key.String())
		if got.Category != string(e.Category) || got.Section != e.Section.String() || got.Group != e.Group ||
			got.Tier != string(e.Tier) || got.Column != string(e.Column) {
			t.Errorf("%s placed at %+v", e.Key, got)
		}
	}
	if !reflect.DeepEqual(resp.Redirects, registry.RetiredSlugs()) {
		t.Errorf("redirects = %v", resp.Redirects)
	}
	var models *ops.SettingsSection
	for _, c := range resp.Categories {
		if c.Name == "Project" || c.Name == "Checks" {
			t.Errorf("global read lists category %s", c.Name)
		}
		for i, s := range c.Sections {
			if s.Name == "Models" {
				models = &c.Sections[i]
			}
		}
	}
	if models == nil || len(models.Groups) == 0 {
		t.Fatalf("no Models section in %+v", resp.Categories)
	}
	for _, g := range models.Groups {
		if !g.Table {
			t.Errorf("Models group %s is not a table", g.Name)
		}
	}
	if tier := entryByKey(t, resp, "agents.claude.light.effort"); tier.Tier != "light" || tier.Column != "effort" {
		t.Errorf("light effort = %s/%s", tier.Tier, tier.Column)
	}
}

func TestReadProjectTreeIsProjectView(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{}`, `{"name":"proj","repo":"REPO"}`)
	resp, err := w.Read(Target{Project: "proj"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names, got []string
	for _, c := range resp.Categories {
		names = append(names, c.Name)
		if c.Name == "Notifications" || c.Name == "Account" {
			t.Errorf("project tree lists %s", c.Name)
		}
		for _, s := range c.Sections {
			got = append(got, s.Name)
		}
	}
	if len(names) < 2 || names[0] != "Project" || names[len(names)-1] != "Checks" {
		t.Errorf("categories = %v, want Project first and Checks last", names)
	}
	var want []string
	for _, s := range w.Registry.ProjectView() {
		want = append(want, s.Section.String())
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sections = %v, want %v", got, want)
	}
}
