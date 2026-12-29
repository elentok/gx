package history

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/internal/run"
)

// ReflogEntry is one update of a branch: the tip before (Old) and after (New).
type ReflogEntry struct{ Old, New string }

const zeroSHA = "0000000000000000000000000000000000000000"

// ReflogEntries lists, oldest first, the updates of branch target that moved
// it forward: Old is a proper ancestor of New, which covers fast-forwards and
// merge commits. Resets, amends and the branch creation (zero Old) are
// skipped. It reads <common dir>/logs/refs/heads/<target> because `git reflog
// show` prints only the new SHA. A missing log is an empty list, not an error.
func ReflogEntries(dir, target string) ([]ReflogEntry, error) {
	_, commonDir, err := git.GitDirs(dir)
	if err != nil {
		return nil, err
	}
	lines, err := reflogLines(commonDir, target)
	if err != nil {
		return nil, err
	}
	var entries []ReflogEntry
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		old, next := fields[0], fields[1]
		if old == zeroSHA || old == next {
			continue
		}
		ok, err := git.IsAncestor(dir, old, next)
		if err != nil {
			return nil, err
		}
		if ok {
			entries = append(entries, ReflogEntry{Old: old, New: next})
		}
	}
	return entries, nil
}

// LastMove is when branch last moved: the time of its newest reflog entry, else
// the modification time of its loose ref file. It is zero when the branch has
// neither, as a packed ref in a bare repo does.
func LastMove(commonDir, branch string) (time.Time, error) {
	lines, err := reflogLines(commonDir, branch)
	if err != nil {
		return time.Time{}, err
	}
	for _, line := range slices.Backward(lines) {
		// <old> <new> <name> <email> <unix time> <zone>\t<message>
		head, _, _ := strings.Cut(line, "\t")
		fields := strings.Fields(head)
		if len(fields) < 4 {
			continue
		}
		if seconds, err := strconv.ParseInt(fields[len(fields)-2], 10, 64); err == nil {
			return time.Unix(seconds, 0), nil
		}
	}
	info, err := os.Stat(filepath.Join(commonDir, "refs", "heads", filepath.FromSlash(branch)))
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

func reflogLines(commonDir, branch string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(commonDir, "logs", "refs", "heads", filepath.FromSlash(branch)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return strings.Split(string(data), "\n"), nil
}

// TrailerCommit is a commit with every value of one trailer key. A squash
// body can carry several lines of the same key.
type TrailerCommit struct {
	SHA     string
	Subject string
	Body    string
	Values  []string
}

// TrailerCommitsIn lists every commit of rev (a ref or a range) that has a
// key trailer, with all its trailer values.
func TrailerCommitsIn(dir, rev, key string) ([]TrailerCommit, error) {
	out, _, err := run.Exec(dir, []string{"log", "--format=%x00%H%n%s%x01%b%x01%(trailers:key=" + key + ",valueonly)", rev, "--"})
	if err != nil {
		return nil, err
	}
	var result []TrailerCommit
	for record := range strings.SplitSeq(out, "\x00") {
		head, rest, _ := strings.Cut(record, "\x01")
		sha, subject, _ := strings.Cut(head, "\n")
		// The last separator, so a body holding one cannot shift the trailers.
		split := strings.LastIndex(rest, "\x01")
		if split < 0 {
			continue
		}
		var values []string
		for l := range strings.SplitSeq(rest[split+1:], "\n") {
			if l = strings.TrimSpace(l); l != "" {
				values = append(values, l)
			}
		}
		if len(values) > 0 {
			result = append(result, TrailerCommit{SHA: strings.TrimSpace(sha), Subject: subject, Body: rest[:split], Values: values})
		}
	}
	return result, nil
}
