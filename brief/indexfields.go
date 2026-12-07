package brief

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"
)

// EnvCheckOrigin marks who started a run: `release` for a release run, anything
// else (or nothing) is an agent.
const EnvCheckOrigin = "GX_CHECK_ORIGIN"

func originOf(env []string) string {
	if v, _ := envValue(env, EnvCheckOrigin); v == "release" {
		return "release"
	}
	return "agent"
}

// maxSignatureChars bounds an index signature.
const maxSignatureChars = 200

// signatureOf names why a failing run failed; empty for a pass.
func signatureOf(exit int, outcome Outcome, out []byte) string {
	if exit == 0 {
		return ""
	}
	var text string
	if len(outcome.Failures) > 0 {
		text = outcome.Failures[0].Text
	} else if outcome.Unhandled != "" {
		_, detail, _ := strings.Cut(outcome.Unhandled, "\n")
		text = detail
	} else {
		var b bytes.Buffer
		rawHead(&b, out, "")
		text = b.String()
	}
	return truncateRunes(firstLine(text), maxSignatureChars)
}

func firstLine(s string) string {
	for l := range strings.SplitSeq(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// attemptTailBytes is how much of the index end the attempt lookup reads; the
// index is hundreds of MB.
const attemptTailBytes = 16 << 20

// nextAttempt is one more than the newest earlier index line with the same
// tool, tree and args; 1 when there is none within the tail budget.
func nextAttempt(logDir, tool, treeID string, args []string) int {
	return nextAttemptWithin(logDir, tool, treeID, args, attemptTailBytes)
}

func nextAttemptWithin(logDir, tool, treeID string, args []string, budget int64) int {
	if treeID == "" {
		return 1
	}
	files, err := indexFiles(logDir)
	if err != nil {
		return 1
	}
	for _, path := range slices.Backward(files) {
		if budget <= 0 {
			break
		}
		lines, read := tailLinesOf(path, budget)
		budget -= read
		for _, line := range slices.Backward(lines) {
			var e indexEntry
			if len(line) == 0 || json.Unmarshal(line, &e) != nil {
				continue
			}
			if e.Tool == tool && e.TreeID == treeID && slices.Equal(e.Args, args) {
				return max(e.Attempt, 1) + 1
			}
		}
	}
	return 1
}

// tailLinesOf returns the whole lines in the last budget bytes of path, and how
// many bytes it read.
func tailLinesOf(path string, budget int64) (lines [][]byte, read int64) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0
	}
	defer f.Close()
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, 0
	}
	start := max(size-budget, 0)
	buf := make([]byte, size-start)
	if _, err := f.ReadAt(buf, start); err != nil && err != io.EOF {
		return nil, 0
	}
	lines = bytes.Split(buf, []byte("\n"))
	if start > 0 {
		lines = lines[1:] // the first line is probably cut
	}
	return lines, int64(len(buf))
}
