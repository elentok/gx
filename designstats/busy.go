package designstats

import (
	"time"

	"github.com/elentok/gx/codexsession"
)

// BusySeconds is the time between from and to in which the agents of these
// sessions worked, subagents included. Parallel work counts once and a wait for
// the person does not count. A missing Claude transcript reads as no work, so
// the caller checks for it.
func BusySeconds(claudeMains, codexRoots []string, codexHome string, from, to time.Time) (float64, error) {
	var none *Cache
	agents, err := none.readAgents(claudeMains)
	if err != nil {
		return 0, err
	}
	if len(codexRoots) > 0 {
		codex, err := codexTrees(codexHome, codexRoots)
		if err != nil {
			return 0, err
		}
		agents = append(agents, codex...)
	}
	var busy []span
	for _, a := range agents {
		for _, b := range a.busy() {
			busy = append(busy, b.within(span{from, to}))
		}
	}
	return unionSeconds(busy), nil
}

// codexTrees reads the root rollouts and those of every subagent under home
// whose chain of parents leads to one of them.
func codexTrees(home string, roots []string) ([]agent, error) {
	rollouts, err := listRollouts(home)
	if err != nil {
		return nil, err
	}
	rootIDs := map[string]bool{}
	var threads []rollout
	for _, file := range roots {
		meta, err := codexsession.ReadChildMeta(file)
		if err != nil {
			return nil, err
		}
		rootIDs[meta.ID] = meta.ID != ""
		threads = append(threads, rollout{path: file, meta: meta})
	}
	for id, r := range rollouts {
		if root := rootOf(rollouts, id); root != id && rootIDs[root] {
			threads = append(threads, r)
		}
	}
	var agents []agent
	for _, r := range threads {
		a, ok, err := codexAgentOf(r)
		if err != nil {
			return nil, err
		}
		if ok {
			agents = append(agents, a)
		}
	}
	return agents, nil
}
