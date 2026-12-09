package lspcalls

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAppendAndRead(t *testing.T) {
	state := t.TempDir()
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i := range 3 {
		Append(state, Record{Time: base.Add(time.Duration(i) * time.Hour), Tool: "gopls", Status: StatusOK})
	}
	f, err := os.OpenFile(Path(state), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("not json\n")
	_ = f.Close()
	recs, bad, err := Read(state)
	if err != nil || bad != 1 || len(recs) != 3 || !recs[1].Time.Equal(base.Add(time.Hour)) {
		t.Errorf("Read = %+v, bad %d, err %v", recs, bad, err)
	}
}

func TestReadMissingLog(t *testing.T) {
	if _, _, err := Read(t.TempDir()); !os.IsNotExist(err) {
		t.Errorf("err = %v, want not exist", err)
	}
}

func TestAppendFailureIsDropped(t *testing.T) {
	state := t.TempDir()
	// A file where the logs directory belongs.
	if err := os.WriteFile(filepath.Join(state, "logs"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	Append(state, Record{Time: time.Now(), Tool: "gopls"})
}
