package notifykind

import (
	"maps"
	"slices"
	"testing"
)

func TestChecked(t *testing.T) {
	defaultsBut := func(off string) []string {
		return slices.DeleteFunc(DefaultIDs(), func(id string) bool { return id == off })
	}
	for name, tc := range map[string]struct {
		raw          string
		ids, unknown []string
	}{
		"list keeps its order":     {`["disk","session-alert"]`, []string{Disk, SessionAlert, CostJump, ClaudeLogin}, nil},
		"empty list":               {`[]`, []string{CostJump, ClaudeLogin}, nil},
		"list with a newer kind":   {`["disk","from-the-future"]`, []string{Disk, CostJump, ClaudeLogin}, []string{"from-the-future"}},
		"null":                     {`null`, nil, nil},
		"missing kinds default":    {`{"disk":false}`, defaultsBut(Disk), nil},
		"object with a newer kind": {`{"disk":false,"from-the-future":true}`, defaultsBut(Disk), []string{"from-the-future"}},
	} {
		ids, unknown, err := Checked([]byte(tc.raw))
		if err != nil || !slices.Equal(ids, tc.ids) || !slices.Equal(unknown, tc.unknown) || (ids == nil) != (tc.ids == nil) {
			t.Errorf("%s: Checked = %v, %v, %v; want %v, %v", name, ids, unknown, err, tc.ids, tc.unknown)
		}
	}
	if _, _, err := Checked([]byte(`"disk"`)); err == nil {
		t.Error("a text value was accepted")
	}
}

func TestSavedKeepsNewerKinds(t *testing.T) {
	for _, previous := range []string{`["from-the-future"]`, `{"from-the-future":true}`} {
		got := Saved([]string{Disk}, []byte(previous))
		want := map[string]bool{"from-the-future": true}
		for _, id := range IDs() {
			want[id] = id == Disk
		}
		if !maps.Equal(got, want) {
			t.Errorf("Saved over %s = %v", previous, got)
		}
	}
}
