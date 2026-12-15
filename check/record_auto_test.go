package check

import "testing"

func TestLastPassingAuto(t *testing.T) {
	pass := func(run string) Record {
		return Record{Run: run, Head: run, Exit: ExitPass, Auto: true, Link: LinkTicket, Epic: "e"}
	}
	plain := pass("plain")
	plain.Auto = false
	failed := pass("failed")
	failed.Exit = ExitFail
	filtered := pass("filtered")
	filtered.KindFilter = "test"
	other := pass("other")
	other.Epic = "x"
	trunk := pass("trunk")
	trunk.Link = LinkTrunk
	recs := []Record{pass("old"), plain, failed, filtered, other, trunk, pass("new")}
	got := LastPassingAuto(recs, "e")
	if len(got) != 2 || got[0].Run != "new" || got[1].Run != "old" {
		t.Errorf("got %+v, want new then old", got)
	}
}
