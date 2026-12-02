package schema_test

import (
	"testing"

	"github.com/elentok/gx/tickets/schema"
)

func TestResolution_RenderParseRoundTrips(t *testing.T) {
	t.Parallel()
	for _, want := range []schema.Resolution{
		{Reason: "fixed", Note: "landed in abc", Original: "p:follow-ups/1"},
		{Reason: "obsolete"},
		{Reason: "not-worth-it", Note: "- starts with a dash"},
		{Reason: "promoted", Original: "p:follow-ups/2"},
		{Reason: "duplicate", Kept: "p:follow-ups/9", Note: "same bug", Original: "p:follow-ups/1"},
		{Reason: "duplicate", Kept: "p:follow-ups/9", Original: "p:follow-ups/1"},
	} {
		got := schema.ParseResolution("## Resolution\n\n" + want.Render())
		if got != want {
			t.Errorf("parse(render(%+v)) = %+v", want, got)
		}
	}
}
