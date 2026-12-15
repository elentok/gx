package schedules_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/elentok/gx/server/schedules"
)

func TestShellRuns_RoundTripEveryStatusAndFieldAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	runs := open(t, dir).ShellRuns()
	statuses := []schedules.RunStatus{
		schedules.RunWaiting, schedules.RunRunning, schedules.RunPassed,
		schedules.RunFailed, schedules.RunSkipped, schedules.RunInterrupted,
	}
	code := 3
	want := map[string]schedules.ShellRun{}
	for i, st := range statuses {
		id, err := runs.Create(schedules.ShellRun{Key: key, SetTime: t0.Add(time.Duration(i) * time.Hour), Status: schedules.RunWaiting})
		if err != nil {
			t.Fatal(err)
		}
		start, end := t0.Add(time.Minute), t0.Add(2*time.Minute)
		err = runs.Update(id, func(r *schedules.ShellRun) {
			r.Status, r.Started, r.Finished = st, start, end
			r.ExitCode, r.Reason, r.OutputPath = &code, "why", "schedules/out/"+id+".log"
		})
		if err != nil {
			t.Fatal(err)
		}
		want[id] = schedules.ShellRun{
			ID: id, Key: key, SetTime: t0.Add(time.Duration(i) * time.Hour), Status: st,
			Started: start, Finished: end, ExitCode: &code, Reason: "why", OutputPath: "schedules/out/" + id + ".log",
		}
	}
	for _, r := range open(t, dir).ShellRuns().Recent(key, 10) {
		if !reflect.DeepEqual(r, want[r.ID]) {
			t.Errorf("record %s = %+v, want %+v", r.ID, r, want[r.ID])
		}
		delete(want, r.ID)
	}
	if len(want) != 0 {
		t.Errorf("records missing after reopen: %v", want)
	}
}

func TestShellRuns_RecentNewestFirstAndLimited(t *testing.T) {
	runs := open(t, t.TempDir()).ShellRuns()
	for i := range 3 {
		if _, err := runs.Create(schedules.ShellRun{Key: key, SetTime: t0.Add(time.Duration(i) * time.Hour), Status: schedules.RunPassed}); err != nil {
			t.Fatal(err)
		}
	}
	got := runs.Recent(key, 2)
	if len(got) != 2 || !got[0].SetTime.Equal(t0.Add(2*time.Hour)) || !got[1].SetTime.Equal(t0.Add(time.Hour)) {
		t.Errorf("Recent(2) = %+v", got)
	}
}

func TestShellRuns_KeepTenEndedPlusEveryActive(t *testing.T) {
	runs := open(t, t.TempDir()).ShellRuns()
	waiting, err := runs.Create(schedules.ShellRun{Key: key, SetTime: t0, Status: schedules.RunWaiting})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 15 {
		if _, err := runs.Create(schedules.ShellRun{Key: key, SetTime: t0.Add(time.Duration(i+1) * time.Hour), Status: schedules.RunPassed}); err != nil {
			t.Fatal(err)
		}
	}
	got := runs.Recent(key, 100)
	if len(got) != 11 {
		t.Fatalf("kept %d records, want 10 ended + 1 active", len(got))
	}
	if !got[0].SetTime.Equal(t0.Add(15 * time.Hour)) {
		t.Errorf("newest = %v", got[0].SetTime)
	}
	if act := runs.Active(); len(act) != 1 || act[0].ID != waiting {
		t.Errorf("Active() = %+v, want the old waiting run", act)
	}
}

func TestShellRuns_ActiveListsOnlyWaitingAndRunning(t *testing.T) {
	runs := open(t, t.TempDir()).ShellRuns()
	other := schedules.Key{Project: "gx", Slug: "other"}
	mk := func(k schedules.Key, st schedules.RunStatus) string {
		id, err := runs.Create(schedules.ShellRun{Key: k, SetTime: t0, Status: st})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	w, r := mk(key, schedules.RunWaiting), mk(other, schedules.RunRunning)
	mk(key, schedules.RunPassed)
	mk(key, schedules.RunFailed)
	ids := map[string]bool{}
	for _, a := range runs.Active() {
		ids[a.ID] = true
	}
	if len(ids) != 2 || !ids[w] || !ids[r] {
		t.Errorf("Active() ids = %v, want %s and %s", ids, w, r)
	}
}

func TestShellRuns_DeleteDropsOnlyThatSchedulesRecords(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	other := schedules.Key{Project: "gx", Slug: "other"}
	for _, k := range []schedules.Key{key, other} {
		if _, err := s.ShellRuns().Create(schedules.ShellRun{Key: k, SetTime: t0, Status: schedules.RunPassed}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete(key); err != nil {
		t.Fatal(err)
	}
	s = open(t, dir)
	if got := s.ShellRuns().Recent(key, 10); len(got) != 0 {
		t.Errorf("deleted schedule kept %+v", got)
	}
	if got := s.ShellRuns().Recent(other, 10); len(got) != 1 {
		t.Errorf("other schedule has %d records, want 1", len(got))
	}
	if keys := s.Keys(); len(keys) != 1 || keys[0] != other {
		t.Errorf("Keys() = %v, want only %v", keys, other)
	}
}

func TestShellRuns_UpdateUnknownIDFails(t *testing.T) {
	runs := open(t, t.TempDir()).ShellRuns()
	if err := runs.Update("nope", func(*schedules.ShellRun) {}); err == nil {
		t.Error("Update of an unknown id returned nil")
	}
}
