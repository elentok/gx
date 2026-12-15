package metrics

import (
	"fmt"
	"reflect"
	"testing"
)

func TestUsageSnapshot_ReusesFiguresUntilALineIsAdded(t *testing.T) {
	s := &usageState{}
	s.Add([]byte(assistantLine("2026-01-01T00:00:00Z", 100, 10)))

	first := s.Snapshot()
	if again := s.Snapshot(); !reflect.DeepEqual(again, first) {
		t.Fatalf("second Snapshot = %+v, want %+v", again, first)
	}
	if s.reductions != 1 {
		t.Fatalf("reductions after two reads = %d, want 1", s.reductions)
	}

	s.Add([]byte(assistantLine("2026-01-01T00:01:00Z", 300, 20)))
	next := s.Snapshot()
	if next.Peak != 300 || next.Output != 30 {
		t.Fatalf("figures after Add = %+v, want Peak 300 and Output 30", next)
	}
	if s.reductions != 2 {
		t.Fatalf("reductions after Add = %d, want 2", s.reductions)
	}
}

func TestUsageSnapshot_RepeatedMessageReplacesEarlierLine(t *testing.T) {
	const withID = `{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"id":"m1","model":"claude-sonnet-4-5","usage":{"input_tokens":%d,"output_tokens":5}}}` + "\n"
	s := &usageState{}
	s.Add(fmt.Appendf(nil, withID, 100))
	if got := s.Snapshot(); got.Input != 100 {
		t.Fatalf("Input = %d, want 100", got.Input)
	}
	s.Add(fmt.Appendf(nil, withID, 250))
	if got := s.Snapshot(); got.Input != 250 || got.First != 250 {
		t.Fatalf("figures = %+v, want the repeated message to replace the first", got)
	}
}
