package check

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
)

func TestReadRecordsAndReadHistory_Windows(t *testing.T) {
	data := t.TempDir()
	at := func(days int) string {
		return time.Now().Add(-time.Duration(days) * 24 * time.Hour).UTC().Format(time.RFC3339)
	}
	path := RecordPath(data, "p")
	testutil.Mkdir(t, filepath.Dir(path))
	lines := `{"run":"d91","time":"` + at(91) + `"}` + "\n" +
		`{"run":"d31","time":"` + at(31) + `"}` + "\n" +
		`{"run":"unparsed","time":"t"}` + "\n" +
		`{"run":"d29","time":"` + at(29) + `"}` + "\n"
	if err := os.WriteFile(path, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	runs := func(recs []Record, err error) []string {
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range recs {
			out = append(out, r.Run)
		}
		return out
	}
	if got, want := runs(ReadRecords(data, "p")), []string{"unparsed", "d29"}; !slices.Equal(got, want) {
		t.Errorf("ReadRecords = %v, want %v", got, want)
	}
	if got, want := runs(ReadHistory(data, "p")), []string{"d31", "unparsed", "d29"}; !slices.Equal(got, want) {
		t.Errorf("ReadHistory = %v, want %v", got, want)
	}
}
