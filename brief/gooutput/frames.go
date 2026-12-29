package gooutput

import (
	"regexp"
	"strings"
)

// stackFile matches the file line under a stack frame.
var stackFile = regexp.MustCompile(`^\s+(\S+\.go:\d+)`)

// ProjectFrames returns "file.go:12 pkg.Func" for each goroutine frame outside
// the standard library (no dot in its first path element) and the module cache.
func ProjectFrames(block []string) []string {
	var out []string
	for i := 0; i+1 < len(block); i++ {
		fn := block[i]
		m := stackFile.FindStringSubmatch(block[i+1])
		if m == nil || strings.HasPrefix(fn, "\t") || strings.HasPrefix(fn, "created by ") {
			continue
		}
		first, _, _ := strings.Cut(fn, "/")
		if !strings.Contains(first, ".") || !strings.Contains(fn, "/") || strings.Contains(block[i+1], "/pkg/mod/") {
			continue
		}
		if j := strings.LastIndex(fn, "("); j > 0 {
			fn = fn[:j]
		}
		out = append(out, m[1]+" "+fn)
	}
	return out
}
