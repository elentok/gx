package catalog

import (
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/mockreview"
)

func TestMockReview_HoldsAnAddedElementWithItsWords(t *testing.T) {
	differences := mockReviews()["bundle-epic"].Rounds[0].Groups[0].Screens[0].Differences
	if !slices.ContainsFunc(differences, func(d mockreview.Difference) bool {
		return strings.HasSuffix(d.Property, " element") && d.MockValue == "absent" && d.BuiltValue == "Archive all"
	}) {
		t.Errorf("no added element named Archive all in %+v", differences)
	}
}

func TestMockFailedReview_UnopenedScreenHasABuildNote(t *testing.T) {
	t.Parallel()
	screen := mockReviews()["mock-failed"].Rounds[0].Groups[0].Screens[0]

	if !screen.NotOpened || screen.Note == "" {
		t.Errorf("screen = %+v, want a screen that did not open, with a note", screen)
	}
}
