package spec

import (
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
)

// The projects of the env-vars scenario.
const (
	envMain  = "web-app"
	envOther = "other-app"
)

// EnvVarsScenario is the world for seeing what env and arguments each agent
// starts with. Nothing is queued and no session exists. The fake agents append
// each launch to Output.EnvVars.LaunchLog. Auto merge is off, so trunk stays
// where it is between epics. Each clash epic has one open ticket whose work
// conflicts with its epic's feature branch, so queueing it starts a
// merge-conflict agent. The server script (Output.MigrateDir) kills and starts
// the server, and sources its override file.
func EnvVarsScenario() scenario {
	build := func(name string) []ticket { return []ticket{{"01", name, servertest.TicketOpts{}}} }
	behaviour := map[string]string{}
	var epics []epic
	for _, name := range []string{"build-claude", "build-codex", "clash-claude", "clash-codex"} {
		epics = append(epics, epic{envMain, name, build(name)})
	}
	for _, name := range []string{"clash-claude", "clash-codex"} {
		behaviour[envMain+":"+name+"/01"] = agentfake.BehaviourConflict
	}
	epics = append(epics, epic{envMain, "spare", []ticket{{"01", "first", servertest.TicketOpts{}}, {"02", "second", servertest.TicketOpts{}}}})
	epics = append(epics, epic{envOther, "other-build", []ticket{{"01", "first", servertest.TicketOpts{}}, {"02", "second", servertest.TicketOpts{}}}})
	return scenario{
		EnvVars:       true,
		Chat:          true,
		Codex:         true,
		FastPacing:    true,
		ServerControl: true,
		Behaviour:     behaviour,
		Epics:         epics,
		ManualMerge:   []string{envMain, envOther},
		Config: []string{
			`agents.env=["HTTPS_PROXY=http://proxy.corp:3128","NODE_OPTIONS=--max-old-space-size=4096","PATH=${HOME}/.local/bin:${PATH}"]`,
		},
		ProjectExtra: map[string]string{
			envMain: `,"agents":{"env":["NODE_OPTIONS=--max-old-space-size=8192","DATABASE_URL=postgres://localhost/web_dev"]}`,
		},
		Env: []string{agentfake.EnvLogEnv + "=" + RootToken + "/env-launches.jsonl"},
		// The Codex login file lets a Codex Judge start.
		Files:    map[string]string{RootToken + "/home/.codex/auth.json": "{}"},
		Commands: &agentfake.ProbeConfig{Models: modelSwitchModels()},
		Judge: &judgeplay.Config{Text: &judgeplay.TextScripts{
			RecordDir: RootToken + "/judge-records", HookFile: RootToken + "/judge-hook",
		}},
	}
}
