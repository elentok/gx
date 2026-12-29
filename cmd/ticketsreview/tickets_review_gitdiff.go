package ticketsreview

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/elentok/gx/git"
)

// Every diff the bundle reads shows a move as one rename, whatever the user's
// git config says: diff.renames=copies would survive --find-renames, and a
// rename limit would silently leave a large move as a delete and an add.
var renameConfig = []string{"-c", "diff.renames=true", "-c", "diff.renameLimit=0"}

const findRenames = "--find-renames=50%"

// patchArgs builds a git command whose patch output splitReviewDiff can parse,
// pinned against user git config.
func patchArgs(command ...string) []string {
	args := append([]string{"--literal-pathspecs", "-c", "core.quotepath=off"}, renameConfig...)
	args = append(args, command...)
	return append(args, findRenames, "--no-color", "--no-ext-diff", "--submodule=short", "--src-prefix=a/", "--dst-prefix=b/")
}

// changedFiles lists the paths changed in revs, both paths of a move included,
// and maps each moved path to its new one.
func changedFiles(root string, env []string, revs string) (changed []string, moves map[string]string, err error) {
	args := append(append([]string{}, renameConfig...), "diff", "--name-status", "-z", findRenames, revs)
	out, _, err := git.RunRaw(root, env, args...)
	if err != nil {
		return nil, nil, err
	}
	moves = map[string]string{}
	fields := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
	for i := 0; i+1 < len(fields); i += 2 {
		if strings.HasPrefix(fields[i], "R") && i+2 < len(fields) {
			moves[fields[i+1]] = fields[i+2]
			changed = append(changed, fields[i+1])
			i++
		}
		changed = append(changed, fields[i+1])
	}
	return changed, moves, nil
}

// commitDiffs is one commit's diff of paths, split by file. A merge shows only
// its conflict resolutions.
func commitDiffs(root string, env []string, sha string, paths []string) (map[string]string, error) {
	args := patchArgs("show", "--format=", "--no-show-signature", "--diff-merges=remerge")
	out, _, err := git.RunRaw(root, env, append(append(args, sha, "--"), paths...)...)
	if err != nil {
		return nil, fmt.Errorf("diff of commit %s: %w", sha, err)
	}
	return splitReviewDiff(strings.TrimLeft(string(out), "\n"), paths)
}

// splitReviewDiff cuts one multi-file diff into the text of each listed name.
// A name can own several parts (a file turned into a symlink). A rename part
// belongs to its new path.
func splitReviewDiff(raw string, names []string) (map[string]string, error) {
	const marker = "diff --git "
	headers := make(map[string]string, len(names))
	listedNames := make(map[string]bool, len(names))
	for _, n := range names {
		headers["a/"+n+" b/"+n] = n
		listedNames[n] = true
	}
	out := make(map[string]string, len(names))
	for raw != "" {
		part := raw
		if i := strings.Index(raw, "\n"+marker); i >= 0 {
			part = raw[:i+1]
		}
		raw = raw[len(part):]
		header, _, _ := strings.Cut(part, "\n")
		rest, ok := strings.CutPrefix(header, marker)
		name, listed := headers[rest]
		// Git C-quotes a path holding a quote, backslash or control character.
		if quoted, err := strconv.QuotedPrefix(rest); err == nil {
			if path, err := strconv.Unquote(quoted); err == nil {
				path = strings.TrimPrefix(path, "a/")
				name, listed = headers["a/"+path+" b/"+path]
			}
		}
		// A rename header names two paths; this line names the new one alone. No
		// hunk line can match, as each starts with "+", "-", " " or "\".
		if _, to, renamed := strings.Cut(part, "\nrename to "); renamed {
			name, _, _ = strings.Cut(to, "\n")
			if path, err := strconv.Unquote(name); err == nil {
				name = path
			}
			listed = listedNames[name]
		}
		if !ok || !listed {
			return nil, fmt.Errorf("diff part %q matches no changed file", header)
		}
		out[name] += part
	}
	return out, nil
}
