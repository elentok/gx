package codexsession

import (
	"slices"
	"testing"
)

func TestChildGate(t *testing.T) {
	t.Parallel()

	at := func(n int) *int { return &n }
	ordinals := []*int{nil, at(1), nil, at(5), nil, at(2)}

	for _, tc := range []struct {
		name string
		gate *childGate
		want []bool
	}{
		{name: "nil gate admits everything", gate: nil, want: []bool{true, true, true, true, true, true}},
		{name: "child gate admits all from the start on", gate: newChildGate(3), want: []bool{false, false, false, true, true, true}},
		{name: "start 0 still skips ordinal-less lines", gate: newChildGate(0), want: []bool{false, true, true, true, true, true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []bool
			for _, o := range ordinals {
				got = append(got, tc.gate.admit(o))
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("admitted = %v, want %v", got, tc.want)
			}
		})
	}
}
