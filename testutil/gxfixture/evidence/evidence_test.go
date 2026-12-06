package evidence_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/evidence"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

func TestMain(m *testing.M) {
	os.Exit(fixturetest.Run(m, nil))
}

func TestStart_EvidenceDirKeepsTheLogAndStoreAfterStop(t *testing.T) {
	t.Parallel()
	dst := filepath.Join(t.TempDir(), "fixture-1")
	r := fixturetest.StartWith(t, "empty", nil, "--evidence-dir", dst)
	root := filepath.Dir(r.Output.LogFile)
	r.Stop(t)
	if _, err := os.Stat(filepath.Join(dst, "server.out")); err != nil {
		t.Errorf("server.out not kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "state")); err != nil {
		t.Errorf("state not kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, ".git")); err == nil {
		t.Errorf(".git was copied")
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Errorf("fixture root %s still exists: %v", root, err)
	}
}

func TestStart_EvidenceDirSkipsSpecialFiles(t *testing.T) {
	t.Parallel()
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "out")
	write := func(rel string, data []byte) {
		p := filepath.Join(src, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("keep.txt", []byte("hi"))
	write(".git/config", []byte("x"))
	write("sub/.git/config", []byte("x"))
	write("big", append(make([]byte, evidence.Cap), []byte("TAIL")...))
	if err := syscall.Mkfifo(filepath.Join(src, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	if err := evidence.Copy(src, dst); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{".git", "sub/.git", "pipe", "link"} {
		if _, err := os.Lstat(filepath.Join(dst, gone)); err == nil {
			t.Errorf("%s was copied", gone)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "keep.txt")); string(b) != "hi" {
		t.Errorf("keep.txt = %q", b)
	}
	b, _ := os.ReadFile(filepath.Join(dst, "big"))
	if len(b) != evidence.Cap || string(b[len(b)-4:]) != "TAIL" {
		t.Errorf("big kept %d bytes, want the last %d", len(b), evidence.Cap)
	}
}
