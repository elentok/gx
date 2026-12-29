package mocklist

import (
	"slices"
	"testing"
)

func TestUncovered(t *testing.T) {
	t.Parallel()
	const (
		wrapped    = "- `01.html`,\n  `open-stopped`, 1280px."
		backticked = "- `01.html`, `closed` · 390px."
		missed     = "- `01.html`, idle, 390px."
	)
	section := Marker + "\n\nEach line has one mock.\n\n" +
		wrapped + "\n" + backticked + "\n" + missed + "\n\nNew scenarios to write:\n\n- a fixture shape"

	got := Uncovered(section, []string{"open-stopped", "closed"})

	if want := []string{missed}; !slices.Equal(got, want) {
		t.Errorf("uncovered = %q, want %q", got, want)
	}
}
