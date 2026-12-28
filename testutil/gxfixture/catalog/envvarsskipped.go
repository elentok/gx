package catalog

import "github.com/elentok/gx/testutil/gxfixture/spec"

func init() {
	// See spec.EnvVarsScenario.
	Scenarios["env-vars"] = spec.EnvVarsScenario()

	// The env-vars world with a hand-typed global list: HOME is never allowed
	// and DEBUG has no "=". The seed writes config.json directly, so the
	// server's write refusals do not apply.
	sc := spec.EnvVarsScenario()
	sc.Config = []string{`agents.env=["HTTPS_PROXY=http://proxy.corp:3128","HOME=/tmp","DEBUG"]`}
	Scenarios["env-vars-skipped"] = sc

	// The same, with a project pair: HOME is refused in the global list and
	// GX_AGENT is reserved in the main project's own list.
	pj := spec.EnvVarsScenario()
	pj.Config = []string{`agents.env=["HOME=/tmp"]`}
	pj.ProjectExtra = map[string]string{}
	for name := range spec.EnvVarsScenario().ProjectExtra {
		pj.ProjectExtra[name] = `,"agents":{"env":["GX_AGENT=mine"]}`
	}
	Scenarios["env-vars-skipped-project"] = pj
}
