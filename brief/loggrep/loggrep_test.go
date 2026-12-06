package loggrep

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/brief"
)

func TestRun_ReadsAChangedModeCheckLogWithTestNames(t *testing.T) {
	t.Parallel()
	log, err := filepath.Abs(filepath.Join("..", "testdata", "check-changed-test.log"))
	if err != nil {
		t.Fatal(err)
	}
	var w bytes.Buffer
	if code := Run(t.TempDir(), log, "delta went wrong", &w); code != brief.ExitPass {
		t.Fatalf("exit = %d, out:\n%s", code, w.String())
	}
	if want := "example.com/d.TestDelta d_test.go:7: "; !strings.Contains(w.String(), want) {
		t.Errorf("match lacks the test name %q:\n%s", want, w.String())
	}
}

func TestRun_ReadsACheckLogWithTestNames(t *testing.T) {
	t.Parallel()
	log, err := filepath.Abs(filepath.Join("..", "testdata", "check-test.log"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	var unit brief.Unit
	var line string
	for _, u := range brief.ParseCheckLog(data) {
		if first, _, _ := strings.Cut(u.Text, "\n"); first != "" {
			unit, line = u, first
			break
		}
	}
	if line == "" {
		t.Fatal("the fixture has no failure with text")
	}
	var w bytes.Buffer
	if code := Run(t.TempDir(), log, line, &w); code != brief.ExitPass {
		t.Fatalf("exit = %d, out:\n%s", code, w.String())
	}
	if want := unit.String() + ": "; !strings.Contains(w.String(), want) {
		t.Errorf("match lacks the test name %q:\n%s", want, w.String())
	}
}
