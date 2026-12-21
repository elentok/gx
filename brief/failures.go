package brief

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/brief/namesel"
)

// Failures prints every failure of one brief log, untrimmed. An empty logPath
// means the latest failed run in the index. The index names the tool that wrote
// a log; an unlisted log is read as go-test output. A non-empty test prints
// only that failure, with the command that re-runs it. byFile prints one
// "count file" line per file instead, largest count first. It exits 1 when the
// log holds failures, 0 when none.
func Failures(dataDir, logPath, test string, byFile bool, w io.Writer) int {
	// A log the index does not list keeps the zero entry, but for its tool.
	entry, found, err := LastIndexEntry(dataDir, func(e IndexEntry) bool {
		if logPath == "" {
			return e.Exit != 0
		}
		return e.Log == logPath
	})
	if err != nil {
		return CantRun(w, err.Error())
	}
	if !found {
		entry = IndexEntry{Tool: GoTest{}.Name()}
	}
	if logPath == "" {
		if logPath = entry.Log; logPath == "" {
			return CantRun(w, "no failed brief run in the index")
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
		items := make([]namesel.Item, len(failures))
		for i, u := range failures {
			items[i] = namesel.Item{Location: u.Location, Name: u.Name, Qualified: u.String()}
		}
		idx, ambiguous := namesel.Select(items, test)
		var found []Unit
		for _, i := range idx {
			found = append(found, failures[i])
		}
		if len(found) == 0 || ambiguous { // list the matches, or every name
			msg := fmt.Sprintf("no failure named %q in %s", test, logPath)
			if ambiguous {
				msg = fmt.Sprintf("%q matches several failures in %s", test, logPath)
			} else {
				found = failures
			}
			code := CantRun(w, msg)
			listNames(w, found)
			return code
		}
		failures = found
		if toolName == "check" {
			failures = withFullText(failures)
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
	renderUnitsText(w, failures, renderOpts{maxFull: len(failures), text: fullText})
	if test != "" {
		rerun := failures
		if entry.BaseDir != "" {
			rerun = relativeTo(entry.BaseDir, rerun)
		}
		if toolName == "check" {
			printCheckReruns(w, rerun)
		} else {
			printRerun(w, tool, entry.CDir, entry.BaseArgs, entry.Args, rerun)
		}
	}
	fmt.Fprintln(w, logPath)
	return ExitFail
}

// withFullText takes each failure's untrimmed text from its per-tool brief log, if it still exists.
func withFullText(failures []Unit) []Unit {
	out := slices.Clone(failures)
	for i, u := range out {
		tool, ok := ToolByName(u.Tool)
		data, err := os.ReadFile(u.LogPath)
		if !ok || err != nil {
			continue
		}
		o := tool.Parse(data, ExitFail)
		stripANSI(&o)
		for _, f := range o.Failures {
			if f.Location == u.Location && f.Name == u.Name && f.Kind == u.Kind {
				f.Tool, f.Count, f.HeadLoc = u.Tool, u.Count, u.HeadLoc
				out[i] = f
				break
			}
		}
	}
	return out
}

// listNames prints the distinct qualified names of failures, at most 20.
func listNames(w io.Writer, failures []Unit) {
	var names []string
	for _, u := range failures {
		if !slices.Contains(names, u.String()) {
			names = append(names, u.String())
		}
	}
	fmt.Fprintln(w, strings.Join(names[:min(len(names), 20)], "\n"))
	if len(names) > 20 {
		fmt.Fprintf(w, "and %d more\n", len(names)-20)
	}
}

// printCheckReruns prints one rerun line per tool of a check log's failures, in
// the order the tools first appear. Vitest and Playwright run in the web dir
// of gx check, and the log's files are relative to it.
func printCheckReruns(w io.Writer, failures []Unit) {
	done := map[string]bool{}
	for _, first := range failures {
		tool, ok := ToolByName(first.Tool)
		if !ok || done[first.Tool] {
			continue
		}
		done[first.Tool] = true
		dir := ""
		if first.Tool != (GoTest{}).Name() {
			dir = "webui"
		}
		printRerun(w, tool, dir, nil, nil, slices.DeleteFunc(slices.Clone(failures), func(u Unit) bool { return u.Tool != first.Tool }))
	}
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
