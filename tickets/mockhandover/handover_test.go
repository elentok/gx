package mockhandover

import (
	"strings"
	"testing"
)

func okInput() Input {
	return Input{
		From: "05", To: "07", FromType: "implement", ToType: "implement", ToStatus: "open",
		FromEpic: "p:e", ToEpic: "p:e", BlockedBy: map[string][]string{"07": {"05"}}, ToStates: 1,
	}
}

func TestMockHandOver_Check(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*Input)
		want string // "" means accepted
	}{
		{"valid", func(*Input) {}, ""},
		{"transitive edge", func(in *Input) { in.BlockedBy = map[string][]string{"07": {"06"}, "06": {"05"}} }, ""},
		{"four states after", func(in *Input) { in.ToStates = 3 }, ""},
		{"from verify", func(in *Input) { in.FromType = "verify" }, "the original 05 is a verify ticket"},
		{"to verify", func(in *Input) { in.ToType = "verify" }, "07 is a verify ticket, not an implement ticket"},
		{"to claimed", func(in *Input) { in.ToStatus = "claimed" }, "07 is claimed, not open"},
		{"to paused", func(in *Input) { in.ToStatus = "paused" }, "07 is paused, not open"},
		{"to done", func(in *Input) { in.ToStatus = "done" }, "07 is done, not open"},
		{"no edge", func(in *Input) { in.BlockedBy = nil }, "07 is not blocked by 05: add 05 to the blocked_by of 07"},
		{"other epic", func(in *Input) { in.ToEpic = "p:other" }, "07 is in epic p:other, not p:e"},
		{"five states", func(in *Input) { in.ToStates = 4 }, "07 would list 5 states, over the limit of 4"},
		{"settled", func(in *Input) { in.SettledInFrom = true }, "the state is already settled in 05"},
		{"listed", func(in *Input) { in.ListedInTo = true }, "07 already lists the state"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := okInput()
			c.mod(&in)
			err := Check(in)
			if c.want == "" {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want one holding %q", err, c.want)
			}
		})
	}
}

func TestMockHandOver_BlocksTarget(t *testing.T) {
	edges := map[string][]string{"03": {"02"}, "02": {"01"}, "04": {"03a"}, "03a": nil, "09": {"03"}}
	for _, c := range []struct {
		name     string
		from, to string
		want     bool
	}{
		{"direct", "02", "03", true},
		{"two steps", "01", "03", true},
		{"missing", "03", "02", false},
		{"unrelated", "09", "04", false},
		{"bare token covers the family", "03a", "09", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := BlocksTarget(edges, c.from, c.to); got != c.want {
				t.Fatalf("BlocksTarget(%s, %s) = %v, want %v", c.from, c.to, got, c.want)
			}
		})
	}
}
