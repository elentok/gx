package imagestore

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/transcript"
)

// FilesDir is the folder of the saved files, beside the images folder.
const FilesDir = transcript.FilesDirName

const (
	maxNameBytes = 200
	fallbackName = "file"
)

var fileIDRE = regexp.MustCompile(`^[0-9a-f]{8}$`)

// CleanName is the name a file uploaded as name is saved with. The typing step
// strips some characters from a prompt, so none of them may be left: the typed
// path has to equal the path on disk.
func CleanName(name string) string {
	// One rule can expose a case for another (a removed character uncovers a
	// leading dot), so they run until nothing changes.
	for {
		next := cleanName(name)
		if next == name {
			break
		}
		name = next
	}
	if name == "" {
		return fallbackName
	}
	return name
}

func cleanName(name string) string {
	if name != "" {
		name = filepath.Base(name)
	}
	// Before Map, which would turn a bad byte into a kept U+FFFD.
	name = strings.ToValidUTF8(name, "")
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || unicode.IsControl(r) {
			return '_'
		}
		return r
	}, name)
	// Strip judges a joiner by its neighbours, so it sees the name alone, where
	// the name's ends are ends.
	name, _ = deliver.Strip(name)
	name = strings.TrimSpace(strings.TrimLeft(name, "."))
	return cutName(name)
}

// cutName cuts name to maxNameBytes on a rune boundary, keeping the extension
// unless the extension alone fills the limit.
func cutName(name string) string {
	if len(name) <= maxNameBytes {
		return name
	}
	ext := filepath.Ext(name)
	if len(ext) >= maxNameBytes {
		ext = ""
	}
	n := maxNameBytes - len(ext)
	for n > 0 && !utf8.RuneStart(name[n]) {
		n--
	}
	return name[:n] + ext
}

// SaveFile stores data unchanged in folder as <id>/<name>. A folder per id lets
// two files with equal names live side by side.
func SaveFile(folder, name string, data []byte) (wire.SessionImageResult, error) {
	if len(data) > MaxBytes {
		return TooLarge(), nil
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return wire.SessionImageResult{}, err
	}
	var raw [4]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return wire.SessionImageResult{}, err
	}
	id := hex.EncodeToString(raw[:])
	dir := filepath.Join(folder, id)
	if err := os.Mkdir(dir, 0o755); err != nil {
		return wire.SessionImageResult{}, err
	}
	name = CleanName(name)
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		_ = os.RemoveAll(dir)
		return wire.SessionImageResult{}, err
	}
	return wire.SessionImageResult{ID: id, Name: name}, nil
}

// FindFile is the path of the saved file id in folder. Like Find it matches id
// against what gx wrote: a folder named by a gx id that holds a regular file
// with a cleaned name.
func FindFile(folder, id string) (string, bool) {
	ids, err := os.ReadDir(folder)
	if err != nil {
		return "", false
	}
	for _, d := range ids {
		if d.Name() != id || !d.IsDir() || !fileIDRE.MatchString(d.Name()) {
			continue
		}
		dir := filepath.Join(folder, d.Name())
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", false
		}
		for _, e := range entries {
			if e.Type().IsRegular() && CleanName(e.Name()) == e.Name() {
				return filepath.Join(dir, e.Name()), true
			}
		}
	}
	return "", false
}

// ListFiles is the saved files of folder by id, with name and size.
func ListFiles(folder string) []wire.SessionImageResult {
	ids, _ := os.ReadDir(folder)
	var out []wire.SessionImageResult
	for _, d := range ids {
		path, ok := FindFile(folder, d.Name())
		if !ok {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		size := info.Size()
		out = append(out, wire.SessionImageResult{ID: d.Name(), Name: filepath.Base(path), Size: &size})
	}
	return out
}

// RemoveFile deletes the saved file id from folder and reports its name. found
// is false when folder holds no such file.
func RemoveFile(folder, id string) (name string, found bool, err error) {
	path, ok := FindFile(folder, id)
	if !ok {
		return "", false, nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", true, err
	}
	// A folder someone else wrote into stays.
	_ = os.Remove(filepath.Dir(path))
	return filepath.Base(path), true, nil
}
