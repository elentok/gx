// Package vitestlogs reads what a vitest run says besides its JSON report: the
// tests' console output and the unhandled errors.
package vitestlogs

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed reporter.mjs
var reporter []byte

var marker = []byte("\ngx-brief-console:")

// Test is what one test wrote to the console.
type Test struct {
	File, Name string
	Lines      []string
}

// Reporter writes the reporter module to the temp dir and returns its path. The
// content names the file, so runs share it and nothing piles up.
func Reporter() (string, error) {
	sum := sha256.Sum256(reporter)
	path := filepath.Join(os.TempDir(), fmt.Sprintf("gx-brief-vitest-console-%x.mjs", sum[:8]))
	f, err := os.CreateTemp("", "gx-brief-vitest-console-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name()) // fails once renamed
	_, err = f.Write(reporter)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	// A rename, so a run in parallel never reads half a file.
	return path, os.Rename(f.Name(), path)
}

// Read returns the tests the reporter's marker line in out lists.
func Read(out []byte) []Test {
	i := bytes.LastIndex(out, marker)
	if i < 0 {
		return nil
	}
	var tests []Test
	if json.NewDecoder(bytes.NewReader(out[i+len(marker):])).Decode(&tests) != nil {
		return nil
	}
	return tests
}
