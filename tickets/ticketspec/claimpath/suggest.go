package claimpath

import (
	"path"
	"sort"
	"strings"
)

// NoSuchFile is the miss text for a claim whose file is missing. When repo
// files end with the claimed path on a whole segment boundary (looked up in an
// index of file name to repo paths), it names up to 3 of them. A nil index
// adds nothing. The claim stays a miss.
func NoSuchFile(text, claimed string, basenames map[string][]string) string {
	msg := text + ": no such file"
	claimed = strings.TrimPrefix(path.Clean(strings.ReplaceAll(claimed, "\\", "/")), "./")
	var found []string
	for _, p := range basenames[path.Base(claimed)] {
		if p != claimed && strings.HasSuffix(p, "/"+claimed) {
			found = append(found, p)
		}
	}
	if len(found) == 0 {
		return msg
	}
	sort.Strings(found)
	return msg + "; did you mean " + strings.Join(found[:min(len(found), 3)], ", ")
}
