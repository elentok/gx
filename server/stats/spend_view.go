package stats

import (
	"sort"
	"strings"

	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tokenledger"
)

// Keys of step entries that come from old or outside records. Filter values
// are keys, never labels.
const (
	keyOutside   = "outside"
	keyOldQueue  = "old-queue"
	keyOldDesign = "old-design"
	keyGroup     = "group:"
	keyOld       = "old:"
)

// oldQueueGroups are the groups of records written before steps existed that
// the Queue family stood for.
var oldQueueGroups = map[string]bool{
	tokenledger.GroupQueue: true, tokenledger.GroupQueueImplement: true, tokenledger.GroupQueueVerify: true,
	tokenledger.GroupQueueCIFix: true, tokenledger.GroupQueuePRText: true, tokenledger.GroupCodeReview: true,
	tokenledger.GroupMerge: true,
}

// outsideLabel names the records the Codex harness wrote outside gx.
const outsideLabel = "Outside gx"

// isOutsideGx reports whether a record is Codex work outside gx.
func isOutsideGx(harness, group string) bool {
	return harness == spendstore.HarnessCodex && group == tokenledger.GroupOther
}

// spendView is how one read splits and filters records. It collects the entry
// and group lists of every record it sees, filtered or not.
type spendView struct {
	split   string // statsspend.SplitGroup or SplitStep
	group   string // group filter, "" for none
	stepKey string // step filter (a key), "" for none
	entries map[string]string
	steps   map[string]string // step key -> label, whatever the split
	groups  map[string]bool
}

func newSpendView(split, group, stepKey string) *spendView {
	if split != statsspend.SplitStep {
		split = statsspend.SplitGroup
	}
	return &spendView{split: split, group: group, stepKey: stepKey, entries: map[string]string{}, steps: map[string]string{}, groups: map[string]bool{}}
}

// stepEntry is the step key and label of a record.
func stepEntry(harness, group, step string) (key, label string) {
	switch {
	case isOutsideGx(harness, group):
		return keyOutside, outsideLabel
	case step == spendstore.StepOld:
		switch {
		case oldQueueGroups[group]:
			return keyOldQueue, "Queue, no step"
		case group == "Design":
			return keyOldDesign, "Design, no step"
		}
		return keyOld + group, group
	case step == spendstore.StepNone:
		if schema.IsStepLabel(group) {
			return keyGroup + group, group + ", no step"
		}
		return keyGroup + group, group
	}
	if label := schema.StepLabel(step); label != "" {
		return step, label
	}
	return step, step
}

// add notes a record and reports its bar key and whether the filters keep it.
func (v *spendView) add(harness, group, step string) (key string, keep bool) {
	skey, slabel := stepEntry(harness, group, step)
	v.groups[group] = true
	v.steps[skey] = slabel
	label := group
	key = group
	if isOutsideGx(harness, group) {
		label = outsideLabel
	}
	if v.split == statsspend.SplitStep {
		key, label = skey, slabel
	}
	v.entries[key] = label
	keep = (v.group == "" || group == v.group) && (v.stepKey == "" || skey == v.stepKey)
	return key, keep
}

// filterName names the filters for the empty-range text.
func (v *spendView) filterName() string {
	if v.stepKey != "" && v.group == "" {
		if l := v.steps[v.stepKey]; l != "" {
			return l
		}
		if l := schema.StepLabel(v.stepKey); l != "" {
			return l
		}
		return v.stepKey
	}
	return v.group
}

// meta copies the request's params into the read. A read that returns early
// never reaches fill, so the lists start empty rather than nil: the page gets
// [] and not null.
func (v *spendView) meta(out *statsspend.Spend) {
	out.Split, out.Group, out.StepKey = v.split, v.group, v.stepKey
	out.Entries, out.Steps = []statsspend.Entry{}, []statsspend.Entry{}
}

// fill copies the lists into the read.
func (v *spendView) fill(out *statsspend.Spend) {
	for g := range v.groups {
		out.Groups = append(out.Groups, g)
	}
	sort.Strings(out.Groups)
	out.Entries = sortedEntries(v.entries)
	out.Steps = sortedEntries(v.steps)
}

func sortedEntries(m map[string]string) []statsspend.Entry {
	list := []statsspend.Entry{}
	for k, l := range m {
		list = append(list, statsspend.Entry{Key: k, Label: l})
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if la, lb := strings.ToLower(a.Label), strings.ToLower(b.Label); la != lb {
			return la < lb
		}
		return a.Key < b.Key
	})
	return list
}
