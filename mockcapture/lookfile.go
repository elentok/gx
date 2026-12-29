package mockcapture

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
)

const lookHeader = "# gx-mock-look 2\n"

// mergeLookFile adds the lines of the report already at path to run, so that
// runs of one state at a time leave one report. replaced holds the states this
// run compared, by escaped name: nil parts drop all of a state's earlier rows,
// otherwise only the rows of the named parts go. A compared state's earlier
// coverage line always goes, as run holds its new one.
func mergeLookFile(path, run string, replaced map[string][]string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return run, nil
	}
	if err != nil {
		return "", err
	}
	old, current := strings.CutPrefix(string(data), lookHeader)
	if !current {
		return run, nil
	}
	var kept strings.Builder
	for line := range strings.SplitSeq(old, "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		coverage := len(fields) >= 3 && fields[0] == "" && fields[1] == "state"
		state := fields[0]
		if coverage {
			state = fields[2]
		}
		parts, compared := replaced[state]
		if compared && (coverage || parts == nil || (len(fields) > 1 && slices.Contains(parts, fields[1]))) {
			continue
		}
		kept.WriteString(line + "\n")
	}
	return lookHeader + kept.String() + strings.TrimPrefix(run, lookHeader), nil
}
