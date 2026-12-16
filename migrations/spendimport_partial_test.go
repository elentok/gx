package migrations

import (
	"fmt"
	"testing"
	"time"

	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"
)

// A day that holds a response with a request ID and one without stays partial:
// the response with an identity does not make the day observed.
func TestSpendImport_PartialDayWithUsageStaysPartial(t *testing.T) {
	env, _ := ledgerFixture(t)
	at := time.Now().AddDate(0, 0, -5)
	noon := time.Date(at.Year(), at.Month(), at.Day(), 12, 0, 0, 0, time.Local).UTC().Format(time.RFC3339)
	noRequest := fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":"msg_none","model":"claude-sonnet-4-5","usage":{"input_tokens":7,"output_tokens":1}}}`+"\n", noon)
	writeLedgerTranscript(t, env.Dirs, "partial", ledgerTurn(noon, 300, 3), noRequest)
	if err := runSpendImport(t, env); err != nil {
		t.Fatal(err)
	}
	day := at.Format(tokenledger.DayLayout)
	cov, err := spendcollect.Coverage(openSpend(t, env), day, day)
	if err != nil {
		t.Fatal(err)
	}
	if len(cov) != 1 || cov[0].Claude != spendstore.CoveragePartial {
		t.Errorf("claude coverage on %s = %+v, want partial", day, cov)
	}
}
