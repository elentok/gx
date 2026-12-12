package migrations

import (
	"bytes"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tokenledger"
)

func TestRepriceStepRepricesLedgerOnce(t *testing.T) {
	env, state := ledgerFixture(t)
	reg := &Registry{}
	reg.Register(Step{Name: "reprice-claude-costs", Run: repriceClaudeCosts})
	// The ledger step of the same pass has already claimed the no-project
	// transcripts; the reprice needs its own claim.
	env.Pass = &Pass{}
	env.Pass.claimNoProject()

	env.DryRun = true
	if _, _, err := reg.Run(env); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatalf("a run without a ledger created the state dir: %v", err)
	}

	env.Pass = &Pass{}
	env.Pass.claimNoProject()
	testutil.WriteFile(t, state, tokenledger.FileName, `{"rows":[`+
		`{"day":"2026-01-01","project":"","group":"Other","harness":"claude","tokens":505,"dollars":9},`+
		`{"day":"2026-01-01","project":"proj","group":"Queue implement","harness":"claude","tokens":1010,"dollars":9}`+
		`],"seen":{}}`)
	before := ledgerBytes(t, state)

	changes, _, err := reg.Run(env)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || len(changes[0].Notes) != 1 || !strings.Contains(changes[0].Notes[0], "2 buckets would be repriced") {
		t.Errorf("dry run changes = %+v", changes)
	}
	if !bytes.Equal(before, ledgerBytes(t, state)) {
		t.Error("dry run wrote the ledger")
	}

	env.DryRun = false
	env.Pass = &Pass{}
	env.Pass.claimNoProject()
	if _, _, err := reg.Run(env); err != nil {
		t.Fatal(err)
	}
	// claude-sonnet-4-5: $3 per million input tokens, $15 per million output.
	for project, want := range map[string]float64{"": 0.001575, "proj": 0.00315} {
		if r, _ := ledgerRow(t, state, "2026-01-01", project); math.Abs(r.Dollars-want) > 1e-9 {
			t.Errorf("project %q dollars = %v, want %v", project, r.Dollars, want)
		}
	}

	env.Pass = &Pass{}
	changes, _, err = reg.Run(env)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Errorf("second run changes = %+v", changes)
	}
}
