package config

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config/registry"
)

func writeProjectJSON(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ProjectFileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestReadProjectFile_SeesAnEditAndADeletionAtTheNextCall(t *testing.T) {
	dir := writeProjectJSON(t, `{"max-agents": 1}`)
	path := filepath.Join(dir, ProjectFileName)
	first, err := ReadProjectFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	again, err := ReadProjectFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first.MaxAgents == nil || again.MaxAgents == first.MaxAgents {
		t.Fatalf("calls share a pointer: %p %p", first.MaxAgents, again.MaxAgents)
	}

	// Same size, new mtime.
	if err := os.WriteFile(path, []byte(`{"max-agents": 2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if pf, err := ReadProjectFile(dir); err != nil || pf.MaxAgents == nil || *pf.MaxAgents != 2 {
		t.Fatalf("after an edit of the same size: %+v, %v", pf, err)
	}

	// Different size.
	if err := os.WriteFile(path, []byte(`{"max-agents": 30}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if pf, err := ReadProjectFile(dir); err != nil || pf.MaxAgents == nil || *pf.MaxAgents != 30 {
		t.Fatalf("after an edit of another size: %+v, %v", pf, err)
	}

	// Malformed: the error names the path, and the next good file loads.
	if err := os.WriteFile(path, []byte(`{"bogus": 1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadProjectFile(dir); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("malformed: want an error naming %s, got %v", path, err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadProjectFile(dir); !os.IsNotExist(err) {
		t.Fatalf("deleted file: got %v, want not-exist", err)
	}
}

func TestReadProjectFile_SeesAReplaceByRenameOfTheSameSizeAndMtime(t *testing.T) {
	dir := writeProjectJSON(t, `{"max-agents": 1}`)
	path := filepath.Join(dir, ProjectFileName)
	next := filepath.Join(writeProjectJSON(t, `{"max-agents": 2}`), ProjectFileName)
	stamp := time.Now().Add(-time.Hour)
	for _, p := range []string{path, next} {
		if err := os.Chtimes(p, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ReadProjectFile(dir); err != nil {
		t.Fatal(err)
	}

	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
	if pf, err := ReadProjectFile(dir); err != nil || pf.MaxAgents == nil || *pf.MaxAgents != 2 {
		t.Fatalf("after a replace by rename: %+v, %v", pf, err)
	}
}

func TestReadProjectFile_CachesNoMoreThanTheCap(t *testing.T) {
	prev := projectBytesCap
	projectBytesCap = 2
	t.Cleanup(func() { projectBytesCap = prev })

	for range 5 {
		if _, err := ReadProjectFile(writeProjectJSON(t, `{}`)); err != nil {
			t.Fatal(err)
		}
		projectBytesMu.Lock()
		n := len(projectBytesCache)
		projectBytesMu.Unlock()
		if n > 2 {
			t.Fatalf("cache holds %d entries, want at most 2", n)
		}
	}
}

func TestReadProjectFile_RejectsNonWhitelistedKeysByName(t *testing.T) {
	cases := map[string]string{
		"use-nerdfont-icons":                   `{"use-nerdfont-icons": true}`,
		"budget":                               `{"budget": {"soft-limit": 1}}`,
		"bogus":                                `{"bogus": 1}`,
		"execution-queue.max-concurrent-epics": `{"execution-queue": {"max-concurrent-epics": 3}}`,
		"execution-queue.max-agents":           `{"execution-queue": {"max-agents": 3}}`,
	}
	for key, body := range cases {
		_, err := ReadProjectFile(writeProjectJSON(t, body))
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: want error naming key, got %v", key, err)
		}
	}
}

func TestWithProject_CodexPassEnv(t *testing.T) {
	for _, tc := range []struct {
		name, global, project string
		want                  bool
	}{
		{"unset everywhere", `{}`, `{}`, false},
		{"global on, project silent", `{"agents":{"codex-pass-env":true}}`, `{"agents":{"env":["A=1"]}}`, true},
		{"global on, project off", `{"agents":{"codex-pass-env":true}}`, `{"agents":{"codex-pass-env":false}}`, false},
		{"global off, project on", `{"agents":{"codex-pass-env":false}}`, `{"agents":{"codex-pass-env":true}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tc.global))
			if err != nil {
				t.Fatal(err)
			}
			pf, err := ParseProjectFile([]byte(tc.project))
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.WithProject(pf).Agents.CodexPassEnvOn(); got != tc.want {
				t.Errorf("CodexPassEnvOn = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReadProjectFile_AcceptsWhitelist(t *testing.T) {
	dir := writeProjectJSON(t, `{
		"$schema": "s",
		"name": "p", "repo": "/r", "vcs": "none", "trunk": "main", "landing": "on-done",
		"auto-ff-merge": true, "max-agents": 2,
		"agents": {"claude": {"model": "m"}},
		"skills": {"implement": "s"},
		"notifications": {"slack": {"webhook-url": "u"}},
		"execution-queue": {"max-agents-per-epic": 4}
	}`)
	if _, err := ReadProjectFile(dir); err != nil {
		t.Fatal(err)
	}
}

func TestProjectKeys_DerivedFromRegistry(t *testing.T) {
	// The whitelist is two levels deep: deeper registry paths count by their first two segments.
	want := map[string]bool{}
	addWant := func(p registry.KeyPath) {
		want[registry.KeyPath(p[:min(len(p), 2)]).String()] = true
	}
	for _, e := range registry.Default().ForProject() {
		addWant(e.ProjectPath())
	}
	for _, x := range registry.Exclusions() {
		if x.Project {
			addWant(x.Key)
		}
	}
	for _, k := range registry.RetiredKeys() {
		addWant(k.Key)
	}
	got := map[string]bool{}
	for top, sub := range projectKeys {
		if sub == nil {
			got[top] = true
		}
		for k := range sub {
			got[top+"."+k] = true
		}
	}
	// A key is covered when listed exactly or when a shorter prefix is a free-form leaf.
	for k := range want {
		top, _, _ := strings.Cut(k, ".")
		if !got[k] && !(got[top] && projectKeys[top] == nil) {
			t.Errorf("registry project key %q missing from whitelist", k)
		}
	}
	for k := range got {
		covered := want[k]
		for w := range want {
			if strings.HasPrefix(w, k+".") || strings.HasPrefix(k, w+".") {
				covered = true
			}
		}
		if !covered {
			t.Errorf("whitelist key %q not in registry", k)
		}
	}
}

func TestProjectKeys_AcceptRetiredKeyWithoutEntry(t *testing.T) {
	keys := deriveProjectKeys(registry.New())
	if !keys["skills"]["pr-text"] {
		t.Errorf("skills sub-keys = %v, want pr-text", keys["skills"])
	}
	if keys["skills"]["no-such"] {
		t.Error("an unlisted key is whitelisted")
	}
}

func TestReadProjectFile_AcceptsIgnoredAgentsKeysAndNotifications(t *testing.T) {
	dir := writeProjectJSON(t, `{
		"agents": {"banners": {},"sounds": {"done": "x"}, "leader-key": ["a"]},
		"notifications": {"slack": {"webhook-url": "u"}}
	}`)
	if _, err := ReadProjectFile(dir); err != nil {
		t.Fatal(err)
	}
}

func TestReadProjectFile_RefusesGlobalOnlyServerKey(t *testing.T) {
	_, err := ReadProjectFile(writeProjectJSON(t, `{"server": {"port": 1}}`))
	if err == nil || !strings.Contains(err.Error(), "server") {
		t.Errorf("want error naming server, got %v", err)
	}
}

func TestReadProjectFile_RefusesNotificationChannels(t *testing.T) {
	_, err := ReadProjectFile(writeProjectJSON(t, `{"notification-channels": {"push": {"enabled": false}}}`))
	if err == nil || !strings.Contains(err.Error(), "notification-channels") {
		t.Errorf("want error naming notification-channels, got %v", err)
	}
}

func TestParseProjectFile_RejectsBadTypes(t *testing.T) {
	if _, err := ParseProjectFile([]byte(`{"max-agents": "two"}`)); err == nil || !strings.Contains(err.Error(), "max-agents") {
		t.Errorf("want error naming max-agents, got %v", err)
	}
}

func TestParseProjectFile_AcceptsChecks(t *testing.T) {
	pf, err := ParseProjectFile([]byte(`{"checks": {"test": "make test"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(pf.Checks) != `{"test": "make test"}` {
		t.Errorf("Checks = %s", pf.Checks)
	}
}

func TestAffectedVerifyInProjectFile(t *testing.T) {
	pf, err := ParseProjectFile([]byte(`{"affected-verify": "affected"}`))
	if err != nil || pf.AffectedVerify == nil || *pf.AffectedVerify != "affected" {
		t.Fatalf("pf = %+v, err = %v", pf, err)
	}
	if err := ValidateProjectFile(pf); err != nil {
		t.Errorf("valid value refused: %v", err)
	}
	bad, err := ParseProjectFile([]byte(`{"affected-verify": "some"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateProjectFile(bad); err == nil || !strings.Contains(err.Error(), "affected-verify") {
		t.Errorf("err = %v, want one naming affected-verify", err)
	}
}

func TestReadProjectFile_UnknownEnumsLoadWithDefaults(t *testing.T) {
	pf, err := ReadProjectFile(writeProjectJSON(t, `{"landing": "bogus", "vcs": "hg"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := pf.LandingPolicy(); got != LandingOnLanded {
		t.Errorf("landing = %q, want default %q", got, LandingOnLanded)
	}
}

func TestProjectFile_DeliveryAndAutoPR(t *testing.T) {
	for name, tc := range map[string]struct {
		body       string
		wantPR     bool
		wantAutoPR bool
		wantPolicy string
	}{
		"absent":           {`{}`, false, false, LandingOnLanded},
		"bogus":            {`{"delivery": "bogus"}`, false, false, LandingOnLanded},
		"merge on-done":    {`{"delivery": "merge", "landing": "on-done"}`, false, false, LandingOnDone},
		"pr":               {`{"delivery": "pr", "auto-pr": true}`, true, true, LandingOnLanded},
		"pr beats landing": {`{"delivery": "pr", "landing": "on-done"}`, true, false, LandingOnLanded},
	} {
		pf, err := ReadProjectFile(writeProjectJSON(t, tc.body))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if pf.DeliveryIsPR() != tc.wantPR || pf.AutoPREnabled() != tc.wantAutoPR || pf.LandingPolicy() != tc.wantPolicy {
			t.Errorf("%s: pr=%v autoPR=%v policy=%q", name, pf.DeliveryIsPR(), pf.AutoPREnabled(), pf.LandingPolicy())
		}
	}
}

func TestValidateProjectFile_RejectsBadEnums(t *testing.T) {
	cases := map[string]string{
		"landing":  `{"landing": "pr"}`,
		"delivery": `{"delivery": "bogus"}`,
		"vcs":      `{"vcs": "hg"}`,
	}
	for key, body := range cases {
		pf, err := ParseProjectFile([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateProjectFile(pf); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: want error naming it, got %v", key, err)
		}
	}
	pf, _ := ParseProjectFile([]byte(`{"vcs": "none", "landing": "on-done"}`))
	if err := ValidateProjectFile(pf); err != nil {
		t.Errorf("valid enums rejected: %v", err)
	}
}

func TestWithProject_NotificationsReplaceTheGlobalBlock(t *testing.T) {
	global := Config{Notifications: NotificationsConfig{
		Telegram: TelegramConfig{BotToken: "t", ChatID: "c"},
		Slack:    SlackConfig{WebhookURL: "g"},
	}}
	pf, err := ReadProjectFile(writeProjectJSON(t, `{"notifications": {"slack": {"webhook-url": "u"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	got := global.WithProject(pf).Notifications
	if got.Slack.WebhookURL != "u" || got.Telegram.BotToken != "" {
		t.Errorf("notifications = %+v, want only the project's slack", got)
	}
}

func TestWithProject_NotificationsKeepTheGlobalChannels(t *testing.T) {
	global := Config{NotificationChannels: DefaultNotificationChannelsConfig()}
	global.NotificationChannels.Push.Enabled = false
	global.NotificationChannels.Slack.Kinds = []string{"disk"}
	pf, err := ReadProjectFile(writeProjectJSON(t, `{"notifications": {"slack": {"webhook-url": "u"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	got := global.WithProject(pf).NotificationChannels
	if got.Push.Enabled || !slices.Equal(got.Slack.Kinds, []string{"disk"}) {
		t.Errorf("channels = %+v, want the global ones", got)
	}
}

func TestWithProject_MaxOneOffAgents(t *testing.T) {
	global := Config{ExecutionQueue: DefaultExecutionQueueConfig()}
	global.ExecutionQueue.MaxOneOffAgents = 6
	for body, want := range map[string]int{
		`{"execution-queue": {"max-one-off-agents": 2}}`: 2,
		`{"execution-queue": {"max-one-off-agents": 0}}`: 1,
		`{}`: 6,
	} {
		pf, err := ReadProjectFile(writeProjectJSON(t, body))
		if err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		if got := global.WithProject(pf).ExecutionQueue.MaxOneOffAgents; got != want {
			t.Errorf("%s: MaxOneOffAgents = %d, want %d", body, got, want)
		}
	}
}

func TestWithProject_FixBatch(t *testing.T) {
	global := Config{FixBatch: FixBatchConfig{MaxFollowUps: 6, MaxWorkTokens: 9000, MaxEpicTickets: 30}}
	for body, want := range map[string]FixBatchConfig{
		`{"fix-batch": {"max-follow-ups": 2}}`:                       {MaxFollowUps: 2, MaxWorkTokens: 9000, MaxEpicTickets: 30},
		`{"fix-batch": {"max-work-tokens": 500}}`:                    {MaxFollowUps: 6, MaxWorkTokens: 500, MaxEpicTickets: 30},
		`{"fix-batch": {"max-epic-tickets": 2}}`:                     {MaxFollowUps: 6, MaxWorkTokens: 9000, MaxEpicTickets: 2},
		`{"fix-batch": {"max-epic-tickets": 0}}`:                     {MaxFollowUps: 6, MaxWorkTokens: 9000, MaxEpicTickets: 1},
		`{"fix-batch": {"max-follow-ups": 0, "max-work-tokens": 0}}`: {MaxFollowUps: 1, MaxWorkTokens: 1, MaxEpicTickets: 30},
		`{}`: global.FixBatch,
	} {
		pf, err := ReadProjectFile(writeProjectJSON(t, body))
		if err != nil {
			t.Errorf("%s: %v", body, err)
			continue
		}
		if got := global.WithProject(pf).FixBatch; got != want {
			t.Errorf("%s: FixBatch = %+v, want %+v", body, got, want)
		}
	}
}

func TestReadProjectFile_RefusesTheJudgeLimit(t *testing.T) {
	_, err := ReadProjectFile(writeProjectJSON(t, `{"execution-queue": {"max-judges": 3}}`))
	if err == nil || !strings.Contains(err.Error(), "execution-queue.max-judges") {
		t.Errorf("err = %v, want max-judges refused", err)
	}
}

func TestReadProjectFile_RefusesTheJudgePaceKeys(t *testing.T) {
	for _, key := range []string{"judge-starts-per-hour", "judge-five-hour-stop-mark", "judge-weekly-stop-mark"} {
		_, err := ReadProjectFile(writeProjectJSON(t, `{"execution-queue": {"`+key+`": 3}}`))
		if err == nil || !strings.Contains(err.Error(), "execution-queue."+key) {
			t.Errorf("err = %v, want %s refused", err, key)
		}
	}
}

func TestWithProject_TierOverlayMergesPerField(t *testing.T) {
	global := Config{Agents: DefaultAgentsConfig()}
	pf, err := ReadProjectFile(writeProjectJSON(t, `{"agents": {"claude": {"strongest": {"effort": "max"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	got := global.WithProject(pf).Agents.Claude
	if want := (TierConfig{Model: "opus", Effort: "max"}); got.Strongest != want {
		t.Errorf("Strongest = %+v, want %+v", got.Strongest, want)
	}
	if got.Light != global.Agents.Claude.Light || got.Model != "sonnet" {
		t.Errorf("other tiers changed: %+v", got)
	}
}

func TestWithProject_DefaultHarnessProjectWins(t *testing.T) {
	global := Config{Agents: DefaultAgentsConfig()}
	pf, err := ReadProjectFile(writeProjectJSON(t, `{"agents": {"default-harness": "codex"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := global.WithProject(pf).Agents.DefaultHarness; got != "codex" {
		t.Errorf("project default-harness = %q, want codex", got)
	}
	if global.Agents.DefaultHarness != "claude" {
		t.Errorf("global copy changed to %q", global.Agents.DefaultHarness)
	}
	pf, err = ReadProjectFile(writeProjectJSON(t, `{"agents": {"claude": {"model": "m"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := global.WithProject(pf).Agents.DefaultHarness; got != "claude" {
		t.Errorf("unset project value = %q, want the global claude", got)
	}
}

func TestValidateProjectFile_DefaultHarness(t *testing.T) {
	pf, err := ReadProjectFile(writeProjectJSON(t, `{"agents": {"default-harness": "codex"}}`))
	if err != nil || ValidateProjectFile(pf) != nil {
		t.Fatalf("codex rejected: %v / %v", err, ValidateProjectFile(pf))
	}
	pf, err = ReadProjectFile(writeProjectJSON(t, `{"agents": {"default-harness": "gemini"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateProjectFile(pf); err == nil || !strings.Contains(err.Error(), "agents.default-harness") {
		t.Errorf("bad value err = %v, want one naming the key", err)
	}
}

func TestWithProject_PRSkillsOverrideAndCapsStayGlobal(t *testing.T) {
	global := Config{Skills: DefaultSkillsConfig(), PR: DefaultPRConfig()}
	global.Skills.CIFix = []string{"g"}
	pf, err := ReadProjectFile(writeProjectJSON(t, `{
		"skills": {"ci-fix": ["p1", "p2"], "pr-text": "proj-text"}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	got := global.WithProject(pf)
	// The retired pr-text key loads and changes nothing next to the ci-fix overlay.
	want := global.Skills
	want.CIFix = []string{"p1", "p2"}
	if !reflect.DeepEqual(got.Skills, want) {
		t.Errorf("skills = %+v, want %+v", got.Skills, want)
	}
	if got.PR != global.PR {
		t.Errorf("PR = %+v, want the global %+v", got.PR, global.PR)
	}
	if _, err := ReadProjectFile(writeProjectJSON(t, `{"pr": {"ci-fix-attempts-per-check": 9}}`)); err == nil {
		t.Error("project.json accepted a pr block, want it rejected")
	}
	if got := global.WithProject(ProjectFile{}); !slices.Equal(got.Skills.CIFix, []string{"g"}) {
		t.Errorf("empty project changed skills: %+v", got.Skills)
	}
}

func TestWithProject_PRTextNotes(t *testing.T) {
	global := loadFromBody(t, `{"prompt-notes":{"pr-text":"global notes"}}`)
	if global.PromptNotes.PRText != "global notes" {
		t.Fatalf("loaded notes = %q", global.PromptNotes.PRText)
	}
	for name, tt := range map[string]struct{ doc, want string }{
		"replaces": {`{"prompt-notes":{"pr-text":"project notes"}}`, "project notes"},
		"opts out": {`{"prompt-notes":{"pr-text":""}}`, ""},
		"absent":   {`{"prompt-notes":{}}`, "global notes"},
	} {
		pf, err := ReadProjectFile(writeProjectJSON(t, tt.doc))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := global.WithProject(pf).PromptNotes.PRText; got != tt.want {
			t.Errorf("%s: notes = %q, want %q", name, got, tt.want)
		}
	}
}

func TestWithProject_OverridesOnlyThatCopy(t *testing.T) {
	global := Config{
		ExecutionQueue: DefaultExecutionQueueConfig(),
		Agents:         DefaultAgentsConfig(),
		Skills:         DefaultSkillsConfig(),
		Notifications:  DefaultNotificationsConfig(),
	}
	pf, err := ReadProjectFile(writeProjectJSON(t, `{
		"agents": {"claude": {"model": "opus"}},
		"skills": {"implement": "mine"},
		"notifications": {"slack": {"webhook-url": "u"}},
		"execution-queue": {"max-agents-per-epic": 7}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	got := global.WithProject(pf)
	if got.Agents.Claude.Model != "opus" || got.Agents.Claude.Effort != global.Agents.Claude.Effort {
		t.Errorf("agents = %+v", got.Agents.Claude)
	}
	if got.Skills.Implement != "mine" || len(got.Skills.CodeReview) != len(global.Skills.CodeReview) {
		t.Errorf("skills = %+v", got.Skills)
	}
	if got.Notifications.Slack.WebhookURL != "u" {
		t.Errorf("notifications = %+v", got.Notifications)
	}
	if got.ExecutionQueue.MaxConcurrentTicketsPerEpic != 7 {
		t.Errorf("per-epic = %d", got.ExecutionQueue.MaxConcurrentTicketsPerEpic)
	}
	if global.Agents.Claude.Model == "opus" || global.ExecutionQueue.MaxConcurrentTicketsPerEpic == 7 {
		t.Error("global config was mutated")
	}
}
