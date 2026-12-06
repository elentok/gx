package brief

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// Failures prints every failure of one brief log with its first lines, which
// is what an agent otherwise rebuilds with rg over the JSON. logPath empty
// means the log of the latest failed run in the index. The tool that wrote a
// log comes from the index; a log it does not list is read as go-test output.
// The text is never trimmed. A non-empty test prints only that failure, with
// the command that re-runs it.
// It exits 1 when the log holds failures, 0 when it holds none.
// byFile prints one "count file" line per file instead, largest count first.
func Failures(dataDir, logPath, test string, byFile bool, w io.Writer) int {
	entries, err := ReadIndex(dataDir)
	if err != nil {
		return CantRun(w, err.Error())
	}
	// A log the index does not list keeps the zero entry, but for its tool.
	entry := IndexEntry{Tool: GoTest{}.Name()}
	if logPath == "" {
		for _, e := range slices.Backward(entries) {
			if e.Exit != 0 {
				logPath, entry = e.Log, e
				break
			}
		}
		if logPath == "" {
			return CantRun(w, "no failed brief run in the index")
		}
	} else {
		for _, e := range entries {
			if e.Log == logPath {
				entry = e
			}
		}
	}
	toolName := entry.Tool
	tool, ok := ToolByName(toolName)
	if !ok {
		return CantRun(w, fmt.Sprintf("unknown tool %q for %s", toolName, logPath))
	}
	out, err := os.ReadFile(logPath)
	if err != nil {
		return CantRun(w, err.Error())
	}
	var outcome Outcome
	if IsCheckLog(out) {
		outcome, toolName = Outcome{Failures: ParseCheckLog(out)}, "check"
	} else {
		outcome = tool.Parse(out, ExitFail)
	}
	stripANSI(&outcome)
	failures := outcome.Failures
	if len(failures) == 0 && SaysFailed(out) {
		fmt.Fprintf(w, "failed but no parsed failures in %s\n", logPath)
		for _, l := range tailOf(ansiEscape.ReplaceAll(out, nil), 20) {
			fmt.Fprintln(w, l)
		}
		return ExitFail
	}
	if len(failures) == 0 {
		fmt.Fprintf(w, "no failures in %s\n", logPath)
		return ExitPass
	}
	if test != "" {
		// A test with no exact match names a parent: its failures are the ones under it.
		named := func(u Unit) bool { return u.Name == test || u.String() == test }
		under := func(u Unit) bool {
			return strings.HasPrefix(u.Name, test+"/") || strings.HasPrefix(u.String(), test+"/")
		}
		if i := slices.IndexFunc(failures, named); i >= 0 {
			failures = failures[i : i+1]
		} else if failures = slices.DeleteFunc(slices.Clone(failures), func(u Unit) bool { return !under(u) }); len(failures) == 0 {
			return CantRun(w, fmt.Sprintf("no failure named %q in %s", test, logPath))
		}
	}
	if byFile {
		for _, f := range countByFile(toolName, failures) {
			fmt.Fprintf(w, "%d %s\n", f.count, f.file)
		}
		fmt.Fprintln(w, logPath)
		return ExitFail
	}
	fmt.Fprintf(w, "%d failed (%s)\n", len(failures), toolName)
	renderUnitsText(w, failures, len(failures), "", nil, fullText)
	if test != "" {
		rerun := failures
		if entry.BaseDir != "" {
			rerun = relativeTo(entry.BaseDir, rerun)
		}
		printRerun(w, tool, entry.CDir, entry.BaseArgs, entry.Args, rerun)
	}
	fmt.Fprintln(w, logPath)
	return ExitFail
}

type fileCount struct {
	file  string
	count int
}

// countByFile counts the findings of each file, largest first then by name.
// A biome unit already holds all findings of its file, one per text line;
// any other tool counts one per failing test.
func countByFile(toolName string, failures []Unit) []fileCount {
	counts := map[string]int{}
	for _, u := range failures {
		n := 1
		if toolName == (Biome{}).Name() && u.Text != "" {
			n = strings.Count(u.Text, "\n") + 1
		}
		counts[u.Location] += n
	}
	var out []fileCount
	for f, n := range counts {
		out = append(out, fileCount{f, n})
	}
	slices.SortFunc(out, func(a, b fileCount) int {
		if a.count != b.count {
			return b.count - a.count
		}
		return strings.Compare(a.file, b.file)
	})
	return out
}

// tailOf is the last n lines of out.
func tailOf(out []byte, n int) []string {
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	return lines[max(0, len(lines)-n):]
}

// fullText is the untrimmed text of a failure.
func fullText(u Unit) []string {
	if u.FullText() == "" {
		return nil
	}
	return strings.Split(u.FullText(), "\n")
}
