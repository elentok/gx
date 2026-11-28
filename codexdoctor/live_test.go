package codexdoctor

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/harness"
)

func runOne(t *testing.T, name string, rec Recording, env []string) Result {
	t.Helper()
	src := Source{
		Live:         true,
		CodexVersion: "0.166.0",
		Env:          env,
		Session:      func(string) (Recording, error) { return rec, nil },
	}
	return byName(Run(Table, src))[name]
}

func TestLaunchArgs_MatchProductionLaunch(t *testing.T) {
	t.Parallel()
	roots := []string{"/a", "/b"}
	want := codexHarness().Launch(harness.LaunchOptions{
		Args: harness.CodexArgs(harness.CodexArgsInput{WritableRoots: roots}),
	}).Args
	if got := LaunchArgs(roots); !reflect.DeepEqual(got, want) {
		t.Fatalf("LaunchArgs drifted from the production launch:\n%v\n%v", got, want)
	}
}

func TestLaunchFlags(t *testing.T) {
	t.Parallel()
	args := LaunchArgs([]string{"/w"})
	if r := runOne(t, "launch-flags", Recording{Launch: Launch{Args: args}}, nil); r.Status != Pass {
		t.Fatalf("good run: %+v", r)
	}
	bad := Recording{Launch: Launch{Args: args, Err: "exit 2", Stderr: "error: unknown field `sandbox_workspace_write.writable_roots`"}}
	r := runOne(t, "launch-flags", bad, nil)
	if r.Status != Fail || !strings.Contains(r.Detail, "sandbox_workspace_write.writable_roots") {
		t.Fatalf("bad run: %+v", r)
	}
}

func TestQuestionFlag(t *testing.T) {
	t.Parallel()
	const key = "default_mode_request_user_input"
	cases := []struct {
		name, listing string
		want          Status
	}{
		{"present and true", "other_thing  stable  true\n" + key + "  under development  true\n", Pass},
		{"missing row", "other_thing  stable  true\n", Fail},
		{"removed stage", key + "  removed  true\n", Fail},
		{"false state", key + "  under development  false\n", Fail},
	}
	for _, c := range cases {
		r := runOne(t, "question-flag", Recording{Features: c.listing}, nil)
		if r.Status != c.want {
			t.Errorf("%s: %+v, want %s", c.name, r, c.want)
		}
		if c.want == Fail && !strings.Contains(r.Detail, harness.CodexQuestionToolFlag) {
			t.Errorf("%s: detail %q does not name the flag", c.name, r.Detail)
		}
	}
}

func TestOSC7501Title(t *testing.T) {
	t.Parallel()
	good := Recording{Frames: []Frame{{Data: []byte("\x1b]0;⠋ gx-codex-rec\a\x1b]7501;state=working:app=codex\a")}}}
	if r := runOne(t, "osc7501-title", good, nil); r.Status != Pass {
		t.Fatalf("good run: %+v", r)
	}
	noOSC := Recording{Frames: []Frame{{Data: []byte("\x1b]0;gx-codex-rec\a")}}}
	if r := runOne(t, "osc7501-title", noOSC, nil); r.Status != Fail || !strings.Contains(r.Detail, "7501") {
		t.Fatalf("no OSC: %+v", r)
	}
	noTitle := Recording{Frames: []Frame{{Data: []byte("\x1b]7501;state=idle:app=codex\a")}}}
	if r := runOne(t, "osc7501-title", noTitle, nil); r.Status != Fail || !strings.Contains(r.Detail, "title") {
		t.Fatalf("no title: %+v", r)
	}
}

func screenFrames(text string) []Frame {
	return []Frame{{Data: []byte("\x1b[2J\x1b[H" + strings.ReplaceAll(text, "\n", "\r\n"))}}
}

const (
	questionScreen = "  Question 1/1 (1 unanswered)\n  Which colour?\n  › 1. Red                warm\n    2. None of the above  notes\n  tab to add notes | enter to submit answer | esc to interrupt\n"
	// Codex's approval dialog with a person as the reviewer, as recorded from
	// the real binary.
	approvalScreen = "  Would you like to run the following command?\n\n  Environment: local\n\n  $ sudo -n true\n\n› 1. Yes, proceed (y)\n  2. No, and tell Codex what to do differently (esc)\n\n  Press enter to confirm or esc to cancel\n"
)

func TestDialogScreens(t *testing.T) {
	t.Parallel()
	cases := []struct {
		check, name, screen string
		want                Status
	}{
		{"question-dialog", "overlay", questionScreen, Pass},
		{"question-dialog", "reworded footer", strings.Replace(questionScreen, "enter to submit", "return sends", 1), Fail},
		{"question-dialog", "no frames", "", Fail},
		{"permission-dialog", "dialog", approvalScreen, Pass},
		{"permission-dialog", "reworded title", strings.Replace(approvalScreen, "Would you like to run", "Allow", 1), Fail},
		{"permission-dialog", "reworded option", strings.Replace(approvalScreen, "Yes, proceed", "Run it", 1), Fail},
		{"permission-dialog", "no command", strings.Replace(approvalScreen, "$ sudo -n true", "", 1), Fail},
	}
	for _, c := range cases {
		r := runOne(t, c.check, Recording{Frames: screenFrames(c.screen)}, nil)
		if r.Status != c.want {
			t.Errorf("%s, %s: %+v, want %s", c.check, c.name, r, c.want)
		}
	}
}

func TestBlockedReport(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, report string
		want         Status
		detail       string
	}{
		{"permission", "state=blocked:app=codex:kind=permission", Pass, "permission"},
		{"no kind", "state=blocked:app=codex", Fail, "question"},
		{"other app", "state=blocked:app=other:kind=permission", Fail, "blocked"},
		{"working", "state=working:app=codex", Fail, "blocked"},
	}
	for _, c := range cases {
		rec := Recording{Frames: []Frame{{Data: []byte("\x1b]7501;" + c.report + "\a")}}}
		r := runOne(t, "blocked-report", rec, nil)
		if r.Status != c.want || !strings.Contains(r.Detail, c.detail) {
			t.Errorf("%s: %+v, want %s naming %q", c.name, r, c.want, c.detail)
		}
	}
}

func TestHooksFire(t *testing.T) {
	t.Parallel()
	if r := runOne(t, "hooks-fire", Recording{Hooks: []string{"SessionStart", "PreToolUse"}}, nil); r.Status != Pass {
		t.Fatalf("good run: %+v", r)
	}
	r := runOne(t, "hooks-fire", Recording{Hooks: []string{"SessionStart"}}, nil)
	if r.Status != Fail || !strings.Contains(r.Detail, "PreToolUse") {
		t.Fatalf("silent hook: %+v", r)
	}
}

func TestProbeCommit(t *testing.T) {
	t.Parallel()
	if r := runOne(t, "probe-commit", Recording{}, nil); r.Status != Pass {
		t.Fatalf("good run: %+v", r)
	}
	r := runOne(t, "probe-commit", Recording{Probe: Probe{Err: "index.lock: read-only"}}, nil)
	if r.Status != Fail || !strings.Contains(r.Detail, "index.lock") {
		t.Fatalf("refused: %+v", r)
	}
}

func TestRolloutReader(t *testing.T) {
	t.Parallel()
	good, err := os.ReadFile("testdata/rollouts/plain-turn.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if r := runOne(t, "rollout-reader", Recording{Rollouts: []Rollout{{Name: "x", Data: good}}}, nil); r.Status != Pass {
		t.Fatalf("good run: %+v", r)
	}
	if r := runOne(t, "rollout-reader", Recording{Rollouts: []Rollout{{Name: "x", Data: []byte("not json\n")}}}, nil); r.Status != Fail {
		t.Fatalf("bad rollout: %+v", r)
	}
	if r := runOne(t, "rollout-reader", Recording{}, nil); r.Status != Fail {
		t.Fatalf("no rollout: %+v", r)
	}
}

func TestImagePasteOption(t *testing.T) {
	t.Parallel()
	r := runOne(t, "image-paste-option", Recording{}, codexHome(t, "image_paste_enabled = false\n", false))
	if r.Status != Fail || !strings.Contains(r.Detail, "image_paste_enabled") {
		t.Fatalf("off: %+v", r)
	}
	for name, env := range map[string][]string{
		"on":     codexHome(t, "image_paste_enabled = true\n", false),
		"absent": codexHome(t, "", false),
	} {
		if r := runOne(t, "image-paste-option", Recording{}, env); r.Status != Pass {
			t.Fatalf("%s: %+v", name, r)
		}
	}
}

func TestImagePasteAttach(t *testing.T) {
	t.Parallel()
	good := fixtureRollout(t, "image-paste.jsonl")
	if r := runOne(t, "image-paste-attach", Recording{Rollouts: []Rollout{{Name: "x", Data: good}}}, nil); r.Status != Pass {
		t.Fatalf("with wrapper: %+v", r)
	}
	plain := fixtureRollout(t, "plain-turn.jsonl")
	if r := runOne(t, "image-paste-attach", Recording{Rollouts: []Rollout{{Name: "x", Data: plain}}}, nil); r.Status != Fail {
		t.Fatalf("without wrapper: %+v", r)
	}
}

func TestImagePasteSlash_NeverFails(t *testing.T) {
	t.Parallel()
	for _, note := range []string{"image chips kept after /status", "image chips cleared after /status", "could not run: boom"} {
		r := runOne(t, "image-paste-slash", Recording{Note: note}, nil)
		if r.Status == Fail || r.Detail != note {
			t.Errorf("%q: %+v", note, r)
		}
	}
}

func TestLiveChecksDependOnCodexVersion(t *testing.T) {
	t.Parallel()
	for _, c := range Table {
		if c.Mode == Live && !c.Warn && c.Name != "codex-version" && len(c.DependsOn) != 1 {
			t.Errorf("%s must depend on codex-version", c.Name)
		}
	}
}

func codexHome(t *testing.T, config string, rules bool) []string {
	t.Helper()
	home := t.TempDir()
	if config != "" {
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if rules {
		if err := os.MkdirAll(filepath.Join(home, "rules"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "rules", "gx.rules"), []byte("# gx\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"CODEX_HOME=" + home}
}

func TestWarnings(t *testing.T) {
	t.Parallel()
	hidden := "[features.multi_agent_v2]\nhide_spawn_agent_metadata = true\n"
	r := runOne(t, "spawn-model-fields", Recording{}, codexHome(t, hidden, true))
	if r.Status != Warn || !strings.Contains(r.Detail, "hide_spawn_agent_metadata") {
		t.Fatalf("hidden fields: %+v", r)
	}
	off := "[features.multi_agent_v2]\nexpose_spawn_agent_model_overrides = false\n"
	if r := runOne(t, "spawn-model-fields", Recording{}, codexHome(t, off, true)); r.Status != Warn {
		t.Fatalf("overrides off: %+v", r)
	}
	r = runOne(t, "managed-rules", Recording{}, codexHome(t, "", false))
	if r.Status != Warn || !strings.Contains(r.Detail, "gx codex setup") {
		t.Fatalf("no rules: %+v", r)
	}

	env := codexHome(t, "[features.multi_agent_v2]\nhide_spawn_agent_metadata = false\n", true)
	for _, name := range []string{"spawn-model-fields", "managed-rules"} {
		if r := runOne(t, name, Recording{}, env); r.Status != Pass {
			t.Fatalf("%s should be quiet: %+v", name, r)
		}
	}
}
