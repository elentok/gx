package bgtx

import (
	"encoding/json"
	"testing"
	"time"
)

func decode(t *testing.T, line string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestChatTimes_UntimedLineHasNoTimestampKey(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	b := NewLines(now, Paths{})
	addUntimed(b, now, map[string]any{"type": "user"})
	m := decode(t, b.Seed().Lines[0])
	if _, ok := m["timestamp"]; ok {
		t.Fatalf("line has a timestamp: %v", m)
	}
}

func TestChatTimes_DayStartLineIsStampedFromTheDayAndNeverAfterNow(t *testing.T) {
	now := time.Date(2026, 3, 10, 0, 0, 30, 0, time.Local)
	b := NewLines(now, Paths{})
	yesterday := time.Date(2026, 3, 9, 0, 0, 0, 0, time.Local)
	addAt(b, yesterday.Add(time.Hour), map[string]any{"type": "user"})
	addAt(b, now.Add(time.Hour), map[string]any{"type": "user"})
	lines := b.Seed().Lines
	if got, want := decode(t, lines[0])["timestamp"], yesterday.Add(time.Hour).UTC().Format(time.RFC3339Nano); got != want {
		t.Errorf("day-start line timestamp = %v, want %s", got, want)
	}
	if got, want := decode(t, lines[1])["timestamp"], now.UTC().Format(time.RFC3339Nano); got != want {
		t.Errorf("future line timestamp = %v, want it capped at now %s", got, want)
	}
}
