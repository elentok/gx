package costpersession

import "github.com/elentok/gx/testutil/gxfixture/spec"

// Rest is Live with the rest scenario's Break running at start, so the server
// holds the messages. The Break is seeded at fixture start only, so a restart
// does not bring it back.
func Rest() spec.Scenario {
	sc := Live()
	brk, _ := spec.RestScenario("break")
	sc.Config, sc.Rest = brk.Config, brk.Rest
	return sc
}
