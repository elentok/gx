package brief

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/elentok/gx/brief/checkcount"
	"github.com/elentok/gx/brief/failname"
)

var (
	checkSectionRE = regexp.MustCompile(`(?m)^== \S+ ==$`)
	testFailRE     = regexp.MustCompile(`(?m)^FAIL (go-test|vitest|playwright): `)
	reportEndRE    = regexp.MustCompile(`^(\$ |PASS |NO VERDICT |LIST )`)
	// wholeFailureRE matches the heading of a package or build failure, which a
	// trailing (xN) or file:line may follow.
	wholeFailureRE = regexp.MustCompile(`^(package|build) failed( |$)`)
	// headingRE splits a test heading into its name, repeat count and file:line.
	headingRE      = regexp.MustCompile(`^(.*?)(?: \(x(\d+)\))?(?: (\S+\.\w+:\d+))?$`)
	briefLogLineRE = regexp.MustCompile(`^/\S*-(go-test|vitest|playwright)\.log$`) // path line after each brief call
	failedWordRE   = regexp.MustCompile(`(?mi)^FAIL\b|\b[1-9]\d* failed\b`)
	// unhandledHeadRE matches report's heading of a run that failed outside any
	// test; its message lines follow with no location or test name.
	unhandledHeadRE = regexp.MustCompile(`^FAIL vitest: tests passed, (.*unhandled errors?) in \S+$`)
)

// IsCheckLog reports whether data is a `gx check` test.log: the run of several
// brief calls, under `== name ==` headings (full mode) or without (changed).
func IsCheckLog(data []byte) bool {
	return checkSectionRE.Match(data) || testFailRE.Match(data)
}

// SaysFailed reports whether a log says something failed, parsed or not.
func SaysFailed(data []byte) bool {
	return failedWordRE.Match(data)
}

// ParseCheckLog lists the failures a `gx check` test.log names: every test
// under a `FAIL tool:` section (location line, test name indented by two, then
// its text) and every `slow test` limit line. A report's first line ends it.
func ParseCheckLog(data []byte) []Unit {
	return ScanCheckLog(data, func(string, string) {})
}

// ScanCheckLog is ParseCheckLog that also hands every line to visit, with the
// name of the failure it belongs to (empty outside any).
func ScanCheckLog(data []byte, visit func(test, line string)) []Unit {
	var units []Unit
	inFail, unhandled := false, false
	location, tool := "", ""
	sectionStart := 0
	for line := range strings.Lines(string(data)) {
		line = strings.TrimRight(line, "\r\n")
		if briefLogLineRE.MatchString(line) {
			for i := sectionStart; i < len(units); i++ {
				units[i].LogPath = line
			}
			sectionStart = len(units)
			inFail, location = false, ""
			visit("", line)
			continue
		}
		if m := checkcount.SlowLineRE.FindStringSubmatch(line); m != nil {
			units = append(units, Unit{Location: "slow limit", Name: m[1], Kind: KindTest})
			visit(units[len(units)-1].String(), line)
			continue
		}
		owner := ""
		switch {
		case line == "":
		case strings.HasPrefix(line, "== "), reportEndRE.MatchString(line):
			inFail, location = false, ""
		case strings.HasPrefix(line, "FAIL ") && strings.Contains(line, ":"):
			inFail, location = true, ""
			tool, _, _ = strings.Cut(strings.TrimPrefix(line, "FAIL "), ":")
			m := unhandledHeadRE.FindStringSubmatch(line)
			if unhandled = m != nil; unhandled {
				units = append(units, Unit{Name: failname.Unhandled, Text: m[1], Kind: KindTest, Tool: tool})
				owner = units[len(units)-1].String()
			}
		case !inFail:
		case !unhandled && line[0] != ' ':
			location = line
		case !unhandled && strings.HasPrefix(line, "  ") && line[2] != ' ' && location != "":
			u := Unit{Location: location, Name: strings.TrimSpace(line), Kind: KindTest, Tool: tool}
			if m := wholeFailureRE.FindStringSubmatch(u.Name); m != nil {
				u.Name, u.Kind = location, map[string]UnitKind{"package": KindPackageFailed, "build": KindBuildFailed}[m[1]]
			} else if m := headingRE.FindStringSubmatch(u.Name); m != nil {
				u.Name, u.HeadLoc = m[1], m[3]
				u.Count, _ = strconv.Atoi(m[2])
			}
			units = append(units, u)
			owner = u.String()
		case len(units) > 0:
			u := &units[len(units)-1]
			note := strings.TrimSpace(line)
			if names, ok := strings.CutPrefix(note, unfinishedPrefix); ok && u.Kind == KindPackageFailed {
				u.Unfinished = names
			} else if strings.HasPrefix(note, cutOffPrefix) && u.Kind == KindPackageFailed {
				u.CutOff = note
			} else {
				u.Text = strings.TrimPrefix(u.Text+"\n"+strings.TrimSpace(line), "\n")
			}
			owner = u.String()
		}
		visit(owner, line)
	}
	return units
}
