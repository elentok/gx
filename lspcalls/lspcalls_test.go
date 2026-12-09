package lspcalls

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

func recordLine(t *testing.T, i int) []byte {
	t.Helper()
	b, err := json.Marshal(Record{Time: time.Date(2026, 12, 1, 0, i, 0, 0, time.UTC), Tool: "gopls", Position: fmt.Sprintf("a.go:%d:1", i)})
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

func positions(recs []Record) string {
	var out []string
	for _, r := range recs {
		out = append(out, strings.TrimSuffix(strings.TrimPrefix(r.Position, "a.go:"), ":1"))
	}
	return strings.Join(out, ",")
}

func TestRotationAtTheThresholdAndReadAcrossFiles(t *testing.T) {
	state := t.TempDir()
	path := Path(state)
	two := int64(2 * len(recordLine(t, 1)))
	for i := 1; i <= 5; i++ {
		appendLine(path, recordLine(t, i), two, MaxFiles)
	}
	for _, name := range []string{path, path + ".1", path + ".2"} {
		if _, err := os.Stat(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	recs, bad, err := Read(state)
	if err != nil || bad != 0 || positions(recs) != "1,2,3,4,5" {
		t.Errorf("read across files = %s, bad %d, err %v", positions(recs), bad, err)
	}
	// Two more lines rotate again: the oldest generation is dropped.
	appendLine(path, recordLine(t, 6), two, MaxFiles)
	appendLine(path, recordLine(t, 7), two, MaxFiles)
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Errorf("a fourth file exists: %v", err)
	}
	if recs, _, _ := Read(state); positions(recs) != "3,4,5,6,7" {
		t.Errorf("after the second rotation = %s", positions(recs))
	}
}

func TestConcurrentAppendsLoseNoLine(t *testing.T) {
	state := t.TempDir()
	path := Path(state)
	small := int64(3 * len(recordLine(t, 1)))
	const writers, each = 8, 25
	var wg sync.WaitGroup
	for w := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range each {
				// A large file count keeps every rotated line readable.
				appendLine(path, recordLine(t, w*each+i), small, 1000)
			}
		}()
	}
	wg.Wait()
	var recs []Record
	bad := 0
	for i := 999; i >= 0; i-- {
		name := path
		if i > 0 {
			name = fmt.Sprintf("%s.%d", path, i)
		}
		r, b, err := readFile(name)
		if err == nil {
			recs, bad = append(recs, r...), bad+b
		}
	}
	if len(recs) != writers*each || bad != 0 {
		t.Errorf("read %d records and %d bad lines, want %d and 0", len(recs), bad, writers*each)
	}
}

func TestRotationFailureStillAppends(t *testing.T) {
	state := t.TempDir()
	path := Path(state)
	one := int64(len(recordLine(t, 1)))
	// A non-empty directory where path.1 belongs makes every rotation fail.
	if err := os.MkdirAll(filepath.Join(path+".1", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		appendLine(path, recordLine(t, i), one, MaxFiles)
	}
	recs, _, err := Read(state)
	if err != nil || positions(recs) != "1,2,3" {
		t.Errorf("read = %s, %v", positions(recs), err)
	}
}

func TestReadWithOnlyARotatedFile(t *testing.T) {
	state := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(Path(state)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(state)+".1", recordLine(t, 4), 0o644); err != nil {
		t.Fatal(err)
	}
	if recs, _, err := Read(state); err != nil || positions(recs) != "4" {
		t.Errorf("read = %s, %v", positions(recs), err)
	}
}
