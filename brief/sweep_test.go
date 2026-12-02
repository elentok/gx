package brief

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSweepIndex_KeepsLongLineAndLaterLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, indexName)
	past := time.Now().Add(-30 * 24 * time.Hour)
	expired := fmt.Sprintf(`{"time":%q,"tool":"old"}`+"\n", past.Format(time.RFC3339))
	long := `{"tool":"` + strings.Repeat("x", 1<<20) + `"}` + "\n"
	later := "not json\r\n"
	if err := os.WriteFile(path, []byte(expired+long+later), 0o644); err != nil {
		t.Fatal(err)
	}

	sweepIndex(dir, time.Now().Add(-Retention))

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := long + later; string(got) != want {
		t.Errorf("index is %d bytes, want the %d bytes of the long and later lines", len(got), len(want))
	}
}

func TestSweepIndex_KeepsConcurrentAppends(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, indexName)
	past := time.Now().Add(-30 * 24 * time.Hour)
	var seed strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&seed, `{"time":%q,"tool":"old"}`+"\n", past.Format(time.RFC3339))
	}
	if err := os.WriteFile(path, []byte(seed.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	const appends = 100
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < appends; i++ {
			e := indexEntry{Time: time.Now().Format(time.RFC3339), Tool: fmt.Sprintf("new%d", i)}
			if err := appendIndex(path, e); err != nil {
				t.Error(err)
			}
		}
	}()
	for i := 0; i < 50; i++ {
		sweepIndex(dir, time.Now().Add(-Retention))
	}
	wg.Wait()
	sweepIndex(dir, time.Now().Add(-Retention))

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for i := 0; i < appends; i++ {
		if !strings.Contains(got, fmt.Sprintf(`"new%d"`, i)) {
			t.Fatalf("appended line %d lost", i)
		}
	}
	if strings.Contains(got, `"old"`) {
		t.Error("old lines survived the sweep")
	}
}
