package epics

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/tickets"
)

type fakeFollowUps struct {
	list wirelist.FollowUpList
	err  error
}

func (f fakeFollowUps) List(wirelist.FollowUpQuery) (wirelist.FollowUpList, error) {
	return f.list, f.err
}

// followUpsCardDeps is a store with project "proj" whose follow-ups epic holds
// one open follow-up, plus the open epic "ready" with a ticket.
func followUpsCardDeps(t *testing.T, fu wirelist.FollowUpList, open int) Deps {
	t.Helper()
	store := t.TempDir()
	if err := os.MkdirAll(filepath.Join(store, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "proj", "project.json"), []byte(`{"name":"proj"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d := storeEpics(store)
	var fups []tickets.Ticket
	for i := range open {
		fups = append(fups, tickets.Ticket{Number: i + 1, Status: "open", Category: "bug"})
	}
	d.Projects = &fakeProjects{epics: map[string][]tickets.Epic{"proj": {
		{Name: followUpsEpicName, Tickets: fups},
		{Name: "ready", Status: "open", Tickets: []tickets.Ticket{{Number: 1, Status: "open"}}},
	}}}
	d.FollowUps = fakeFollowUps{list: fu}
	return d
}

func followUpsRow(t *testing.T, d Deps) (wire.EpicListRow, bool) {
	t.Helper()
	list, err := New(d).buildCardList()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list.Epics {
		if r.CardKind == wire.CardKindFollowUps {
			return r, true
		}
	}
	return wire.EpicListRow{}, false
}

func TestFollowUpsCard_QuestionAndFailureNeedYou(t *testing.T) {
	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	d := followUpsCardDeps(t, wirelist.FollowUpList{
		Asking: []wirelist.FollowUpRow{{Project: "proj", Since: older.Add(time.Hour)}},
		Failed: []wirelist.FollowUpRow{{Project: "proj", Since: older}},
	}, 2)
	row, ok := followUpsRow(t, d)
	if !ok {
		t.Fatal("no Follow-ups card")
	}
	if row.Section != wire.SectionNeedsYou || row.StatePill != PillNeedsYou {
		t.Errorf("section, pill = %q, %q, want Needs you", row.Section, row.StatePill)
	}
	if row.StepLine != "1 question · 1 failed" {
		t.Errorf("StepLine = %q", row.StepLine)
	}
	if !row.WaitingSince.Equal(older) {
		t.Errorf("WaitingSince = %v, want the oldest Since %v", row.WaitingSince, older)
	}
	if len(row.Actions) != 1 {
		t.Fatalf("actions = %+v, want one", row.Actions)
	}
	a := row.Actions[0]
	if a.Kind != wire.CardActionOpen || a.Label != "Follow-ups" || a.Target != "proj" || a.Link != "#/follow-ups?project=proj" {
		t.Errorf("action = %+v", a)
	}
}

func TestFollowUpsCard_OnlyOneKindOfNeed(t *testing.T) {
	for name, tc := range map[string]struct {
		list wirelist.FollowUpList
		want string
	}{
		"questions": {wirelist.FollowUpList{Asking: []wirelist.FollowUpRow{{Project: "proj"}, {Project: "proj"}}}, "2 questions"},
		"failed":    {wirelist.FollowUpList{Failed: []wirelist.FollowUpRow{{Project: "proj"}}}, "1 failed"},
	} {
		t.Run(name, func(t *testing.T) {
			row, ok := followUpsRow(t, followUpsCardDeps(t, tc.list, 1))
			if !ok || row.StepLine != tc.want || row.Section != wire.SectionNeedsYou {
				t.Fatalf("row = %+v, ok = %v, want StepLine %q in Needs you", row, ok, tc.want)
			}
		})
	}
}

func TestFollowUpsCard_JudgingAndWaitingStayPlain(t *testing.T) {
	row, ok := followUpsRow(t, followUpsCardDeps(t, wirelist.FollowUpList{
		Judging: []wirelist.FollowUpRow{{Project: "proj"}},
		Waiting: []wirelist.FollowUpRow{{Project: "proj"}},
	}, 2))
	if !ok {
		t.Fatal("no Follow-ups card")
	}
	if row.Section != wire.SectionReadyToDesign || row.StatePill != "" || row.StepLine != "" {
		t.Errorf("section, pill, step = %q, %q, %q, want a plain Ready to design card", row.Section, row.StatePill, row.StepLine)
	}
}

func TestFollowUpsCard_AbsentWithoutAnOpenFollowUp(t *testing.T) {
	row, ok := followUpsRow(t, followUpsCardDeps(t, wirelist.FollowUpList{
		Asking: []wirelist.FollowUpRow{{Project: "proj"}},
	}, 0))
	if ok {
		t.Fatalf("card = %+v, want none", row)
	}
}

func TestFollowUpsCard_ReadyEpicShowsItsFollowUpCount(t *testing.T) {
	for want, n := range map[string]int{"1 follow-up": 1, "3 follow-ups": 3} {
		d := followUpsCardDeps(t, wirelist.FollowUpList{
			ReadyEpics: []wirelist.ReadyEpicCount{{Project: "proj", Address: "proj:ready", FollowUps: n}},
		}, 1)
		list, err := New(d).buildCardList()
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range list.Epics {
			if r.Address == "proj:ready" {
				got = append(got, r.Reason)
			}
		}
		if len(got) != 1 || got[0] != want {
			t.Errorf("Reason of the ready epic = %q, want %q", got, want)
		}
	}
}

func TestFollowUpsCard_RebuildsAfterAnEvent(t *testing.T) {
	var seq atomic.Uint64
	fu := &swapFollowUps{}
	d := followUpsCardDeps(t, wirelist.FollowUpList{}, 1)
	d.FollowUps = fu
	d.Seq = seq.Load
	s := New(d)
	card := func() (wire.EpicListRow, bool) {
		list, err := s.cardList()
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range list.Epics {
			if r.CardKind == wire.CardKindFollowUps {
				return r, true
			}
		}
		return wire.EpicListRow{}, false
	}
	if r, _ := card(); r.StatePill != "" {
		t.Fatalf("pill before the judge asks = %q", r.StatePill)
	}
	fu.set(wirelist.FollowUpList{Asking: []wirelist.FollowUpRow{{Project: "proj"}}})
	if r, _ := card(); r.StatePill != "" {
		t.Fatalf("pill with no event = %q, want the cached card", r.StatePill)
	}
	seq.Add(1)
	if r, _ := card(); r.StatePill != PillNeedsYou {
		t.Fatalf("pill after an event = %q, want %q", r.StatePill, PillNeedsYou)
	}
}

// swapFollowUps is a FollowUps whose answer changes between calls.
type swapFollowUps struct {
	v atomic.Pointer[wirelist.FollowUpList]
}

func (f *swapFollowUps) set(l wirelist.FollowUpList) { f.v.Store(&l) }

func (f *swapFollowUps) List(wirelist.FollowUpQuery) (wirelist.FollowUpList, error) {
	if l := f.v.Load(); l != nil {
		return *l, nil
	}
	return wirelist.FollowUpList{}, nil
}
