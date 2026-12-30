// Package mapfiles is the two attached files a fixture map holds.
package mapfiles

import (
	"strings"

	"github.com/elentok/gx/tickets/epicwrite"
)

// Seed is the two files of the map epic in folder dir of the ticket store: the
// "Files:" block of its initial prompt, and what to write by path. root is the
// fixture's root token.
func Seed(root, dir string) (string, map[string]string) {
	store := root + "/data/gx/tickets"
	epicDir := store + "/" + dir
	var attached []epicwrite.AttachedFile
	// The fixture commits its store, which must not hold the files.
	content := map[string]string{store + "/.gitignore": epicwrite.AttachedFilesDir + "/\n"}
	for _, f := range []struct {
		id, name string
		size     int
	}{{"0000f001", "server.log", 48 << 10}, {"0000f002", "design.pdf", 1258291}} {
		file := epicwrite.AttachedFile{ID: f.id, Src: f.name}
		attached = append(attached, file)
		content[epicwrite.AttachedPath(epicDir, file)] = strings.Repeat("\x00", f.size)
	}
	return epicwrite.FilesList(attached, epicDir), content
}
