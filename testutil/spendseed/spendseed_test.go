package spendseed

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
)

var end = time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC)

// tree maps each file under dir to its content.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func store(t *testing.T, cfg Config) (*spendstore.Store, int) {
	t.Helper()
	st, err := spendstore.Open(filepath.Join(t.TempDir(), spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	n, err := cfg.FillStore(st)
	if err != nil {
		t.Fatal(err)
	}
	return st, n
}

func TestSameSeedGivesTheSameFilesAndDatabase(t *testing.T) {
	t.Parallel()
	cfg := Small(42, end)
	a, b := t.TempDir(), t.TempDir()
	for _, dir := range []string{a, b} {
		if _, err := cfg.WriteFiles(dir); err != nil {
			t.Fatal(err)
		}
	}
	ta, tb := tree(t, a), tree(t, b)
	if len(ta) != cfg.Transcripts+cfg.Rollouts {
		t.Fatalf("%d files, want %d", len(ta), cfg.Transcripts+cfg.Rollouts)
	}
	for p, body := range ta {
		if tb[p] != body {
			t.Errorf("%s differs between two runs of one seed", p)
		}
	}
	sa, na := store(t, cfg)
	sb, nb := store(t, cfg)
	from, to := end.AddDate(0, 0, -cfg.Days-1), end.AddDate(0, 0, 2)
	ga, _ := sa.SumWindow(spendstore.HarnessClaude, from, to)
	gb, _ := sb.SumWindow(spendstore.HarnessClaude, from, to)
	if na != nb || len(ga) == 0 || len(ga) != len(gb) {
		t.Fatalf("filler %d/%d, groups %d/%d", na, nb, len(ga), len(gb))
	}
	for i := range ga {
		if ga[i] != gb[i] {
			t.Errorf("group %d differs: %+v vs %+v", i, ga[i], gb[i])
		}
	}
	if total, _ := sa.Count(); total != cfg.Records-cfg.Transcripts*perFile-cfg.Rollouts*perFile {
		t.Errorf("filler records = %d", total)
	}
}

func TestSeedWritesTheStepState(t *testing.T) {
	t.Parallel()
	for _, step := range []string{spendstore.StepNone, spendstore.StepOld, "queue"} {
		cfg := Small(7, end)
		cfg.Step = step
		st, n := store(t, cfg)
		if n == 0 {
			t.Fatal("no filler records")
		}
		got, ok, err := st.Get("filler-0000000")
		if err != nil || !ok || got.Step != step {
			t.Errorf("step %q: got %q ok=%v err=%v", step, got.Step, ok, err)
		}
	}
}

func TestOtherSeedGivesOtherFiles(t *testing.T) {
	t.Parallel()
	a, b := t.TempDir(), t.TempDir()
	if _, err := Small(1, end).WriteFiles(a); err != nil {
		t.Fatal(err)
	}
	if _, err := Small(2, end).WriteFiles(b); err != nil {
		t.Fatal(err)
	}
	ta, tb := tree(t, a), tree(t, b)
	same := 0
	for p, body := range ta {
		if tb[p] == body {
			same++
		}
	}
	if same == len(ta) {
		t.Error("two seeds wrote identical files")
	}
}

func TestFullSizeIsAYearOfHistory(t *testing.T) {
	t.Parallel()
	c := Full(1, end)
	if c.Records != 2_400_000 || c.Transcripts != 9_700 || c.Rollouts != 960 || c.Days != 365 {
		t.Errorf("full config = %+v", c)
	}
}
