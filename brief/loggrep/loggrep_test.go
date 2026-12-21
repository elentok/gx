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
	if code := Run(t.TempDir(), log, "delta went wrong", false, &w); code != brief.ExitPass {
		t.Fatalf("exit = %d, out:\n%s", code, w.String())
	}
	if want := "example.com/d.TestDelta: "; !strings.Contains(w.String(), want) {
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
	if code := Run(t.TempDir(), log, line, false, &w); code != brief.ExitPass {
		t.Fatalf("exit = %d, out:\n%s", code, w.String())
	}
	if want := unit.String() + ": "; !strings.Contains(w.String(), want) {
		t.Errorf("match lacks the test name %q:\n%s", want, w.String())
	}
}

func TestRegex_MatchesOnlyInRegexMode(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "go-test.log")
	events := `{"Action":"output","Package":"p","Test":"TestA","Output":"2026-11-23 x\n"}` + "\n" +
		`{"Action":"output","Package":"p","Test":"TestA","Output":"2026-11-30 y\n"}` + "\n" +
		`{"Action":"output","Package":"p","Test":"TestA","Output":"2026-12-01 z\n"}` + "\n"
	if err := os.WriteFile(log, []byte(events), 0o644); err != nil {
		t.Fatal(err)
	}
	pattern := "2026-11-(2[3-9]|30)"

	var w bytes.Buffer
	if code := Run(t.TempDir(), log, pattern, true, &w); code != brief.ExitPass {
		t.Fatalf("regex exit = %d, out:\n%s", code, w.String())
	}
	if out := w.String(); !strings.Contains(out, "2026-11-23 x") || !strings.Contains(out, "2026-11-30 y") || strings.Contains(out, "2026-12-01") {
		t.Errorf("regex matches wrong lines:\n%s", out)
	}

	w.Reset()
	if code := Run(t.TempDir(), log, pattern, false, &w); code != brief.ExitFail || !strings.Contains(w.String(), "no matches") {
		t.Errorf("literal exit = %d, out:\n%s", code, w.String())
	}

	w.Reset()
	if code := Run(t.TempDir(), log, "(", true, &w); code != brief.ExitCantRun || !strings.Contains(w.String(), `"("`) {
		t.Errorf("invalid regex exit = %d, out:\n%s", code, w.String())
	}
}
