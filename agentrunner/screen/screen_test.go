package screen_test

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/screen"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// replays are claude's raw PTY output recorded by the phase 2 map (evidence
// 02-vt), cut just before exit. They gate every x/vt pin bump: a bump that
// changes what gx reads off claude's screen fails here.
var replays = []struct {
	name       string
	cols, rows int
	anchors    []string
	title      string
}{
	{
		name: "w60", cols: 60, rows: 30,
		anchors: []string{"Early towers used open fires"},
		title:   "✳ Lighthouse paragraph writing request",
	},
	{
		name: "w250", cols: 250, rows: 30,
		anchors: []string{
			"Lighthouses have guided sailors along dangerous coastlines",
			"while modern beacons use electric lights",
		},
		title: "✳ Lighthouses paragraph writing request",
	},
	{
		name: "w60-default", cols: 60, rows: 20,
		anchors: []string{"Their bright beams"},
		// claude clears the title on the way out of the main screen.
		title: "",
	},
}

var ws = regexp.MustCompile(`\s+`)

func replay(t *testing.T, name string, cols, rows int) (*screen.Screen, []byte) {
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
	return s, raw
}

func TestScreen_ReplayGolden(t *testing.T) {
	for _, r := range replays {
		t.Run(r.name, func(t *testing.T) {
			s, _ := replay(t, r.name, r.cols, r.rows)
			scrollback, rows := s.ScrollbackTail(1000), s.Rows()
			got := "-- scrollback\n" + strings.Join(scrollback, "\n") + "\n-- screen\n" + strings.Join(rows, "\n") + "\n"

			golden := filepath.Join("testdata", r.name+".golden")
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("replay differs from %s (rerun with -update after checking the diff)\ngot:\n%s", golden, got)
			}

			joined := ws.ReplaceAllString(strings.Join(append(scrollback, rows...), " "), " ")
			for _, a := range r.anchors {
				if !strings.Contains(joined, a) {
					t.Errorf("anchor %q not on screen or in scrollback", a)
				}
			}
		})
	}
}

func TestScreen_ScrollbackTailIsLastN(t *testing.T) {
	s := screen.NewScreen(10, 2)
	t.Cleanup(func() { _ = s.Close() })
	_, _ = s.Write([]byte("a\r\nb\r\nc\r\nd\r\ne"))
	if got := strings.Join(s.ScrollbackTail(2), ","); got != "b,c" {
		t.Errorf("ScrollbackTail(2) = %q, want b,c", got)
	}
	if got := strings.Join(s.Rows(), ","); got != "d,e" {
		t.Errorf("Rows() = %q, want d,e", got)
	}
}

func TestScreen_REPRepeatsThePrecedingCharacter(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"multi-byte after ASCII", "abc\r\n─\x1b[5b", "abc,──────"},
		{"ASCII", "a\x1b[3b", "aaaa"},
		{"default count", "é\x1b[b", "éé"},
		{"wide character", "世\x1b[2b|", "世世世|"},
		{"fills the line, then wraps", "─\x1b[9bx", "──────────,x"},
		{"past the line end", "─\x1b[11b", "──────────,──"},
		{"after a cursor move and styling", "─\r\n\x1b[31m\x1b[2b", "─,──"},
		{"nothing printed yet", "\x1b[3bz", "z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			whole, bytewise := screen.NewScreen(10, 3), screen.NewScreen(10, 3)
			t.Cleanup(func() { _, _ = whole.Close(), bytewise.Close() })
			_, _ = whole.Write([]byte(tt.in))
			for _, b := range []byte(tt.in) {
				_, _ = bytewise.Write([]byte{b})
			}
			for how, s := range map[string]*screen.Screen{"one write": whole, "byte by byte": bytewise} {
				if got := strings.TrimRight(strings.Join(s.Rows(), ","), ","); got != tt.want {
					t.Errorf("Write(%q) %s: Rows() = %q, want %q", tt.in, how, got, tt.want)
				}
			}
		})
	}
}

// Claude Code draws its input box borders as one ─ and a REP.
func TestScreen_REPDrawsAnInputBoxClaudeuiAccepts(t *testing.T) {
	s := screen.NewScreen(20, 5)
	t.Cleanup(func() { _ = s.Close() })
	_, _ = s.Write([]byte("working\r\n─\x1b[19b\r\n❯\u00a0/clear\r\n─\x1b[19b"))
	if box, ok := claudeui.InputBoxRows(s.Rows()); !ok || len(box) != 1 {
		t.Errorf("InputBoxRows(%q) = %q, %v, want the one ❯ row", s.Rows(), box, ok)
	}
}

// Run under -race: the reader goroutine must not touch the emulator after
// Close returns.
func TestScreen_CloseWhileReadingIsRaceFree(t *testing.T) {
	s := screen.NewScreen(10, 2)
	// Cursor-position and device-attribute queries make the emulator reply.
	_, _ = s.Write([]byte("\x1b[6n\x1b[c"))
	if err := s.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("second Close() = %v", err)
	}
}

func TestScreen_Resize(t *testing.T) {
	s := screen.NewScreen(10, 2)
	t.Cleanup(func() { _ = s.Close() })
	s.Resize(20, 3)
	_, _ = s.Write([]byte("0123456789abcdefghij"))
	if got := s.Rows()[0]; got != "0123456789abcdefghij" {
		t.Errorf("row 0 after resize = %q", got)
	}
}

var sgr = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

func TestScreen_StyledRowsKeepColoursOfReplay(t *testing.T) {
	for _, r := range replays {
		t.Run(r.name, func(t *testing.T) {
			s, _ := replay(t, r.name, r.cols, r.rows)
			styled := s.StyledRows()
			if len(styled) != r.rows {
				t.Fatalf("StyledRows() has %d rows, want %d", len(styled), r.rows)
			}
			if !sgr.MatchString(strings.Join(styled, "\n")) {
				t.Error("StyledRows() carries no SGR sequences")
			}
			plain := s.Rows()
			for i, row := range styled {
				got := strings.TrimRight(sgr.ReplaceAllString(row, ""), " ")
				want := ""
				if i < len(plain) {
					want = plain[i]
				}
				if got != want {
					t.Errorf("row %d without styles = %q, want %q", i, got, want)
				}
			}
		})
	}
}

func TestScreen_StyledRowColour(t *testing.T) {
	s := screen.NewScreen(10, 2)
	t.Cleanup(func() { _ = s.Close() })
	_, _ = s.Write([]byte("\x1b[31mred\x1b[0m"))
	if got := s.StyledRows()[0]; !strings.Contains(got, "\x1b[31mred") {
		t.Errorf("StyledRows()[0] = %q, want red SGR", got)
	}
}

func TestScreen_Cursor(t *testing.T) {
	s := screen.NewScreen(10, 4)
	t.Cleanup(func() { _ = s.Close() })
	_, _ = s.Write([]byte("ab\r\ncde"))
	if got, want := s.Cursor(), (screen.Cursor{X: 3, Y: 1, Visible: true}); got != want {
		t.Errorf("Cursor() = %+v, want %+v", got, want)
	}
	_, _ = s.Write([]byte("\x1b[?25l"))
	if s.Cursor().Visible {
		t.Error("Cursor().Visible after DECTCEM reset = true")
	}
	_, _ = s.Write([]byte("\x1b[?25h"))
	if !s.Cursor().Visible {
		t.Error("Cursor().Visible after DECTCEM set = false")
	}
}

func TestScreen_DirtyRowsListOnlyChangedRows(t *testing.T) {
	s := screen.NewScreen(10, 4)
	t.Cleanup(func() { _ = s.Close() })
	_, _ = s.Write([]byte("a\r\nb\r\nc"))
	s.ClearDirty()
	if got := s.DirtyRows(); len(got) != 0 {
		t.Errorf("DirtyRows() after ClearDirty = %v, want none", got)
	}
	_, _ = s.Write([]byte("\x1b[2;1Hx"))
	if got := s.DirtyRows(); !slices.Equal(got, []int{1}) {
		t.Errorf("DirtyRows() = %v, want [1]", got)
	}
}

func TestScreen_DirtyRowsOnReplay(t *testing.T) {
	s, _ := replay(t, "w60", 60, 30)
	s.ClearDirty()
	_, _ = s.Write([]byte("\x1b[5;1Hzz"))
	if got := s.DirtyRows(); !slices.Equal(got, []int{4}) {
		t.Errorf("DirtyRows() = %v, want [4]", got)
	}
}

func TestScreen_AllRowsDirtyAfterResizeAndScreenSwitch(t *testing.T) {
	all := []int{0, 1, 2}
	s := screen.NewScreen(10, 2)
	t.Cleanup(func() { _ = s.Close() })
	s.ClearDirty()
	s.Resize(10, 3)
	if got := s.DirtyRows(); !slices.Equal(got, all) {
		t.Errorf("DirtyRows() after resize = %v, want %v", got, all)
	}
	_, _ = s.Write([]byte("\x1b[?1049h"))
	s.ClearDirty()
	_, _ = s.Write([]byte("\x1b[?1049l"))
	if got := s.DirtyRows(); !slices.Equal(got, all) {
		t.Errorf("DirtyRows() after leaving the alternate screen = %v, want %v", got, all)
	}
}

func TestScreen_ScrollbackCappedAt10000(t *testing.T) {
	s := screen.NewScreen(10, 2)
	t.Cleanup(func() { _ = s.Close() })
	var b strings.Builder
	for i := range 10_100 {
		fmt.Fprintf(&b, "\x1b[3%dm%d\x1b[0m\r\n", i%8, i)
	}
	_, _ = s.Write([]byte(b.String()))
	if got := s.ScrollbackLen(); got != 10_000 {
		t.Fatalf("ScrollbackLen() = %d, want 10000", got)
	}
	last := s.StyledScrollback(s.ScrollbackLen() - 1)
	// The screen still shows 10099 and an empty row.
	if !strings.Contains(last, "10098") || !sgr.MatchString(last) {
		t.Errorf("StyledScrollback(last) = %q, want styled 10098", last)
	}
	if got := s.StyledScrollback(10_000); got != "" {
		t.Errorf("StyledScrollback(out of range) = %q, want empty", got)
	}
	if got := s.Pushed(); got != 10_099 {
		t.Errorf("Pushed() = %d, want 10099, counting the dropped lines", got)
	}
}

func TestScreen_TextLinesStayPutWhileTheScrollbackTrims(t *testing.T) {
	s := screen.NewScreen(10, 2)
	t.Cleanup(func() { _ = s.Close() })
	write := func(from, to int) {
		var b strings.Builder
		for i := from; i < to; i++ {
			fmt.Fprintf(&b, "%d\r\n", i)
		}
		_, _ = s.Write([]byte(b.String()))
	}
	write(0, 10_100)
	if trimmed, n := s.ScrollbackSpan(); trimmed != 99 || n != 10_000 {
		t.Fatalf("ScrollbackSpan() = %d, %d, want 99, 10000", trimmed, n)
	}
	if _, trimmed, _, _ := s.StyledView(0, s.Pushed(), 1); trimmed != 99 {
		t.Errorf("StyledView trimmed = %d, want 99", trimmed)
	}
	if got, want := s.Text(5000, 0, 5001, 4), "5000\n5001"; got != want {
		t.Errorf("Text(5000 → 5001) = %q, want %q", got, want)
	}
	write(10_100, 10_150)
	if got, want := s.Text(5000, 0, 5001, 4), "5000\n5001"; got != want {
		t.Errorf("Text(5000 → 5001) after more output = %q, want %q", got, want)
	}
	if got, want := s.Text(10, 1, 150, 3), "149\n150"; got != want {
		t.Errorf("Text from a trimmed line = %q, want %q, clamped to the oldest retained line", got, want)
	}
}

func TestScreen_StyledViewAndTextSpanScrollbackAndScreen(t *testing.T) {
	s := screen.NewScreen(20, 3)
	t.Cleanup(func() { _ = s.Close() })
	for i := range 6 {
		_, _ = fmt.Fprintf(s, "L%d   x\r\n", i)
	}
	// Scrollback L0-L3, screen L4, L5 and an empty row.
	view := func(offset, since int) (plain []string, scrollMax, pushed int) {
		rows, _, scrollMax, pushed := s.StyledView(offset, since, 4)
		for _, r := range rows {
			plain = append(plain, strings.TrimRight(ansi.Strip(r), " "))
		}
		return plain, scrollMax, pushed
	}
	want := []string{"L2   x", "L3   x", "L4   x", "L5   x"}
	plain, scrollMax, pushed := view(2, 4)
	if scrollMax != 4 || pushed != 4 {
		t.Fatalf("scrollMax, pushed = %d, %d, want 4, 4", scrollMax, pushed)
	}
	if !slices.Equal(plain, want) {
		t.Errorf("StyledView at offset 2 = %q, want %q", plain, want)
	}
	if plain, _, _ := view(99, pushed); plain[0] != "L0   x" {
		t.Errorf("StyledView at offset 99 = %q, want the offset clamped to the oldest line", plain)
	}
	_, _ = fmt.Fprint(s, "L6   x\r\n")
	plain, _, now := view(2, pushed)
	if now != 5 {
		t.Errorf("pushed after one more line = %d, want 5", now)
	}
	if !slices.Equal(plain, want) {
		t.Errorf("StyledView against the older read = %q, want %q", plain, want)
	}

	if got, want := s.Text(3, 1, 4, 4), "3   x\nL4"; got != want {
		t.Errorf("Text(3,1 → 4,4) = %q, want %q", got, want)
	}
	if got, want := s.Text(4, 4, 3, 1), "3   x\nL4"; got != want {
		t.Errorf("Text with start and end swapped = %q, want %q", got, want)
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// written closes the screen so every reply has reached the writer.
func written(t *testing.T, s *screen.Screen, b *syncBuffer) string {
	t.Helper()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestScreen_RepliesGoToWriter(t *testing.T) {
	var out syncBuffer
	s := screen.NewScreenWithReplies(10, 2, &out)
	_, _ = s.Write([]byte("\x1b[c"))
	if got := written(t, s, &out); !strings.HasPrefix(got, "\x1b[?") {
		t.Errorf("reply to device attributes = %q, want a DA1 reply", got)
	}
}

func TestScreen_RepliesWithoutWriterNeverBlock(t *testing.T) {
	s := screen.NewScreen(10, 2)
	t.Cleanup(func() { _ = s.Close() })
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 1000 {
			_, _ = s.Write([]byte("\x1b[c\x1b[6n"))
		}
		s.SendKey(screen.Key{Code: 'a', Text: "a"})
		s.Paste("p")
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("writes with replies blocked")
	}
}

func TestScreen_PasteBracketedOnlyWhenEnabled(t *testing.T) {
	cases := []struct {
		name, modes, want string
	}{
		{"off", "", "hi"},
		{"on", "\x1b[?2004h", "\x1b[200~hi\x1b[201~"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out syncBuffer
			s := screen.NewScreenWithReplies(10, 2, &out)
			_, _ = s.Write([]byte(c.modes))
			s.Paste("hi")
			if got := written(t, s, &out); got != c.want {
				t.Errorf("Paste wrote %q, want %q", got, c.want)
			}
		})
	}
}

func TestScreen_SendKeyFollowsCursorKeyMode(t *testing.T) {
	cases := []struct {
		name, modes, want string
	}{
		{"normal", "", "\x1b[A"},
		{"application", "\x1b[?1h", "\x1bOA"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out syncBuffer
			s := screen.NewScreenWithReplies(10, 2, &out)
			_, _ = s.Write([]byte(c.modes))
			s.SendKey(screen.Key{Code: screen.KeyUp})
			if got := written(t, s, &out); got != c.want {
				t.Errorf("SendKey(up) wrote %q, want %q", got, c.want)
			}
		})
	}
}

func TestScreen_SendKeyTypesShiftedText(t *testing.T) {
	cases := []struct {
		name string
		key  screen.Key
		want string
	}{
		{"shift letter", screen.Key{Code: 'h', Text: "H", Mod: screen.ModShift}, "H"},
		{"caps lock", screen.Key{Code: 'h', Text: "H", Mod: screen.ModCapsLock}, "H"},
		{"alt shift letter", screen.Key{Code: 'h', Text: "H", Mod: screen.ModShift | screen.ModAlt}, "\x1bH"},
		{"ctrl letter", screen.Key{Code: 'c', Mod: screen.ModCtrl}, "\x03"},
		{"plain letter", screen.Key{Code: 'h', Text: "h"}, "h"},
		{"shift enter", screen.Key{Code: screen.KeyEnter, Mod: screen.ModShift}, "\x1b\r"},
		{"plain enter", screen.Key{Code: screen.KeyEnter}, "\r"},
		{"alt left", screen.Key{Code: screen.KeyLeft, Mod: screen.ModAlt}, "\x1b[1;3D"},
		{"alt right", screen.Key{Code: screen.KeyRight, Mod: screen.ModAlt}, "\x1b[1;3C"},
		{"ctrl left", screen.Key{Code: screen.KeyLeft, Mod: screen.ModCtrl}, "\x1b[1;5D"},
		{"shift up", screen.Key{Code: screen.KeyUp, Mod: screen.ModShift}, "\x1b[1;2A"},
		{"plain left", screen.Key{Code: screen.KeyLeft}, "\x1b[D"},
		{"alt b", screen.Key{Code: 'b', Mod: screen.ModAlt}, "\x1bb"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out syncBuffer
			s := screen.NewScreenWithReplies(10, 2, &out)
			s.SendKey(c.key)
			if got := written(t, s, &out); got != c.want {
				t.Errorf("SendKey(%+v) wrote %q, want %q", c.key, got, c.want)
			}
		})
	}
}

func TestTitle_Replay(t *testing.T) {
	for _, r := range replays {
		t.Run(r.name, func(t *testing.T) {
			_, raw := replay(t, r.name, r.cols, r.rows)
			if got, ok := screen.Title(raw); !ok || got != r.title {
				t.Errorf("Title() = %q, %v; want %q", got, ok, r.title)
			}
		})
	}
}

func TestTitle(t *testing.T) {
	cases := []struct {
		name, raw, want string
		ok              bool
	}{
		{"BEL terminator", "\x1b]0;✳ Claude Code\x07", "✳ Claude Code", true},
		{"ST terminator", "\x1b]0;◐ Working\x1b\\", "◐ Working", true},
		{"last wins", "\x1b]0;one\x07text\x1b]0;two\x07", "two", true},
		{"unterminated last falls back", "\x1b]0;one\x07\x1b]0;tw", "one", true},
		{"empty title", "\x1b]0;\x07", "", true},
		{"none", "plain \x1b]2;other\x07", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, ok := screen.Title([]byte(c.raw)); got != c.want || ok != c.ok {
				t.Errorf("Title(%q) = %q, %v; want %q, %v", c.raw, got, ok, c.want, c.ok)
			}
		})
	}
}

func TestScreen_SendWheelFollowsMouseModes(t *testing.T) {
	cases := []struct {
		name, modes string
		reporting   bool
		want        string
	}{
		{"off", "", false, ""},
		{"x10", "\x1b[?1000h", true, "\x1b[M`!!"},
		{"sgr", "\x1b[?1000h\x1b[?1006h", true, "\x1b[<64;1;1M"},
		{"turned off", "\x1b[?1000h\x1b[?1000l", false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out syncBuffer
			s := screen.NewScreenWithReplies(10, 2, &out)
			_, _ = s.Write([]byte(c.modes))
			if got := s.MouseReporting(); got != c.reporting {
				t.Errorf("MouseReporting() = %v, want %v", got, c.reporting)
			}
			s.SendWheel(0, 0, false)
			if got := written(t, s, &out); got != c.want {
				t.Errorf("SendWheel(up) wrote %q, want %q", got, c.want)
			}
		})
	}
}

func TestScreen_SendMouseFollowsMouseModes(t *testing.T) {
	cases := []struct {
		name, modes string
		kind        screen.MouseKind
		want        string
	}{
		{"off", "", screen.MousePress, ""},
		{"sgr press", "\x1b[?1000h\x1b[?1006h", screen.MousePress, "\x1b[<0;3;2M"},
		{"sgr release", "\x1b[?1000h\x1b[?1006h", screen.MouseRelease, "\x1b[<0;3;2m"},
		{"sgr drag", "\x1b[?1002h\x1b[?1006h", screen.MouseDrag, "\x1b[<32;3;2M"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out syncBuffer
			s := screen.NewScreenWithReplies(10, 3, &out)
			_, _ = s.Write([]byte(c.modes))
			s.SendMouse(2, 1, c.kind, 0)
			if got := written(t, s, &out); got != c.want {
				t.Errorf("SendMouse wrote %q, want %q", got, c.want)
			}
		})
	}
}

func TestScreen_HeldInputWaitsForReleaseButRepliesDoNot(t *testing.T) {
	var out syncBuffer
	s := screen.NewScreenWithReplies(10, 2, &out)
	s.HoldInput()
	s.SendKey(screen.Key{Code: 'a', Text: "a"})
	s.Paste("p")
	_, _ = s.Write([]byte("\x1b[c"))
	s.SendKey(screen.Key{Code: 'b', Text: "b"})
	s.ReleaseInput()
	got := written(t, s, &out)
	if !strings.HasPrefix(got, "\x1b[?") || !strings.HasSuffix(got, "apb") {
		t.Errorf("written = %q; want the DA1 reply first, then the held input in order", got)
	}
}

func TestScreen_BracketedPasteFollowsMode(t *testing.T) {
	s := screen.NewScreen(10, 2)
	t.Cleanup(func() { _ = s.Close() })
	if s.BracketedPaste() {
		t.Error("BracketedPaste() = true before the child turned it on")
	}
	_, _ = s.Write([]byte("\x1b[?2004h"))
	if !s.BracketedPaste() {
		t.Error("BracketedPaste() = false after ?2004h")
	}
	_, _ = s.Write([]byte("\x1b[?2004l"))
	if s.BracketedPaste() {
		t.Error("BracketedPaste() = true after ?2004l")
	}
}
