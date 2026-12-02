package ticketspec

import (
	"regexp"
	"strconv"
)

// claudeWriterRe matches the description a Claude Agent call gives a writer, and
// codexWriterRe the task_name of a Codex spawn, whose retry adds a suffix.
var (
	claudeWriterRe = regexp.MustCompile(`^writer (\d+)\b`)
	codexWriterRe  = regexp.MustCompile(`^writer_(\d+)(?:_\d+)?$`)
)

// WriterNumber is the writer number of the subagent named label, false when it
// is not a writer.
func WriterNumber(label string) (int, bool) {
	m := claudeWriterRe.FindStringSubmatch(label)
	if m == nil {
		m = codexWriterRe.FindStringSubmatch(label)
	}
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// IsCodexWriterName reports whether label is a Codex writer's task_name.
func IsCodexWriterName(label string) bool { return codexWriterRe.MatchString(label) }
