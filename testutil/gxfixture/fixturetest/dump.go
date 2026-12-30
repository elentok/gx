package fixturetest

import "strings"

// mainBlocks picks from a goroutine dump the blocks that run code of package
// main, which are the ones that name the stuck step. It returns "" when there is
// none.
func mainBlocks(dump string) string {
	var picked []string
	for block := range strings.SplitSeq(dump, "\n\n") {
		if strings.HasPrefix(block, "goroutine ") && strings.Contains(block, "\nmain.") {
			picked = append(picked, strings.TrimRight(block, "\n"))
		}
	}
	return strings.Join(picked, "\n\n")
}

// stuckOutput is what an error about a stuck fixture carries.
func (r *Running) stuckOutput() string {
	if blocks := mainBlocks(r.Stderr()); blocks != "" {
		return blocks
	}
	return r.StderrTail(stderrTailLines)
}
