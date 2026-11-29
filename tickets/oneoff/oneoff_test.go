package oneoff

import (
	"testing"

	"github.com/elentok/gx/tickets"
)

func TestIsOneOffEpic_ByNameAndLegacyFile(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"/store/proj/one-offs", true},
		{"/store/proj/one-offs-archived", true},
		{"/store/proj/ordinary", false},
	} {
		if got := IsOneOffEpic(tickets.Epic{Path: tc.path}); got != tc.want {
			t.Errorf("IsOneOffEpic(%s) = %v, want %v", tc.path, got, tc.want)
		}
	}
	legacy := tickets.Epic{Path: "/store/proj/old", Tickets: []tickets.Ticket{{Path: "/store/proj/old/issues/01-one-off.md"}}}
	if !IsOneOffEpic(legacy) {
		t.Error("old single-ticket one-off epic is not detected")
	}
}

func TestRetroKey_RoundTrips(t *testing.T) {
	t.Parallel()
	project, epic, ok := ParseRetroKey(RetroKey("proj", "epic-a"))
	if !ok || project != "proj" || epic != "epic-a" {
		t.Errorf("ParseRetroKey = %q, %q, %v", project, epic, ok)
	}
	for _, unique := range []string{"", "schedule:proj/x", "evolve:noslash"} {
		if _, _, ok := ParseRetroKey(unique); ok {
			t.Errorf("ParseRetroKey(%q) accepts a key that is not a Retro's", unique)
		}
	}
}

func TestUnfinishedRetro_FindsOnlyALiveUnfinishedOne(t *testing.T) {
	t.Parallel()
	retro := func(id, status, epic string) tickets.Ticket {
		return tickets.Ticket{Identifier: id, Status: status, Unique: RetroKey("proj", epic)}
	}
	epics := []tickets.Epic{
		{Name: tickets.ArchivedOneOffsEpic, Tickets: []tickets.Ticket{retro("01", "open", "wanted")}},
		{Name: tickets.OneOffsEpic, Tickets: []tickets.Ticket{
			retro("02", "done", "wanted"),
			retro("03", "cancelled", "wanted"),
			retro("04", "open", "other"),
		}},
	}
	if got, ok := UnfinishedRetro(epics, "proj", "wanted"); ok {
		t.Errorf("UnfinishedRetro = %q, want none", got.Identifier)
	}
	for _, status := range []string{"draft", "open", "claimed", "paused"} {
		epics[1].Tickets = []tickets.Ticket{retro("05", status, "wanted")}
		if got, ok := UnfinishedRetro(epics, "proj", "wanted"); !ok || got.Identifier != "05" {
			t.Errorf("%s: UnfinishedRetro = %q, %v, want 05", status, got.Identifier, ok)
		}
	}
}

func TestEpicAddress(t *testing.T) {
	t.Parallel()
	if got := EpicAddress("p:map/01"); got != "p:map" {
		t.Errorf("EpicAddress = %q, want p:map", got)
	}
}
