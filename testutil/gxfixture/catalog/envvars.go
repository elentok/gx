package catalog

import "github.com/elentok/gx/testutil/gxfixture/spec"

func init() {
	// See spec.EnvVarsScenario.
	Scenarios["env-vars"] = spec.EnvVarsScenario()
}
