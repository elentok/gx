package costfigures

import "testing"

func TestRateTrack_Add(t *testing.T) {
	var r RateTrack
	r.Add(3)
	r.Add(3)
	if !r.Set || r.Mixed || r.Rate != 3 {
		t.Fatalf("one rate: got %+v", r)
	}
	r.Add(5)
	if !r.Mixed {
		t.Fatalf("two rates: got %+v, want Mixed", r)
	}
}

func TestRateTrack_Merge(t *testing.T) {
	a := RateTrack{Set: true, Rate: 2}
	a.Merge(RateTrack{Set: true, Rate: 2})
	if a.Mixed || a.Rate != 2 {
		t.Fatalf("same rate: got %+v", a)
	}
	a.Merge(RateTrack{})
	if a.Mixed {
		t.Fatalf("unset other: got %+v", a)
	}
	a.Merge(RateTrack{Set: true, Rate: 4})
	if !a.Mixed {
		t.Fatalf("different rate: got %+v, want Mixed", a)
	}
}
