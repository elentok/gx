package holder

import (
	"fmt"
	"slices"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/elentok/gx/agentrunner/screen"
)

func TestFrameHubScroll_StaysPutAcrossUnflushedOutput(t *testing.T) {
	// No pacing timer may draw between a step and its check.
	SetFramePacing(t, 0, 0)
	scr := screen.NewScreen(20, 10)
	t.Cleanup(func() { _ = scr.Close() })
	f := newFrameHub(scr, 20, 10, nil)
	next := 0
	write := func(n int) {
		for range n {
			_, _ = fmt.Fprintf(scr, "L%03d\r\n", next)
			next++
		}
	}
	write(30)
	c, _ := f.subscribe()
	t.Cleanup(func() { f.unsubscribe(c) })

	// draw returns the frame c is owed, ignoring the pacing.
	draw := func() Frame {
		t.Helper()
		f.keyed(c)
		select {
		case frame := <-c.slot:
			return frame
		default:
			t.Fatal("no frame")
			return Frame{}
		}
	}
	text := func(frame Frame) []string {
		var rows []string
		for _, r := range frame.Rows {
			rows = append(rows, ansi.Strip(r.ANSI))
		}
		return rows
	}
	scroll := func(offset int) {
		t.Helper()
		if err := f.scroll(c, offset); err != nil {
			t.Fatal(err)
		}
	}
	var want []string
	check := func(step string, offset, newLines int) {
		t.Helper()
		frame := draw()
		if frame.ScrollOffset != offset || frame.NewLines != newLines {
			t.Errorf("%s: offset %d, new %d; want %d, %d", step, frame.ScrollOffset, frame.NewLines, offset, newLines)
		}
		if got := text(frame); !slices.Equal(got, want) {
			t.Errorf("%s: rows = %q, want %q", step, got, want)
		}
	}

	write(7)
	scroll(5)
	want = text(draw())
	f.flush()
	check("flush of lines older than the scroll", 5, 0)

	write(3)
	f.flush()
	check("output after the scroll", 8, 3)

	// The slot stays taken, so the flush's frame is drawn only after more
	// output.
	scroll(8)
	write(2)
	f.flush()
	<-c.slot
	write(4)
	check("draw ahead of the flush", 14, 9)
	f.flush()
	f.keyed(c)
	if len(c.slot) != 0 || c.offset != 14 || c.newLines != 9 {
		t.Errorf("flush after the draw: owes a frame %v, offset %d, new %d; want none, 14, 9", len(c.slot) != 0, c.offset, c.newLines)
	}

	write(1)
	scroll(15)
	check("scrolling again before the flush", 15, 10)
}
