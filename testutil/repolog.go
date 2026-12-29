package testutil

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// RepoLog is the commit subjects from HEAD of the repo at dir, newest first,
// following first parents, and empty when there is no repo or no commit yet.
// It reads git's files itself, so a test calling it spawns no process. It only
// reads loose objects, which is all a small test repo has.
func RepoLog(t *testing.T, dir string) []string {
	t.Helper()
	gitDir := filepath.Join(dir, ".git")
	if _, err := os.Stat(gitDir); errors.Is(err, fs.ErrNotExist) {
		gitDir = dir
	}
	var subjects []string
	for hash := headCommit(t, gitDir); hash != ""; {
		var subject string
		subject, hash = readCommit(t, gitDir, hash)
		subjects = append(subjects, subject)
	}
	return subjects
}

// TempEmptyBareRepo is an empty bare repo, written by hand to spawn no process.
func TempEmptyBareRepo(t *testing.T) string {
	t.Helper()
	dir := evalDir(t, t.TempDir())
	RetryRemoveAll(t, dir)
	Mkdir(t, filepath.Join(dir, "objects"))
	Mkdir(t, filepath.Join(dir, "refs"))
	WriteFile(t, dir, "HEAD", "ref: refs/heads/main\n")
	return dir
}

// headCommit is the hash HEAD points at, or "" when there is none yet.
func headCommit(t *testing.T, gitDir string) string {
	t.Helper()
	head := readGitFile(t, gitDir, "HEAD")
	ref, symbolic := strings.CutPrefix(head, "ref: ")
	if !symbolic {
		return head
	}
	if hash := readGitFile(t, gitDir, ref); hash != "" {
		return hash
	}
	for line := range strings.Lines(readGitFile(t, gitDir, "packed-refs")) {
		if hash, name, _ := strings.Cut(strings.TrimSpace(line), " "); name == ref {
			return hash
		}
	}
	return ""
}

// readGitFile is the trimmed content of a file in gitDir, "" when it is missing.
func readGitFile(t *testing.T, gitDir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(gitDir, name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("RepoLog: %v", err)
	}
	return strings.TrimSpace(string(data))
}

func readCommit(t *testing.T, gitDir, hash string) (subject, firstParent string) {
	t.Helper()
	file, err := os.Open(filepath.Join(gitDir, "objects", hash[:2], hash[2:]))
	if err != nil {
		t.Fatalf("RepoLog: cannot read %s as a loose object (is it packed?): %v", hash, err)
	}
	defer file.Close()
	reader, err := zlib.NewReader(file)
	if err != nil {
		t.Fatalf("RepoLog: object %s: %v", hash, err)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("RepoLog: object %s: %v", hash, err)
	}
	object, ok := bytes.CutPrefix(data, []byte("commit "))
	if !ok {
		t.Fatalf("RepoLog: object %s is not a commit", hash)
	}
	header, message, _ := strings.Cut(string(object), "\n\n")
	for line := range strings.Lines(header) {
		if parent, ok := strings.CutPrefix(line, "parent "); ok {
			firstParent = strings.TrimSpace(parent)
			break
		}
	}
	return commitSubject(message), firstParent
}

// commitSubject is what git prints for %s: the first paragraph on one line.
func commitSubject(message string) string {
	var lines []string
	for line := range strings.Lines(strings.TrimLeft(message, "\n")) {
		line = strings.TrimRight(line, " \t\r\n")
		if line == "" {
			break
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, " ")
}
