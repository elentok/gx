package harness_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
)

const (
	rst  = "\x1b[m"
	dim  = "\x1b[2m"
	bold = "\x1b[1m"
	rev  = "\x1b[7m"
	bg   = "\x1b[48;2;30;30;30m"
	rule = dim + "────────────────────────" + rst
)

// plainOf drops the styling, as a text read of the same screen would.
func plainOf(rows []string) []string {
	re := regexp.MustCompile("\x1b\\[[0-9;]*m")
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = re.ReplaceAllString(r, "")
	}
	return out
}

func TestTyping_InputIsEmpty(t *testing.T) {
	tests := []struct {
		name  string
		kind  string
		rows  []string
		want  harness.InputState
		plain bool // also assert the unstyled read of rows is undecided
	}{
		{
			name: "claude placeholder",
			kind: "claude",
			rows: []string{rule, "❯ " + rev + "T" + rst + dim + "ry \"fix the bug\"" + rst, rule, dim + "  ? for shortcuts" + rst},
			want: harness.InputEmpty, plain: true,
		},
		{
			name: "claude bare prompt",
			kind: "claude",
			rows: []string{rule, "❯ " + rev + " " + rst, rule},
			want: harness.InputEmpty, plain: true,
		},
		{
			// Claude draws a no-break space after the marker and the next-prompt
			// suggestion dim, with the terminal cursor rather than a reverse cell.
			name: "claude suggestion after a no-break space",
			kind: "claude",
			rows: []string{rule, "❯\u00a0" + dim + "/clear" + rst, rule},
			want: harness.InputEmpty, plain: true,
		},
		{
			name: "claude draft",
			kind: "claude",
			rows: []string{rule, "❯ fix the bug" + rev + " " + rst, rule, dim + "  ? for shortcuts" + rst},
			want: harness.InputNotEmpty, plain: true,
		},
		{
			name: "claude multi-line draft",
			kind: "claude",
			rows: []string{rule, "❯ first line", "  second line" + rev + " " + rst, rule},
			want: harness.InputNotEmpty, plain: true,
		},
		{
			name: "claude draft starting with a blank line",
			kind: "claude",
			rows: []string{rule, "❯ ", "  second line", rule},
			want: harness.InputNotEmpty, plain: true,
		},
		{
			// A stale table row can sit where the bottom rule belongs.
			name: "claude empty input above a stale table row",
			kind: "claude",
			rows: []string{"", "❯ " + rev + " " + rst, "  ├──────┼──────────┼─────┤", "  ⏵⏵ auto mode on"},
			want: harness.InputEmpty, plain: true,
		},
		{
			name: "claude draft that reads like the placeholder",
			kind: "claude",
			rows: []string{rule, "❯ Try \"fix the bug\"", rule},
			want: harness.InputNotEmpty, plain: true,
		},
		{
			name: "claude scrollback prompt above the live one",
			kind: "claude",
			rows: []string{"❯ earlier prompt", "⏺ done", rule, "❯ " + dim + "Try something" + rst, rule},
			want: harness.InputEmpty, plain: true,
		},
		{
			name: "claude no input box",
			kind: "claude",
			rows: []string{dim + "loading" + rst},
			want: harness.InputUndecided,
		},
		{
			name: "claude header on the input row is undecided",
			kind: "claude",
			rows: []string{rule, "❯ Claude Code v2.1.0", rule},
			want: harness.InputUndecided,
		},
		{
			name: "claude logo on the input row is undecided",
			kind: "claude",
			rows: []string{rule, "❯ ▐▛███▜▌", rule},
			want: harness.InputUndecided,
		},
		{
			name: "claude missing cursor row is undecided",
			kind: "claude",
			rows: []string{rule, dim + "  ? for shortcuts" + rst, "⏺ working"},
			want: harness.InputUndecided,
		},
		{
			name: "claude text elsewhere on screen with an empty composer",
			kind: "claude",
			rows: []string{"Claude Code v2.1.0", "▐▛███▜▌", "⏺ some answer", rule, "❯ " + rev + " " + rst, rule},
			want: harness.InputEmpty, plain: true,
		},
		{
			name: "codex placeholder",
			kind: "codex",
			rows: []string{bold + "›" + rst + " " + rev + "I" + rst + dim + "mprove documentation in @filename" + rst, "", dim + "  gpt-5 · ~/dev" + rst},
			want: harness.InputEmpty, plain: true,
		},
		{
			name: "codex draft",
			kind: "codex",
			rows: []string{bold + "›" + rst + " fix the bug", "", dim + "  gpt-5 · ~/dev" + rst},
			want: harness.InputNotEmpty, plain: true,
		},
		{
			name: "codex multi-line draft",
			kind: "codex",
			rows: []string{bold + "›" + rst + " first line", "  second line", "", dim + "  gpt-5 · ~/dev" + rst},
			want: harness.InputNotEmpty, plain: true,
		},
		{
			// The composer's blank padding rows and the undimmed footer start
			// with spaces, like the rows of a draft.
			name: "codex placeholder above padding and an undimmed footer",
			kind: "codex",
			rows: []string{
				bg + "          " + rst,
				bold + bg + "›" + rst + bg + " " + dim + "Ask Codex to do anything" + rst,
				bg + "          " + rst,
				"  \x1b[38;2;1;2;3mGPT-6.2-Sol low · 54K used" + rst,
				"  ← for agents · ? for shortcuts",
			},
			want: harness.InputEmpty, plain: true,
		},
		{
			name: "codex draft starting with a blank line",
			kind: "codex",
			rows: []string{bold + "›" + rst + " ", "  second line", "", dim + "  gpt-5 · ~/dev" + rst},
			want: harness.InputNotEmpty, plain: true,
		},
		{
			name: "codex unbold marker is not the input",
			kind: "codex",
			rows: []string{"› quoted in the transcript", dim + "  footer" + rst},
			want: harness.InputUndecided,
		},
		{
			name: "claude coloured slash draft",
			kind: "claude",
			rows: []string{rule, "❯ \x1b[38;2;177;185;249m/help" + rst, rule},
			want: harness.InputNotEmpty, plain: true,
		},
		{
			name: "claude draft with truecolor foreground and background",
			kind: "claude",
			rows: []string{rule, "❯ \x1b[38;2;1;2;7m\x1b[48;2;0;22;27mfix" + rst, rule},
			want: harness.InputNotEmpty, plain: true,
		},
		{
			name: "claude draft with 256-colour background",
			kind: "claude",
			rows: []string{rule, "❯ \x1b[48;5;2mfix" + rst, rule},
			want: harness.InputNotEmpty, plain: true,
		},
		{
			name: "claude coloured placeholder that is also dim",
			kind: "claude",
			rows: []string{rule, "❯ " + dim + "\x1b[38;5;246mTry \"fix the bug\"" + rst, rule},
			want: harness.InputEmpty, plain: true,
		},
		{
			name: "claude draft with truncated colour arguments",
			kind: "claude",
			rows: []string{rule, "❯ \x1b[38;2;1mfix" + rst, rule},
			want: harness.InputNotEmpty, plain: true,
		},
	}
	for _, n := range []string{"0", "1", "2", "7", "22", "27"} {
		tests = append(tests, tests[0])
		tests[len(tests)-1].name = "claude draft with 256-colour index " + n
		tests[len(tests)-1].rows = []string{rule, "❯ \x1b[38;5;" + n + "mfix" + rst, rule}
		tests[len(tests)-1].want = harness.InputNotEmpty
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ty, err := harness.LookupTyping(agentKind(tt.kind))
			if err != nil {
				t.Fatal(err)
			}
			if got := ty.InputIsEmpty(tt.rows); got != tt.want {
				t.Errorf("styled: got %v, want %v", got, tt.want)
			}
			if tt.plain {
				if got := ty.InputIsEmpty(plainOf(tt.rows)); got != harness.InputUndecided {
					t.Errorf("unstyled: got %v, want InputUndecided", got)
				}
			}
		})
	}
}

func TestTyping_ClearKey(t *testing.T) {
	for _, kind := range []string{"claude", "codex"} {
		ty, err := harness.LookupTyping(agentKind(kind))
		if err != nil {
			t.Fatal(err)
		}
		if got := ty.ClearKey(); got != "\x15" {
			t.Errorf("%s ClearKey = %q, want Ctrl+U", kind, got)
		}
	}
}

func TestTyping_InterruptKey(t *testing.T) {
	for kind, want := range map[string]string{"claude": "\x03", "codex": "\x1b"} {
		ty, err := harness.LookupTyping(agentKind(kind))
		if err != nil {
			t.Fatal(err)
		}
		if got := ty.InterruptKey(); got != want {
			t.Errorf("%s InterruptKey = %q, want %q", kind, got, want)
		}
	}
}

// vimConfig points claude's config at a temp dir whose .claude.json has mode.
func vimConfig(t *testing.T, mode string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	if mode == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"editorMode":"`+mode+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

// screenIO serves rows[i] on the i-th read (the last one repeats) and records
// the keys pressed. An `i` press advances to the next row set.
type screenIO struct {
	rows  [][]string
	reads int
	keys  []string
}

func (s *screenIO) io() harness.TypingIO {
	return harness.TypingIO{
		Rows: func() ([]string, error) {
			s.reads++
			return s.rows[min(len(s.keys), len(s.rows)-1)], nil
		},
		SendKeys: func(k string) error { s.keys = append(s.keys, k); return nil },
	}
}

var (
	normalRows = []string{rule, "❯ " + rev + " " + rst, rule, dim + "  ? for shortcuts" + rst}
	insertRows = []string{rule, "❯ " + rev + " " + rst, rule, dim + "  -- INSERT --" + rst}
)

func TestClaudeReadyToType_Vim(t *testing.T) {
	tests := []struct {
		name     string
		mode     string
		rows     [][]string
		want     bool
		wantKeys []string
	}{
		{name: "vim in NORMAL presses i then sees INSERT", mode: "vim", rows: [][]string{normalRows, insertRows}, want: true, wantKeys: []string{"i"}},
		{name: "vim already in INSERT presses nothing", mode: "vim", rows: [][]string{insertRows}, want: true},
		{name: "vim never reaching INSERT gives up", mode: "vim", rows: [][]string{normalRows}, want: false, wantKeys: []string{"i"}},
		{name: "marker above the input box is not the footer", mode: "vim", rows: [][]string{{"-- INSERT --", rule, "❯ ", rule}}, want: false, wantKeys: []string{"i"}},
		{name: "normal mode presses nothing", mode: "normal", rows: [][]string{normalRows}, want: true},
		{name: "no editorMode presses nothing", mode: "", rows: [][]string{normalRows}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vimConfig(t, tt.mode)
			ty, _ := harness.LookupTyping(harness.Claude)
			s := &screenIO{rows: tt.rows}
			if got := ty.ReadyToType(s.io()); got != tt.want {
				t.Errorf("ReadyToType = %v, want %v", got, tt.want)
			}
			if !slices.Equal(s.keys, tt.wantKeys) {
				t.Errorf("keys = %q, want %q", s.keys, tt.wantKeys)
			}
		})
	}
}

func TestClaudeReadyToType_ReadsEditorModeEveryCall(t *testing.T) {
	vimConfig(t, "normal")
	ty, _ := harness.LookupTyping(harness.Claude)
	s := &screenIO{rows: [][]string{normalRows}}
	if !ty.ReadyToType(s.io()) || len(s.keys) != 0 {
		t.Fatalf("normal mode: keys = %q", s.keys)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), ".claude.json"), []byte(`{"editorMode":"vim"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s = &screenIO{rows: [][]string{normalRows, insertRows}}
	if !ty.ReadyToType(s.io()) || !slices.Equal(s.keys, []string{"i"}) {
		t.Fatalf("after toggle to vim: keys = %q", s.keys)
	}
}

func TestClaudeReadyToType_SettingsJSONAlsoCounts(t *testing.T) {
	vimConfig(t, "")
	if err := os.WriteFile(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "settings.json"), []byte(`{"editorMode":"vim"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ty, _ := harness.LookupTyping(harness.Claude)
	s := &screenIO{rows: [][]string{normalRows, insertRows}}
	if !ty.ReadyToType(s.io()) || !slices.Equal(s.keys, []string{"i"}) {
		t.Fatalf("keys = %q", s.keys)
	}
}

func inputRows(text, footer string) []string {
	return []string{rule, "❯ " + text + rev + " " + rst, rule, dim + "  " + footer + rst}
}

func TestClaudeReadyToType_ProbeByEffect(t *testing.T) {
	tests := []struct {
		name     string
		rows     [][]string
		want     bool
		wantKeys []string
	}{
		{name: "INSERT without marker: the i that appeared gets one Backspace",
			rows: [][]string{inputRows("", "? for shortcuts"), inputRows("i", "? for shortcuts")},
			want: true, wantKeys: []string{"i", "\x7f"}},
		{name: "INSERT without marker keeps a draft",
			rows: [][]string{inputRows("fix", "? for shortcuts"), inputRows("fixi", "? for shortcuts")},
			want: true, wantKeys: []string{"i", "\x7f"}},
		{name: "NORMAL with a draft: input unchanged, one i",
			rows: [][]string{inputRows("fix", "? for shortcuts"), inputRows("fix", "-- INSERT --")},
			want: true, wantKeys: []string{"i"}},
		{name: "person input after the snapshot: no Backspace, unknown",
			rows: [][]string{inputRows("fix", "? for shortcuts"), inputRows("fix the", "? for shortcuts")},
			want: false, wantKeys: []string{"i"}},
		{name: "no change and no marker: unknown, nothing more pressed",
			rows: [][]string{inputRows("fix", "? for shortcuts")},
			want: false, wantKeys: []string{"i"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vimConfig(t, "vim")
			ty, _ := harness.LookupTyping(harness.Claude)
			s := &screenIO{rows: tt.rows}
			if got := ty.ReadyToType(s.io()); got != tt.want {
				t.Errorf("ReadyToType = %v, want %v", got, tt.want)
			}
			if !slices.Equal(s.keys, tt.wantKeys) {
				t.Errorf("keys = %q, want %q", s.keys, tt.wantKeys)
			}
		})
	}
}

func TestClaudeReadyToType_UnreadableScreenLogsCapture(t *testing.T) {
	vimConfig(t, "vim")
	ty, _ := harness.LookupTyping(harness.Claude)
	var buf bytes.Buffer
	var keys []string
	io := harness.TypingIO{
		Rows:     func() ([]string, error) { return []string{"loading"}, nil },
		SendKeys: func(k string) error { keys = append(keys, k); return nil },
		Log:      slog.New(slog.NewTextHandler(&buf, nil)),
		Caller:   "test",
	}
	if ty.ReadyToType(io) || len(keys) != 0 {
		t.Fatalf("unreadable screen: keys = %q", keys)
	}
	if out := buf.String(); !strings.Contains(out, "caller=test") || !strings.Contains(out, "screen=loading") {
		t.Errorf("log = %q; want caller and screen capture", out)
	}
}

func TestClaudeReadyToType_RecordsIPresses(t *testing.T) {
	vimConfig(t, "vim")
	ty, _ := harness.LookupTyping(harness.Claude)
	s := &screenIO{rows: [][]string{normalRows, insertRows}}
	io := s.io()
	io.Session = "presses"
	if !ty.ReadyToType(io) || ty.InputPresses("presses") != 1 || ty.InputPresses("other") != 0 {
		t.Fatalf("presses = %d", ty.InputPresses("presses"))
	}
}

func TestClaudeReadyToType_LaunchOverrideSkipsUntilToggle(t *testing.T) {
	vimConfig(t, "vim")
	h, _ := harness.Lookup(harness.Claude)
	h.Launch(harness.LaunchOptions{SessionID: "ovr"})
	if !harness.EditorOverrideApplied("ovr") {
		t.Fatal("override not recorded")
	}
	ty, _ := harness.LookupTyping(harness.Claude)
	s := &screenIO{rows: [][]string{normalRows, insertRows}}
	io := s.io()
	io.Session = "ovr"
	if !ty.ReadyToType(io) || len(s.keys) != 0 {
		t.Fatalf("override with person's vim files: keys = %q", s.keys)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "settings.json"), []byte(`{"editorMode":"vim"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !ty.ReadyToType(io) || !slices.Equal(s.keys, []string{"i"}) {
		t.Fatalf("after /config toggle: keys = %q", s.keys)
	}
}

func TestClaudeReadyToType_UnrelatedConfigRewriteIsNotAToggle(t *testing.T) {
	vimConfig(t, "vim")
	h, _ := harness.Lookup(harness.Claude)
	h.Launch(harness.LaunchOptions{SessionID: "rewrite"})
	ty, _ := harness.LookupTyping(harness.Claude)
	s := &screenIO{rows: [][]string{normalRows, insertRows}}
	io := s.io()
	io.Session = "rewrite"
	// Claude rewrites .claude.json all the time; editorMode stays as it was.
	cfg := []byte(`{"editorMode":"vim","numStartups":42}`)
	if err := os.WriteFile(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), ".claude.json"), cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	if !ty.ReadyToType(io) || len(s.keys) != 0 {
		t.Fatalf("unrelated rewrite read as a toggle: keys = %q", s.keys)
	}
}

func TestClaudeReadyToType_NotedOverrideSkipsUntilToggle(t *testing.T) {
	vimConfig(t, "vim")
	harness.NoteEditorOverride("adopted", nil)
	ty, _ := harness.LookupTyping(harness.Claude)
	s := &screenIO{rows: [][]string{normalRows, insertRows}}
	io := s.io()
	io.Session = "adopted"
	if !ty.ReadyToType(io) || len(s.keys) != 0 {
		t.Fatalf("adopted override with person's vim files: keys = %q", s.keys)
	}
}

func TestClaudeReadyToType_OverrideFollowsAConversationIDChange(t *testing.T) {
	vimConfig(t, "vim")
	harness.NoteEditorOverride("conv-old", nil)
	harness.CarryEditorOverride("conv-old", "conv-new")
	ty, _ := harness.LookupTyping(harness.Claude)
	s := &screenIO{rows: [][]string{normalRows, insertRows}}
	io := s.io()
	io.Session = "conv-new"
	if !ty.ReadyToType(io) || len(s.keys) != 0 {
		t.Fatalf("carried override: keys = %q", s.keys)
	}
}

func TestCodexReadyToType_IsANoOp(t *testing.T) {
	vimConfig(t, "vim")
	ty, _ := harness.LookupTyping(harness.Codex)
	s := &screenIO{rows: [][]string{normalRows}}
	if !ty.ReadyToType(s.io()) || len(s.keys) != 0 || s.reads != 0 {
		t.Fatalf("codex touched the screen: keys = %q, reads = %d", s.keys, s.reads)
	}
}

func TestTyping_SubmitKeyAndPasteRule(t *testing.T) {
	tests := []struct {
		name      string
		kind      agentrunner.Kind
		working   bool
		text      string
		wantKey   string
		wantPaste bool
	}{
		{"claude idle", harness.Claude, false, "one\ntwo", "\r", false},
		{"claude working", harness.Claude, true, "one", "\r", false},
		{"codex idle single line", harness.Codex, false, "one", "\r", false},
		{"codex working queues with tab", harness.Codex, true, "one", "\t", false},
		{"codex multi-line pastes", harness.Codex, false, "one\ntwo", "\r", true},
		{"codex working multi-line", harness.Codex, true, "one\ntwo", "\t", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ty, err := harness.LookupTyping(tt.kind)
			if err != nil {
				t.Fatal(err)
			}
			if got := ty.SubmitKey(tt.working); got != tt.wantKey {
				t.Errorf("SubmitKey(%v) = %q, want %q", tt.working, got, tt.wantKey)
			}
			if got := ty.PastesText(tt.text); got != tt.wantPaste {
				t.Errorf("PastesText(%q) = %v, want %v", tt.text, got, tt.wantPaste)
			}
		})
	}
}

func TestLookupTyping_UnknownKindIsAnError(t *testing.T) {
	if _, err := harness.LookupTyping("nope"); err == nil {
		t.Fatal("LookupTyping(nope) succeeded")
	}
}

func agentKind(s string) agentrunner.Kind { return agentrunner.Kind(s) }

// Composer stream fixtures are the byte sequences quoted in
// docs/research/composer-stream-signals.md (branch
// research/composer-stream-signals); the raw capture files were not committed.
const (
	claudeComposerDraw = "\x1b[?2004h\x1b[?2031h\x1b[?1004h\x1b[?1049h\x1b[2J" +
		"────\r\x1b[1B\x1b[39m❯ \x1b[2mTry \"fix lint errors\"\x1b>0q"
	claudeTrustDialog = "\x1b[?2031h\x1b[2G\x1b[38;2;177;185;249m❯ \x1b[4G No, exit\x1b[4G Yes, I trust this folder"
	claudeThemeMenu   = "\x1b[?2031h❯ \x1b[4G ✔ \x1b[6G Auto (match terminal)"
	codexLoadingFrame = "\x1b[?2026h\x1b[?1049h\x1b[1;1H\x1b[JOpenAI Codex (v0.171.0)\x1b[38;1H › Ask Codex to do anything"
	codexIdleReport   = "\x1b]7501;state=idle:app=codex\x1b\\"
)

func TestComposerScanner(t *testing.T) {
	tests := []struct {
		name   string
		kind   agentrunner.Kind
		chunks []string
		want   bool
	}{
		{"claude composer", harness.Claude, []string{claudeComposerDraw}, true},
		{"claude trust dialog", harness.Claude, []string{claudeTrustDialog}, false},
		{"claude theme menu", harness.Claude, []string{claudeThemeMenu}, false},
		{"claude marker split after pointer", harness.Claude, []string{"x❯", " Try"}, true},
		{"claude marker split mid-glyph", harness.Claude, []string{"x\xe2\x9d", "\xaf Try"}, true},
		{"claude marker split mid-nbsp", harness.Claude, []string{"❯\xc2", "\xa0"}, true},
		{"claude menu split across chunks", harness.Claude, []string{"❯", "\x1b[4G No"}, false},
		{"claude stays set after later output", harness.Claude, []string{claudeComposerDraw, "plain repaint"}, true},
		{"codex loading frame is too early", harness.Codex, []string{codexLoadingFrame}, false},
		{"codex idle report", harness.Codex, []string{codexLoadingFrame, codexIdleReport}, true},
		{"codex idle report split", harness.Codex, []string{"\x1b]7501;state=idle:ap", "p=codex\x1b\\"}, true},
		{"codex working report", harness.Codex, []string{"\x1b]7501;state=working:app=codex\x1b\\"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, err := harness.Lookup(tt.kind)
			if err != nil {
				t.Fatal(err)
			}
			s := h.(harness.ComposerScanning).NewComposerScanner()
			seen := false
			for _, c := range tt.chunks {
				seen = s.Feed([]byte(c))
			}
			if seen != tt.want {
				t.Errorf("seen = %v, want %v", seen, tt.want)
			}
		})
	}
}
