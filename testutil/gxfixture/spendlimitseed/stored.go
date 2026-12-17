package spendlimitseed

import (
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
)

// Stored is what a scenario keeps on disk before the server starts for the
// gateway spend period: the sample history, the Claude and Codex records and,
// when Limit is set, the stored limit block.
type Stored struct {
	Samples []spendlimit.Sample
	Records limitseed.Seed
	Limit   *spendlimit.Limit
}

// SeedStored writes the stored data: the samples under stateDir, the records
// under root/home, and Limit through the store's Apply, received at now. A
// nil Limit leaves the limit to the server's own read.
func SeedStored(stateDir, root string, st Stored, now time.Time) error {
	if st.Samples != nil {
		if err := spendlimit.SeedHistory(stateDir, st.Samples); err != nil {
			return err
		}
	}
	home := filepath.Join(root, "home")
	if st.Records.Claude != nil {
		if err := st.Records.Claude.Seed(home, stateDir); err != nil {
			return err
		}
	}
	if st.Records.Codex != nil {
		if err := st.Records.Codex.Seed(filepath.Join(home, ".codex")); err != nil {
			return err
		}
	}
	if st.Limit == nil {
		return nil
	}
	_, err := spendlimit.OpenStore(stateDir).Apply(st.Limit, now.Unix())
	return err
}

// SeedGateway seeds a scenario's GatewaySpend at now; a nil function seeds nothing.
func SeedGateway(stateDir, root string, spend func(now time.Time) Stored, now time.Time) error {
	if spend == nil {
		return nil
	}
	return SeedStored(stateDir, root, spend(now), now)
}

// shapeStored is the stored data of a shape of the spend-limit scenario.
func shapeStored(shape string, now time.Time) Stored {
	if g, ok := gateways[shape]; ok {
		var st Stored
		if g.samples != nil {
			st.Samples = g.samples(now)
		}
		if g.records != nil {
			st.Records = g.records(now)
		}
		return st
	}
	if shape == HistoryShape || shape == NoPeriodShape {
		return Stored{Samples: historySamples(shape, now)}
	}
	return Stored{}
}
