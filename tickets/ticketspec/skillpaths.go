package ticketspec

import (
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/ticketspec/claimpath"
)

// ExpandSkillPaths rewrites the short skill paths of body to their full path, in
// code spans and "Spec:" lines outside code fences, and returns each rewritten
// path once. The body is rewritten, rather than the lint taught to accept the
// short form, so the reader and the file overlap check get the real path.
func ExpandSkillPaths(root, body string) (string, []string) {
	var rewritten []string
	expand := func(path string) string {
		full, ok := claimpath.SkillPath(root, path)
		if !ok {
			return path
		}
		if !slices.Contains(rewritten, path) {
			rewritten = append(rewritten, path)
		}
		return full
	}

	lines := strings.Split(body, "\n")
	for fl := range fenceLines(body) {
		if fl.InFence || claimpath.DropOtherRepoLines(fl.Text) != fl.Text {
			continue
		}
		line := inlineSpanRe.ReplaceAllStringFunc(fl.Text, func(span string) string {
			c, ok := classifySpan(strings.Trim(span, "`"), nil)
			if !ok || (c.Kind != ClaimPath && c.Kind != ClaimFileFunc) {
				return span
			}
			return strings.Replace(span, c.File, expand(c.File), 1)
		})
		// A backticked Spec: path is a span, rewritten above.
		if value, ok := strings.CutPrefix(line, "Spec:"); ok && !strings.Contains(value, "`") {
			if path := strings.TrimSpace(value); !strings.ContainsAny(path, " \t<") {
				line = "Spec:" + strings.Replace(value, path, expand(path), 1)
			}
		}
		lines[fl.N] = line
	}
	return strings.Join(lines, "\n"), rewritten
}
