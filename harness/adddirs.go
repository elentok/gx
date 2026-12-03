package harness

import (
	"strings"

	"github.com/elentok/gx/agentrunner"
)

// AddDirValues is the folders the --add-dir flags of a Claude launch's args
// name; any other kind has none. One flag takes every argument up to the next
// that starts with "-".
func AddDirValues(kind agentrunner.Kind, args []string) []string {
	if kind != Claude {
		return nil
	}
	var dirs []string
	taking := false
	for _, arg := range args {
		if value, ok := strings.CutPrefix(arg, "--add-dir="); ok {
			taking = false
			if value != "" {
				dirs = append(dirs, value)
			}
			continue
		}
		if strings.HasPrefix(arg, "-") {
			taking = arg == "--add-dir"
		} else if taking {
			dirs = append(dirs, arg)
		}
	}
	return dirs
}
