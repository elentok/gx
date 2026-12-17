package initiativespec

import (
	"testing"
	"time"
)

func TestImplMergedMeta(t *testing.T) {
	old := "status: open\ncompleted_at: 2026-01-01T10:00:00Z\nmerged_at: 2026-01-01T11:00:00Z\n"
	if got := ImplMergedMeta(time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC)); got != old {
		t.Errorf("old time: got %q, want %q", got, old)
	}
	if implMergedMeta != old {
		t.Errorf("implMergedMeta = %q, want %q", implMergedMeta, old)
	}
	want := "status: open\ncompleted_at: 2026-03-05T08:30:00Z\nmerged_at: 2026-03-05T09:30:00Z\n"
	if got := ImplMergedMeta(time.Date(2026, 3, 5, 9, 30, 0, 0, time.UTC)); got != want {
		t.Errorf("other time: got %q, want %q", got, want)
	}
}
