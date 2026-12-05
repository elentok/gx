package epicwrite

import (
	"os"
	"path/filepath"
	"strings"
)

// CopyImages copies the files srcs into the folder dest under their own names.
// No srcs creates nothing. On an error the earlier copies stay, so a caller
// that wants all or nothing removes dest's epic.
func CopyImages(srcs []string, dest string) error {
	if len(srcs) == 0 {
		return nil
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	for _, src := range srcs {
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dest, filepath.Base(src)), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ImagesList is the "Images:" block of a map's initial prompt, naming where
// CopyImages(srcs, dest) puts each file. It has no trailing newline.
func ImagesList(srcs []string, dest string) string {
	var b strings.Builder
	b.WriteString("Images:")
	for _, src := range srcs {
		b.WriteByte('\n')
		b.WriteString(filepath.Join(dest, filepath.Base(src)))
	}
	return b.String()
}
