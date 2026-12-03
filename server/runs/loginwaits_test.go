package runs_test

import (
	"slices"
	"testing"

	"github.com/elentok/gx/server/runs"
)

func TestLoginWaitsKeepsAnAddressUntilItsLastWaiterIsDone(t *testing.T) {
	t.Parallel()
	var w runs.LoginWaits
	active := true
	first := w.Add("p:e/01", func() bool { return false })
	second := w.Add("p:e/01", func() bool { return active })

	first()
	if !w.Has("p:e/01") || !slices.Equal(w.List(), []string{"p:e/01"}) {
		t.Fatalf("with one waiter left: Has = %v, List = %q", w.Has("p:e/01"), w.List())
	}
	active = false
	if w.Has("p:e/01") {
		t.Error("Has = true with no active waiter")
	}
	second()
	if got := w.List(); len(got) != 0 {
		t.Errorf("List after the last done = %q", got)
	}
}
