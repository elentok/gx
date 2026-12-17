package coreseed

import (
	"maps"
	"strings"

	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
)

// JudgeConfig is cfg with spec.RootToken in each record path replaced by the
// fixture's root, so a scenario can name a record before the root exists.
func JudgeConfig(root string, cfg *judgeplay.Config) *judgeplay.Config {
	if cfg == nil {
		return nil
	}
	out := judgeplay.Config{Scripts: maps.Clone(cfg.Scripts)}
	for addr, s := range out.Scripts {
		s.Record = strings.ReplaceAll(s.Record, spec.RootToken, root)
		out.Scripts[addr] = s
	}
	if cfg.Text != nil {
		text := *cfg.Text
		text.RecordDir = strings.ReplaceAll(text.RecordDir, spec.RootToken, root)
		text.HookFile = strings.ReplaceAll(text.HookFile, spec.RootToken, root)
		out.Text = &text
	}
	return &out
}

// SeedJudges saves the record of each seeded Judge, as a submit does before
// the judge ticket is queued.
func SeedJudges(stateDir string, seeds []spec.JudgeSeed) error {
	records := judges.New(judges.Deps{StateDir: stateDir})
	for _, s := range seeds {
		judge, err := tickets.ParseAddress(s.Judge, tickets.AddressContext{})
		if err != nil {
			return err
		}
		followUp, err := tickets.ParseAddress(s.FollowUp, tickets.AddressContext{})
		if err != nil {
			return err
		}
		if err := records.Create(judge, followUp, ""); err != nil {
			return err
		}
	}
	return nil
}
