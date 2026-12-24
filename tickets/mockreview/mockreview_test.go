package mockreview

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/elentok/gx/testutil"
)

// everyRecord has each record type with no field left at its zero value.
func everyRecord() Data {
	screen := Screen{File: "01.html", State: "down", Width: "390"}
	diff := Difference{
		Part: "pill", Property: "border-radius", MockValue: "8px", BuiltValue: "4px",
		MockBox: Box{X: 1, Y: 2, Width: 3, Height: 4}, BuiltBox: Box{X: 5, Y: 6, Width: 7, Height: 8},
		MockPicture: "mock.png", BuiltPicture: "built.png",
	}
	return Data{
		Rounds: []Round{{
			Number: 1,
			Groups: []Group{{ID: "g1", Title: "Corners", Reason: "shared token", Recommendation: "fix",
				Screens: []GroupScreen{{Screen: screen, Differences: []Difference{diff}}}}},
			Answers:      []Answer{{Group: "g1", Screen: &screen, Choice: KeepBuild, Note: "as built"}, {Group: "g1", Choice: FixBuild}},
			ShownRepairs: []string{"r1"},
		}},
		Marks:      []Mark{{Repair: "r1", Choice: UndoRepair}, {Repair: "r2", Choice: KeepRepair}},
		Repairs:    []Repair{{ID: "r1", Title: "Gap", Proofs: []Proof{{Part: "pill", Property: "gap", Proof: "question 1"}}, BeforePicture: "before.png", AfterPicture: "after.png"}},
		FixTickets: []string{"07"},
		Approvals:  []Approval{{Screen: screen, Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue"}},
		Measurements: []Measurement{{
			GroupScreen: GroupScreen{Screen: screen, Differences: []Difference{diff}},
			MockSize:    Size{Width: 390, Height: 800}, BuiltSize: Size{Width: 390, Height: 900},
		}},
	}
}

func TestData_ApproveKeepsOneRecordPerKeptDifference(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	kept := everyRecord().Approvals[0]
	changed := kept
	changed.BuiltValue = "green"
	for _, a := range []Approval{kept, kept, changed} {
		if err := Update(dir, func(d *Data) error { d.Approve(a); return nil }); err != nil {
			t.Fatal(err)
		}
	}

	got, err := Load(dir)

	if want := []Approval{kept, changed}; err != nil || !slices.Equal(got.Approvals, want) {
		t.Errorf("approvals = %+v, %v; want %+v", got.Approvals, err, want)
	}
}

func TestData_SetMeasurement(t *testing.T) {
	record := func(state, property string) Measurement {
		m := Measurement{GroupScreen: GroupScreen{Screen: Screen{File: "01.html", State: state, Width: "390"}}}
		if property != "" {
			m.Differences = []Difference{{Part: "pill", Property: property}}
		}
		return m
	}
	var d Data
	d.SetMeasurement(record("down", "color"))
	d.SetMeasurement(record("up", "color"))
	d.SetMeasurement(record("down", "box"))
	if want := []Measurement{record("down", "box"), record("up", "color")}; !reflect.DeepEqual(d.Measurements, want) {
		t.Errorf("a later run: %+v, want %+v", d.Measurements, want)
	}
	d.SetMeasurement(record("down", ""))
	if want := []Measurement{record("up", "color")}; !reflect.DeepEqual(d.Measurements, want) {
		t.Errorf("a screen with no difference: %+v, want %+v", d.Measurements, want)
	}
}

func TestUpdate_EveryRecordReadsBack(t *testing.T) {
	epic := t.TempDir()
	want := everyRecord()
	if err := Update(epic, func(d *Data) error { *d = want; return nil }); err != nil {
		t.Fatal(err)
	}
	got, err := Load(epic)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load = %+v\nwant %+v", got, want)
	}
}

func TestLoad_EpicWithNoFilesIsEmpty(t *testing.T) {
	got, err := Load(t.TempDir())
	if err != nil || !reflect.DeepEqual(got, Data{}) {
		t.Errorf("Load = %+v, %v; want empty data", got, err)
	}
}

func TestLoad_BrokenFileIsAnError(t *testing.T) {
	epic := t.TempDir()
	testutil.WriteFile(t, epic, fileName, "{")
	if _, err := Load(epic); err == nil {
		t.Error("Load of a broken file: no error")
	}
}

func TestUpdate_FailedChangeWritesNothing(t *testing.T) {
	epic := t.TempDir()
	refused := errors.New("refused")
	err := Update(epic, func(d *Data) error { d.FixTickets = []string{"07"}; return refused })
	if !errors.Is(err, refused) {
		t.Errorf("Update = %v, want the change's error", err)
	}
	if got, _ := Load(epic); got.FixTickets != nil {
		t.Errorf("FixTickets = %v, want nothing written", got.FixTickets)
	}
}

func TestUpdate_ConcurrentUpdatesBothSurvive(t *testing.T) {
	epic := t.TempDir()
	var want []string
	var wg sync.WaitGroup
	for i := range 8 {
		id := strconv.Itoa(i)
		want = append(want, id)
		wg.Go(func() {
			if err := Update(epic, func(d *Data) error { d.FixTickets = append(d.FixTickets, id); return nil }); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	got, err := Load(epic)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got.FixTickets)
	if !slices.Equal(got.FixTickets, want) {
		t.Errorf("FixTickets = %v, want %v", got.FixTickets, want)
	}
}

func TestPicturesDir(t *testing.T) {
	if got, want := PicturesDir("epic"), filepath.Join("epic", "mock-pictures"); got != want {
		t.Errorf("PicturesDir = %q, want %q", got, want)
	}
}
