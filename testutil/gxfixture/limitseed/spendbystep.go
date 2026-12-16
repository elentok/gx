package limitseed

import (
	"fmt"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tokenledger"
)

// ByStepShape is the spend-page shape whose records sit in every step kind.
const ByStepShape = "by-step"

// byStepSeed is the base readings plus ByStepStore: records are written
// straight into spend.db with their step state (a key, none or old).
func byStepSeed(now time.Time) Seed {
	samples := spendPageSamples(now)
	return Seed{Samples: samples, Report: claudeReport(samples), Store: ByStepStore(now)}
}

// ByStepStore holds one record per kind of the step split, spread over the last
// hour so they fall inside every open window. Each ID is unique and each record
// has its own dollars, so a total can only match if every record is counted.
func ByStepStore(now time.Time) *StoreSeed {
	var records []spendstore.Record
	n := 0
	add := func(harness, root, group, step string) {
		n++
		at := now.Add(-time.Duration(n) * time.Minute)
		records = append(records, spendstore.Record{
			ID: fmt.Sprintf("by-step-%02d", n), Harness: harness, At: at,
			Day: at.Local().Format(time.DateOnly), Root: root, Project: Project, Cwd: "/work/fixture",
			Group: group, Model: "claude-sonnet-4-5", Input: int64(1_000 * n), Output: int64(100 * n),
			Dollars: 0.01 * float64(n), Step: step,
		})
	}
	claude := func(root, group, step string) { add(spendstore.HarnessClaude, root, group, step) }
	codex := func(root, group, step string) { add(spendstore.HarnessCodex, root, group, step) }

	// Design: a chained session reports a step, idles, then reports the next.
	for _, k := range schema.DesignStepKeys {
		claude("design-chain", tokenledger.GroupDesign, k)
	}
	claude("design-chain", tokenledger.GroupDesign, spendstore.StepNone) // after branch/done, before the first report
	claude("design-claim", tokenledger.GroupDesign, schema.KeyClaimCheck)

	// Slice: one record per step, then the Retro and a subagent.
	slice := map[string]string{
		schema.KeyImplementation: tokenledger.GroupQueueImplement, schema.KeyCodeReview: tokenledger.GroupCodeReview,
		schema.KeyCodeReviewFixes: tokenledger.GroupQueueImplement, schema.KeyVerify: tokenledger.GroupQueueVerify,
		schema.KeyVerifyFixes: tokenledger.GroupQueueVerify, schema.KeyMerge: tokenledger.GroupMerge,
		schema.KeyConflictResolution: tokenledger.GroupMerge, schema.KeyCIFix: tokenledger.GroupQueueCIFix,
	}
	for _, k := range schema.SliceStepKeys {
		claude("slice-"+k, slice[k], k)
	}
	claude("slice-retro", tokenledger.GroupOneOff, schema.KeyRetro)
	claude("slice-implementation-sub", tokenledger.GroupQueueImplement, schema.KeyImplementation)

	// Codex: with a step, a stepless Queue, and Other.
	codex("codex-step", tokenledger.GroupQueueImplement, schema.KeyImplementation)
	codex("codex-queue", tokenledger.GroupQueue, spendstore.StepNone)
	codex("codex-other", tokenledger.GroupOther, spendstore.StepNone)

	// No step: Chat, Judge, a non-Retro one-off, Queue PR text, and a Merge and
	// a Code review that never reported one.
	for _, g := range []string{
		tokenledger.GroupChat, tokenledger.GroupJudge, tokenledger.GroupOneOff, tokenledger.GroupQueuePRText,
		tokenledger.GroupMerge, tokenledger.GroupCodeReview,
	} {
		claude("none-"+g, g, spendstore.StepNone)
	}

	// Old: written before steps existed.
	for _, g := range []string{tokenledger.GroupQueueImplement, tokenledger.GroupDesign, tokenledger.GroupChat} {
		claude("old-"+g, g, spendstore.StepOld)
	}
	return &StoreSeed{Records: records}
}
