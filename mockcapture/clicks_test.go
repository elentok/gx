package mockcapture

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSetBuildClicks_ChangesOnlyTheStatesBuildClicks(t *testing.T) {
	var src strings.Builder
	attrs := ` data-mock-scenario="s" data-mock-clicks="[&#34;#a&#34;]" data-mock-build-clicks="[&#34;#a&#34;]"`
	writeSection(&src, "menu", 390, 844, attrs, `<b data-mock-part="pill">it's &amp; data-mock-build-clicks="x"</b>`)
	writeSection(&src, "menu", 390, 844, attrs+` data-mock-left-out="strip" hidden`, `<b></b>`)
	writeSection(&src, "other", 390, 844, attrs, `<i></i>`)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	got, err := SetBuildClicks([]byte(src.String()), "menu", []string{`[title="B"]`}, "p:e/02", at)
	if err != nil {
		t.Fatal(err)
	}

	old := `data-mock-build-clicks="[&#34;#a&#34;]"`
	changed := `data-mock-build-clicks="[&#34;[title=\&#34;B\&#34;]&#34;]"` +
		` data-mock-build-clicks-by="p:e/02" data-mock-build-clicks-time="2026-01-02T03:04:05Z"`
	// The first two sections are the state and its variant.
	want := strings.Replace(src.String(), old, changed, 2)
	if string(got) != want {
		t.Fatalf("SetBuildClicks =\n%s\nwant\n%s", got, want)
	}

	// A second change replaces the record and does not add one.
	again, err := SetBuildClicks(got, "menu", []string{"#a"}, "p:e/02", at)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(again), "data-mock-build-clicks-by="); n != 2 {
		t.Errorf("who records = %d, want 2:\n%s", n, again)
	}

	before, err := Parse([]byte(src.String()))
	if err != nil {
		t.Fatal(err)
	}
	after, err := Parse(again)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("Parse = %+v, want %+v", after, before)
	}
}

func TestSetBuildClicks_ReplacesASingleQuotedList(t *testing.T) {
	var src strings.Builder
	old := `data-mock-build-clicks='["#a"]'`
	writeSection(&src, "menu", 390, 844, ` data-mock-scenario="s" `+old, `<b></b>`)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	got, err := SetBuildClicks([]byte(src.String()), "menu", []string{"#b"}, "p:e/02", at)
	if err != nil {
		t.Fatal(err)
	}

	changed := `data-mock-build-clicks="[&#34;#b&#34;]"` +
		` data-mock-build-clicks-by="p:e/02" data-mock-build-clicks-time="2026-01-02T03:04:05Z"`
	want := strings.Replace(src.String(), old, changed, 1)
	if string(got) != want {
		t.Fatalf("SetBuildClicks =\n%s\nwant\n%s", got, want)
	}
}
