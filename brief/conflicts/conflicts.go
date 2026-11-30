// Package conflicts reports the merge conflicts and leftover conflict markers
// of a checkout, with brief's exit codes.
package conflicts

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/git"
)

// Conflicts prints the in-progress operation, the commit it stopped on and each
// unmerged file with its conflict hunks. It exits 1 while conflicts remain.
func Conflicts(dir string, w io.Writer) int {
	top, err := gitOut(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return brief.CantRun(w, "not a git repository")
	}
	files, err := gitOut(top, "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return brief.CantRun(w, err.Error())
	}
	op := inProgressOp(top)
	unmerged := strings.Fields(files)
	if len(unmerged) == 0 {
		fmt.Fprintf(w, "no conflicts (%s)\n", op)
		return brief.ExitPass
	}
	fmt.Fprintf(w, "%d unmerged file(s) (%s)\n", len(unmerged), op)
	for _, f := range unmerged {
		lines, hunks := conflictLines(filepath.Join(top, f))
		if len(lines) == 0 {
			fmt.Fprintf(w, "%s\n  (no conflict markers: auto-resolved or a non-content conflict; compare `git diff :2: :3:`)\n", f)
			continue
		}
		fmt.Fprintf(w, "%s (%d hunk(s))\n", f, hunks)
		for _, m := range lines {
			fmt.Fprintf(w, "  %s\n", m)
		}
	}
	return brief.ExitFail
}

// CheckConflictMarkers lists the conflict marker lines left in tracked files,
// committed ones included: after a rebase continues, no diff shows them. It
// exits 1 when there are any.
func CheckConflictMarkers(dir string, w io.Writer) int {
	top, err := gitOut(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return brief.CantRun(w, "not a git repository")
	}
	// git grep exits 1 when nothing matches.
	out, _, err := git.RunWith(top, git.NonInteractiveEnv(), git.RunOptions{AllowExit: map[int]bool{1: true}},
		"grep", "--no-color", "--no-column", "-I", "-n", "-z", "-E", `^(<{7}|\|{7}|={7}|>{7})( |$)`)
	if err != nil {
		return brief.CantRun(w, err.Error())
	}
	if out == "" {
		fmt.Fprintln(w, "no conflict markers in tracked files")
		return brief.ExitPass
	}
	var files []string
	marks := map[string][]string{}
	matches := strings.Split(out, "\n")
	for _, match := range matches {
		// <path> NUL <line number> NUL <text>
		parts := strings.SplitN(match, "\x00", 3)
		if len(parts) != 3 {
			return brief.CantRun(w, fmt.Sprintf("unexpected git grep line %q", match))
		}
		f := parts[0]
		if marks[f] == nil {
			files = append(files, f)
		}
		marks[f] = append(marks[f], parts[1]+":"+conflictMarker(parts[2]))
	}
	fmt.Fprintf(w, "%d leftover marker line(s) in %d file(s)\n", len(matches), len(files))
	for _, f := range files {
		fmt.Fprintf(w, "%s (%d): %s\n", f, len(marks[f]), strings.Join(marks[f], " "))
	}
	return brief.ExitFail
}

func gitOut(dir string, args ...string) (string, error) {
	out, _, err := git.Run(dir, git.NonInteractiveEnv(), args...)
	return strings.TrimSpace(out), err
}

// inProgressOp names the in-progress operation and the commit it stopped on.
func inProgressOp(top string) string {
	for _, c := range []struct{ path, name, head string }{
		{"MERGE_HEAD", "merge", "MERGE_HEAD"},
		{"rebase-merge", "rebase", "REBASE_HEAD"},
		{"rebase-apply", "rebase", "REBASE_HEAD"},
		{"CHERRY_PICK_HEAD", "cherry-pick", "CHERRY_PICK_HEAD"},
	} {
		p, err := gitOut(top, "rev-parse", "--git-path", c.path)
		if err != nil {
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(top, p)
		}
		if _, err := os.Stat(p); err != nil {
			continue
		}
		// A rebase paused between commits has no REBASE_HEAD.
		commit, err := gitOut(top, "log", "-1", "--format=%h %s", c.head, "--")
		if err != nil {
			return c.name
		}
		return c.name + ", stopped on " + commit
	}
	return "no merge in progress"
}

func conflictMarker(line string) string {
	for _, m := range []string{"<<<<<<<", "|||||||", "=======", ">>>>>>>"} {
		if strings.HasPrefix(line, m) {
			return m
		}
	}
	return ""
}

// conflictLines returns every line of each conflict hunk, from its <<<<<<<
// marker to its >>>>>>> marker, and the number of hunks. A marker line is
// "N:<marker>", the opening one followed by the line count of each side; a line
// between markers (ours, the diff3 base, theirs) is "N| <text>".
func conflictLines(path string) (out []string, hunks int) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	var (
		inHunk bool
		start  int // index in out of the open hunk's <<<<<<< line
		sizes  []string
		side   string
		size   int
	)
	closeSide := func(next string) {
		sizes = append(sizes, fmt.Sprintf("%s %d", side, size))
		side, size = next, 0
	}
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		marker := conflictMarker(line)
		switch {
		case marker == "<<<<<<<":
			inHunk, start, sizes, side, size = true, len(out), nil, "ours", 0
			hunks++
		case marker == "" && inHunk:
			size++
			out = append(out, fmt.Sprintf("%d| %s", n, line))
			continue
		case marker == "":
			continue
		case !inHunk:
		case marker == "|||||||":
			closeSide("base")
		case marker == "=======":
			closeSide("theirs")
		case marker == ">>>>>>>":
			closeSide("")
			out[start] += " (" + strings.Join(sizes, ", ") + ")"
			inHunk = false
		}
		out = append(out, fmt.Sprintf("%d:%s", n, marker))
	}
	if sc.Err() != nil {
		return nil, 0
	}
	return out, hunks
}
