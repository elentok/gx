package runlog_test

import (
	"testing"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/runlog"
)

func TestAppendServerEvent_BudgetEventMergesInServerLogNotEpicLog(t *testing.T) {
	store := fixture.EpicScratchDir(t, "epic-a")

	if err := runlog.AppendEvent(store, "epic-a", runlog.Event{Type: string(events.Resumed), Ticket: "01"}); err != nil {
		t.Fatal(err)
	}
	if err := runlog.AppendServerEvent(store, runlog.Event{Type: string(events.BudgetSoftLimitPaused)}); err != nil {
		t.Fatal(err)
	}

	server, ok, err := runlog.ReadServerEvents(store)
	if err != nil || !ok {
		t.Fatalf("ReadServerEvents ok=%v err=%v", ok, err)
	}
	if len(server) != 1 || server[0].Type != string(events.BudgetSoftLimitPaused) {
		t.Fatalf("server log = %+v, want one budget event", server)
	}

	epic, _, err := runlog.ReadEvents(store, "epic-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(epic) != 1 || epic[0].Type != string(events.Resumed) {
		t.Fatalf("epic log = %+v, want only the resumed event", epic)
	}
}

func TestAppendServerEvent_RejectsAddressedEvent(t *testing.T) {
	store := t.TempDir()
	if err := runlog.AppendServerEvent(store, runlog.Event{Type: string(events.Resumed), Ticket: "01"}); err == nil {
		t.Fatal("want error for an event that names a ticket")
	}
	if _, ok, _ := runlog.ReadServerEvents(store); ok {
		t.Fatal("rejected event must not create the server log")
	}
}
