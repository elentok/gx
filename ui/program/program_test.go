package program

import (
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// fpsOf reads the unexported field that tea.WithFPS sets. bubbletea exposes no
// other way to observe the option without running the program.
func fpsOf(p *tea.Program) int64 {
	return reflect.ValueOf(p).Elem().FieldByName("fps").Int()
}

func TestNew_CapsFPS(t *testing.T) {
	t.Parallel()

	if got := fpsOf(New(nil)); got != 15 {
		t.Fatalf("fps = %d, want 15", got)
	}
}

func TestNew_CallerOptionsWin(t *testing.T) {
	t.Parallel()

	if got := fpsOf(New(nil, tea.WithFPS(99))); got != 99 {
		t.Fatalf("fps = %d, want the caller's 99", got)
	}
}
