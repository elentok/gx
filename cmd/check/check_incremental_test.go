package check

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
)

// incrementalRepo is a registered repo with the affected toggle on, on the
// iteration branch of epic "epicx", with one more commit on top of trunk.
func incrementalRepo(t *testing.T) (repo, data string) {
	t.Helper()
	repo, data = registeredCheckRepo(t, `{"test":{"full":"true","affected":"true"}}`)
	testutil.WriteFile(t, repo, ".gx/config.json", `{"affected-verify":"affected"}`)
	testutil.CommitAll(t, repo, "toggle")
	if err := git.CreateBranch(git.Repo{Root: repo}, "ralph-loop/epicx-item-07"); err != nil {
		t.Fatal(err)
	}
	commitFile(t, repo, "a.txt")
	return repo, data
}

// commitFile commits a new file and returns the new HEAD.
func commitFile(t *testing.T, repo, name string) string {
	t.Helper()
	testutil.WriteFile(t, repo, name, name)
	testutil.CommitAll(t, repo, name)
	head, err := git.RevParse(repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return head
}

// seedRecords writes recs (oldest first) as project p's record file.
func seedRecords(t *testing.T, data string, recs ...check.Record) {
	t.Helper()
	var b strings.Builder
	for _, r := range recs {
		if r.Time == "" {
			r.Time = time.Now().UTC().Format(time.RFC3339)
		}
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	path := check.RecordPath(data, "p")
	testutil.Mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// autoRecord is a passing --auto run of epicx at head.
func autoRecord(head string) check.Record {
	return check.Record{Run: "r-" + head[:7], Head: head, Exit: check.ExitPass, Auto: true, Link: check.LinkTicket, Epic: "epicx", Ticket: "07"}
}

func autoLine(t *testing.T, repo string) string {
	t.Helper()
	out, code := runCheckMachine(t, quietMachine, repo, "--auto")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, "auto: ") {
			return line
		}
	}
	t.Fatalf("no auto: line\n%s", out)
	return ""
}

func TestAutoIncremental_NoRecordsUsesTrunk(t *testing.T) {
	repo, _ := incrementalRepo(t)
	if line := autoLine(t, repo); !strings.Contains(line, "affected since main ") || !strings.Contains(line, "no earlier passing auto run") {
		t.Errorf("line = %q, want since main with the reason", line)
	}
}

func TestAutoIncremental_PassingAutoRecordIsTheBaseline(t *testing.T) {
	repo, data := incrementalRepo(t)
	base, _ := git.RevParse(repo, "HEAD")
	commitFile(t, repo, "b.txt")
	seedRecords(t, data, autoRecord(base))
	if line := autoLine(t, repo); !strings.Contains(line, "affected since "+base+" ") || !strings.Contains(line, "last passing auto run") {
		t.Errorf("line = %q, want since %s", line, base)
	}
}

func TestAutoIncremental_OldPassingAutoRecordIsNoBaseline(t *testing.T) {
	repo, data := incrementalRepo(t)
	base, _ := git.RevParse(repo, "HEAD")
	commitFile(t, repo, "b.txt")
	old := autoRecord(base)
	old.Time = time.Now().Add(-31 * 24 * time.Hour).UTC().Format(time.RFC3339)
	seedRecords(t, data, old)
	if line := autoLine(t, repo); !strings.Contains(line, "no earlier passing auto run") {
		t.Errorf("line = %q, want no baseline from a 31-day record", line)
	}
}

func TestAutoIncremental_FailedNewestRunFallsToOlderPass(t *testing.T) {
	repo, data := incrementalRepo(t)
	older, _ := git.RevParse(repo, "HEAD")
	newer := commitFile(t, repo, "b.txt")
	failed := autoRecord(newer)
	failed.Exit = check.ExitFail
	seedRecords(t, data, autoRecord(older), failed)
	commitFile(t, repo, "c.txt")
	if line := autoLine(t, repo); !strings.Contains(line, "affected since "+older+" ") {
		t.Errorf("line = %q, want since %s", line, older)
	}
}

func TestAutoIncremental_NewestPassingRecordWins(t *testing.T) {
	repo, data := incrementalRepo(t)
	older, _ := git.RevParse(repo, "HEAD")
	newer := commitFile(t, repo, "b.txt")
	seedRecords(t, data, autoRecord(older), autoRecord(newer))
	commitFile(t, repo, "c.txt")
	if line := autoLine(t, repo); !strings.Contains(line, "affected since "+newer+" ") {
		t.Errorf("line = %q, want since %s", line, newer)
	}
}

func TestAutoIncremental_PlainRunIsIgnored(t *testing.T) {
	repo, data := incrementalRepo(t)
	head, _ := git.RevParse(repo, "HEAD")
	plain := autoRecord(head)
	plain.Auto = false
	seedRecords(t, data, plain)
	if line := autoLine(t, repo); !strings.Contains(line, "affected since main ") {
		t.Errorf("line = %q, want since main", line)
	}
}

func TestAutoIncremental_OtherEpicIsIgnored(t *testing.T) {
	repo, data := incrementalRepo(t)
	head, _ := git.RevParse(repo, "HEAD")
	other := autoRecord(head)
	other.Epic = "epicy"
	seedRecords(t, data, other)
	if line := autoLine(t, repo); !strings.Contains(line, "affected since main ") {
		t.Errorf("line = %q, want since main", line)
	}
}

func TestAutoIncremental_KindFilteredRunIsIgnored(t *testing.T) {
	repo, data := incrementalRepo(t)
	head, _ := git.RevParse(repo, "HEAD")
	filtered := autoRecord(head)
	filtered.KindFilter = "test"
	seedRecords(t, data, filtered)
	if line := autoLine(t, repo); !strings.Contains(line, "affected since main ") {
		t.Errorf("line = %q, want since main", line)
	}
}

func TestAutoIncremental_NonAncestorHeadFallsBackToTrunk(t *testing.T) {
	repo, data := incrementalRepo(t)
	// After a rebase the old head is gone from the branch's history; git then
	// cannot tell it is an ancestor, whether or not the object still exists.
	seedRecords(t, data, autoRecord("1234567890abcdef1234567890abcdef12345678"))
	if line := autoLine(t, repo); !strings.Contains(line, "affected since main ") {
		t.Errorf("line = %q, want since main", line)
	}
}

func TestAutoIncremental_BrokenRecordFileFallsBackToTrunk(t *testing.T) {
	repo, data := incrementalRepo(t)
	testutil.Mkdir(t, filepath.Join(data, "check"))
	if err := os.WriteFile(check.RecordPath(data, "p"), []byte("not json\n{\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if line := autoLine(t, repo); !strings.Contains(line, "affected since main ") {
		t.Errorf("line = %q, want since main", line)
	}
}

func TestAutoIncremental_FullToggleIgnoresRecords(t *testing.T) {
	repo, data := incrementalRepo(t)
	head, _ := git.RevParse(repo, "HEAD")
	testutil.WriteFile(t, repo, ".gx/config.json", `{"affected-verify":"full"}`)
	testutil.CommitAll(t, repo, "full toggle")
	seedRecords(t, data, autoRecord(head))
	if line := autoLine(t, repo); !strings.HasPrefix(line, "auto: full (") {
		t.Errorf("line = %q, want full", line)
	}
}

func TestAutoRun_RecordHasAutoFlagPlainRunDoesNot(t *testing.T) {
	repo, data := registeredCheckRepo(t, `{"test":"true"}`)
	if out, code := runCheckMachine(t, quietMachine, repo, "--auto"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if out, code := runCheckCmd(t, repo, "--full", "--kind", "test"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	recs, err := check.ReadRecords(data, "p")
	if err != nil || len(recs) != 2 {
		t.Fatalf("records = %+v, err %v", recs, err)
	}
	if !recs[0].Auto || recs[1].Auto {
		t.Errorf("auto flags = %v, %v; want true, false", recs[0].Auto, recs[1].Auto)
	}
}
