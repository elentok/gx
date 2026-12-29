package claudeui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner/screen"
)

// The fixtures are claude 2.1.296 screens recorded by the phase 2 map
// (evidence under gx:agent-runner-phase2): *.screen.txt are screen dumps and
// trust-w60.raw is raw PTY output, replayed so an x/vt pin bump that breaks
// the anchors fails here.

func screenFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name+".screen.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return ScreenText(nil, strings.Split(string(b), "\n"))
}

func replayFixture(t *testing.T, name string, cols, rows int) string {
	t.Helper()
	s := replayScreen(t, name, cols, rows)
	return ScreenText(s.ScrollbackTail(100), s.Rows())
}

func replayScreen(t *testing.T, name string, cols, rows int) *screen.Screen {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name+".raw"))
	if err != nil {
		t.Fatal(err)
	}
	s := screen.NewScreen(cols, rows)
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.Write(raw); err != nil {
		t.Fatal(err)
	}
	return s
}

func fixtureRows(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name+".screen.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(string(b), "\n")
}

func TestInputBox(t *testing.T) {
	cases := []struct {
		name string
		rows []string
		want bool
	}{
		{"startup screen with its input box", fixtureRows(t, "startup-w250"), true},
		{"trust dialog", fixtureRows(t, "trust-w160"), false},
		{"permission prompt", fixtureRows(t, "permission-w160"), false},
		{"plan approval", fixtureRows(t, "plan-approval"), false},
		{"blank screen", []string{"", ""}, false},
		{"bare rule", []string{"", strings.Repeat("─", 40), ""}, false},
		{"/help dialog", fixtureRows(t, "inputbox-help_open"), false},
		{"/model dialog", fixtureRows(t, "inputbox-model_open"), false},
		{"idle", fixtureRows(t, "inputbox-idle_empty"), true},
		{"swallowed Enter with a menu", fixtureRows(t, "inputbox-swallowed_after_enter"), true},
		{"running /compact", fixtureRows(t, "inputbox-compact_running"), true},
		{"landed /model", fixtureRows(t, "inputbox-model_landed_empty"), true},
	}
	for _, c := range cases {
		if got := InputBox(c.rows); got != c.want {
			t.Errorf("%s: InputBox = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestInputBoxRows(t *testing.T) {
	rule := strings.Repeat("─", 40)
	cases := []struct {
		name string
		rows []string
		want []string
	}{
		{"idle box", fixtureRows(t, "inputbox-idle_empty"), []string{`❯ Try "refactor <filepath>"`}},
		{"typed draft with its menu", fixtureRows(t, "inputbox-typed_co_menu"), []string{"❯ /co"}},
		{"swallowed Enter", fixtureRows(t, "inputbox-swallowed_after_enter"), []string{"❯ /help"}},
		{"multi-row draft", []string{rule, "❯ first row", "  second row", rule, "  footer"}, []string{"❯ first row", "  second row"}},
		{"running /compact", fixtureRows(t, "inputbox-compact_running"), []string{"❯ "}},
	}
	for _, c := range cases {
		got, ok := InputBoxRows(c.rows)
		if !ok {
			t.Errorf("%s: no box found", c.name)
			continue
		}
		for i := range got {
			// Claude draws a no-break space after the marker.
			got[i] = strings.TrimRight(strings.ReplaceAll(got[i], " ", " "), " ")
		}
		for i := range c.want {
			c.want[i] = strings.TrimRight(c.want[i], " ")
		}
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s: rows = %q, want %q", c.name, got, c.want)
		}
	}
	for _, name := range []string{"inputbox-help_open", "inputbox-model_open"} {
		if rows, ok := InputBoxRows(fixtureRows(t, name)); ok {
			t.Errorf("%s: rows = %q, want no box", name, rows)
		}
	}
}

func TestClassifyStartup(t *testing.T) {
	cases := []struct {
		name string
		text string
		want Startup
	}{
		{"trust dialog at 60 cols, hard-wrapped", replayFixture(t, "trust-w60", 60, 30), StartupTrust},
		{"trust dialog at 160 cols", screenFixture(t, "trust-w160"), StartupTrust},
		{"2.1.358 trust dialog at 160 cols", screenFixture(t, "trust-v2-w160"), StartupTrust},
		{"prompt quoting the 2.1.358 heading", Normalize("❯ reply with: Trust this folder?"), StartupNoSession},
		{"startup banner, no pid file yet", screenFixture(t, "startup-w250"), StartupNoSession},
		{"blank screen", ScreenText(nil, []string{"", ""}), StartupNoSession},
		{"add-dir dialog", Normalize("Adding a new directory:\n/Users/x/Library/pnpm\nThis session hasn't worked here before.\nNo, exit\n❯ Yes, add it"), StartupAddDir},
		{"prompt quoting add-dir anchor", Normalize("❯ reply with: Yes, add it"), StartupNoSession},
		{"prompt quoting one anchor", Normalize("❯ reply with: Yes, I trust this folder"), StartupNoSession},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ClassifyStartup(c.text); got != c.want {
				t.Errorf("ClassifyStartup = %v, want %v\ntext: %q", got, c.want, c.text)
			}
		})
	}
}

func TestTrustKey(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "trust-w160.screen.txt"))
	if err != nil {
		t.Fatal(err)
	}
	recorded := string(b)
	onYes := strings.NewReplacer("❯ No, exit", "  No, exit", "  Yes, I trust", "❯ Yes, I trust").Replace(recorded)
	if onYes == recorded {
		t.Fatal("fixture no longer has the cursor on No, exit")
	}
	cases := []struct {
		name string
		rows string
		want string
	}{
		{"recorded dialog, cursor on No, exit", recorded, "\x1b[B"},
		{"cursor moved to the trust option", onYes, "\r"},
		{"add-dir dialog, cursor on yes", "Adding a new directory:\n  No, exit\n❯ Yes, add it", "\r"},
		{"add-dir dialog, cursor on no", "Adding a new directory:\n❯ No, exit\n  Yes, add it", "\x1b[B"},
		{"no cursor drawn yet", "Quick safety check", "\x1b[B"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := TrustKey(strings.Split(c.rows, "\n")); got != c.want {
				t.Errorf("TrustKey = %q, want %q", got, c.want)
			}
		})
	}
}

func TestMatches(t *testing.T) {
	const proceed = "Do you want to proceed?"
	cases := []struct {
		name   string
		text   string
		anchor string
		want   bool
	}{
		{"recorded permission prompt between dashed borders", screenFixture(t, "permission-w160"), proceed, true},
		{
			"side-bordered dialog wrapped mid-anchor",
			ScreenText(nil, []string{"╭──────────────╮", "│ Do you want │", "│  to proceed? │", "╰──────────────╯"}),
			proceed, true,
		},
		{"gutter before a wrapped reply", ScreenText([]string{"⏺ Lighthouses have"}, []string{"  guided sailors"}), "Lighthouses have guided sailors", true},
		{"anchor whitespace is normalized too", Normalize("a  b"), "a\n b", true},
		{"absent anchor", screenFixture(t, "trust-w160"), proceed, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Matches(c.text, c.anchor); got != c.want {
				t.Errorf("Matches(%q) = %v, want %v\ntext: %q", c.anchor, got, c.want, c.text)
			}
		})
	}
}

// The pty runner's allow is Enter on the selected first option, so it must be
// a "Yes" on every dialog claude reports as a permission prompt.
func TestPermissionPromptsSelectYesFirst(t *testing.T) {
	firstOption := regexp.MustCompile(`❯ 1\. (\S+)`)
	for _, name := range []string{"permission-w160", "plan-approval"} {
		t.Run(name, func(t *testing.T) {
			m := firstOption.FindStringSubmatch(screenFixture(t, name))
			if m == nil || !strings.HasPrefix(m[1], "Yes") {
				t.Fatalf("selected first option = %q, want Yes", m)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	got := Normalize(" Quick safety check: Is this a project you created or one", " you trust?\t(Like", "│ ⏺ x │")
	want := "Quick safety check: Is this a project you created or one you trust? (Like x"
	if got != want {
		t.Errorf("Normalize = %q, want %q", got, want)
	}
}
