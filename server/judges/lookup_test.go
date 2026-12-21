package judges

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/tickets"
)

type oneStore string

func (s oneStore) Dir(project string) (string, error) { return filepath.Join(string(s), project), nil }

func (s oneStore) ProjectFile(string) (config.ProjectFile, error) { return config.ProjectFile{}, nil }

func TestFixBatch_MapsTheWorkLimit(t *testing.T) {
	fb := func(string) config.FixBatchConfig { return config.FixBatchConfig{MaxFollowUps: 3, MaxWorkTokens: 1234} }
	if got := (&publisher{d: Deps{FixBatch: fb}}).fixBatch("proj").MaxWork; got != 1234 {
		t.Errorf("MaxWork = %d, want 1234", got)
	}
}

// What reaches the disk after a lookup's first read stays unseen, which is how
// the test knows nothing was read again.
func TestLookup_ReadsAProjectAndItsArchiveOnce(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	// servertest imports this package, so the ticket is written by hand.
	write := func(epic, id string) {
		issues := filepath.Join(store, "proj", epic, "issues")
		if err := os.MkdirAll(issues, 0o755); err != nil {
			t.Fatal(err)
		}
		text := "---\nid: \"" + id + "\"\nstatus: cancelled\ntype: implement\n---\n\n# closed\n"
		if err := os.WriteFile(filepath.Join(issues, id+"-closed.md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	archived := filepath.Join(".archive", "old")
	write(archived, "01")
	write("later", "01")
	l := newLookup(oneStore(store))
	locate := func(epic, id string) error {
		_, err := l.locate(tickets.Address{Project: "proj", Epic: epic, ID: id})
		return err
	}
	if err := locate("old", "01"); err != nil {
		t.Fatal(err)
	}

	write(archived, "02")
	write("later", "02")

	for _, epic := range []string{"old", "later"} {
		var unresolved *tickets.AddressError
		if err := locate(epic, "02"); !errors.As(err, &unresolved) {
			t.Errorf("locate %s/02 = %v, want it unseen", epic, err)
		}
	}
}
