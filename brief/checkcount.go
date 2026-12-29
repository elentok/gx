package brief

import (
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/brief/checkcount"
)

const slowLocation = "slow limit"

// CheckFailures lists what `gx check` counts for its test log: every failure of
// each run, then each test that is only over its slow limit. A run's failures
// come from the brief log it names, so that a trimmed report loses none.
// cleared says that a flaky line removed a failure.
func CheckFailures(data []byte) (failures []Unit, cleared bool) {
	log := checkcount.Split(data, briefLogLineRE.MatchString)
	for i, run := range log.Runs {
		failures = append(failures, runFailures(run, log.Ends[i])...)
	}
	found := len(failures)
	failures = slices.DeleteFunc(failures, func(u Unit) bool { return log.Cleared(u.String()) })
	cleared = len(failures) < found
	failures, counts := collapseUnits(failures)
	var names []string
	for i := range failures {
		failures[i].Count = max(failures[i].Count, counts[i])
		names = append(names, failures[i].String())
	}
	log.Slow(names, func(i int, rest string) {
		if i < 0 {
			failures = append(failures, Unit{Location: slowLocation, Name: rest, Kind: KindTest})
			return
		}
		failures[i].Text = strings.TrimPrefix(failures[i].Text+"\nslow test "+rest, "\n")
	})
	return failures, cleared
}

// runFailures are the failures of one run of a check log, which ends with the
// path of its brief log. The log's own text stands in for a brief log that is
// gone or names no failure.
func runFailures(run []byte, logPath string) []Unit {
	units := ParseCheckLog(run)
	m := briefLogLineRE.FindStringSubmatch(logPath)
	if m == nil || !testFailRE.Match(run) {
		return units
	}
	tool, ok := ToolByName(m[1])
	data, err := os.ReadFile(logPath)
	if !ok || err != nil {
		return units
	}
	o := tool.Parse(data, ExitFail)
	stripANSI(&o)
	if len(o.Failures) == 0 {
		return units
	}
	for i := range o.Failures {
		f := &o.Failures[i]
		f.Tool, f.LogPath = m[1], logPath
		if j := slices.IndexFunc(units, func(u Unit) bool { return u.String() == f.String() }); j >= 0 {
			f.Count, f.HeadLoc = units[j].Count, units[j].HeadLoc
		}
	}
	return o.Failures
}
