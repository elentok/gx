package migrations

import (
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/transcript"
)

func TestBackfillGrillingSkipsAMarkedRecord(t *testing.T) {
	dirs, root, _ := attrStore(t)
	home, _ := dirs.Home()
	folder := t.TempDir()
	testutil.WriteFile(t, root, "project.json", `{"repo":`+strconv.Quote(folder)+`,"vcs":"none"}`)
	// A Design transcript of the project's folder that has no record yet.
	testutil.WriteFile(t, filepath.Dir(transcript.PathIn(home, folder, "tx")), "tx.jsonl",
		`{"type":"user","timestamp":"2026-01-01T10:00:00Z","message":{"content":"<command-name>/gx-design</command-name><command-args>mapped</command-args>"}}`+"\n")
	before, err := backfillGrilling(dirs, root, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 1 {
		t.Fatalf("changes without a marked record = %+v, want the one transcript", before)
	}
	recDir, _ := conversations.DirIn(dirs)
	if err := conversations.Save(recDir, conversations.Record{ID: "tx", Harness: "claude", Kind: conversations.KindSession}); err != nil {
		t.Fatal(err)
	}

	after, err := backfillGrilling(dirs, root, true)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(after, before) {
		t.Errorf("changes with a marked record = %+v, want %+v", after, before)
	}
}
