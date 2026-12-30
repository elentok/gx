package transcript

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// FilesDirName is the folder of a session's Prompt files, beside its images
// folder.
const FilesDirName = "files"

// ChatFile is one file of a person message; Size is nil when the file is gone.
type ChatFile struct {
	ID   string
	Name string
	Size *int64
}

// slashNameRE matches the one text the header may follow on its own line: a
// command with no arguments reads back as "/name Attached files:".
var slashNameRE = regexp.MustCompile(`^[/$]\S+ $`)

// SplitFiles moves the files a person's message names out of its text.
// imagesDir is the session's images folder, which the files folder sits beside.
func (m *ChatMessage) SplitFiles(imagesDir string) {
	if m.Role != ChatRolePerson || imagesDir == "" {
		return
	}
	m.Text, m.Files = SplitAttachedFiles(m.Text, filepath.Join(filepath.Dir(imagesDir), FilesDirName))
}

// SplitAttachedFiles takes the trailing block of file paths off a person's
// message. Text whose block names anything but filesDir/<id>/<name> is left as
// it is: the person wrote it, not gx.
func SplitAttachedFiles(text, filesDir string) (string, []ChatFile) {
	const header = AttachedFilesHeader + "\n"
	at := strings.LastIndex(text, header)
	if at < 0 {
		return text, nil
	}
	before := text[:at]
	if before != "" && !strings.HasSuffix(before, "\n\n") && !slashNameRE.MatchString(before) {
		return text, nil
	}
	var files []ChatFile
	for path := range strings.SplitSeq(text[at+len(header):], "\n") {
		idDir := filepath.Dir(path)
		if path != filepath.Clean(path) || filepath.Dir(idDir) != filepath.Clean(filesDir) {
			return text, nil
		}
		f := ChatFile{ID: filepath.Base(idDir), Name: filepath.Base(path)}
		if info, err := os.Stat(path); err == nil {
			size := info.Size()
			f.Size = &size
		}
		files = append(files, f)
	}
	return strings.TrimSpace(before), files
}
