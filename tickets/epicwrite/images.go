package epicwrite

import (
	"path/filepath"
	"strings"
)

// ImagesList is the "Images:" block of a map's initial prompt, naming where
// fsutil.CopyFiles(srcs, dest) puts each file. It has no trailing newline.
func ImagesList(srcs []string, dest string) string {
	var b strings.Builder
	b.WriteString("Images:")
	for _, src := range srcs {
		b.WriteByte('\n')
		b.WriteString(filepath.Join(dest, filepath.Base(src)))
	}
	return b.String()
}
