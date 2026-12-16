package digestcut_test

import (
	"strings"
	"testing"

	"github.com/elentok/gx/digestcut"
)

func TestShow_RedactsBeforeCutting(t *testing.T) {
	const secret = "SECRET-TOKEN-VALUE"
	// The secret straddles the character cut of one very wide line.
	body := strings.Repeat("a", 1990) + secret + strings.Repeat("b", 4000)
	d := digestcut.New(strings.NewReplacer(secret, "[x]"))

	shown, _ := d.Show(body, body)

	if strings.Contains(shown, "SECRET") || strings.Contains(shown, "VALUE") {
		t.Errorf("shown holds part of the secret: %.100q...", shown[1900:])
	}
}

func TestShow_RepeatMarker(t *testing.T) {
	redact := strings.NewReplacer("hunter2", "[x]")

	t.Run("same key twice marks the second and still shows it", func(t *testing.T) {
		d := digestcut.New(redact)
		if _, marker := d.Show("k", "first line\nmore"); marker != "" {
			t.Fatalf("first marker = %q, want none", marker)
		}
		shown, marker := d.Show("k", "first line\nmore")
		want := "(same output as an earlier result that starts: first line)"
		if marker != want || shown != "first line\nmore" {
			t.Errorf("Show = (%q, %q), want shown text and %q", shown, marker, want)
		}
	})

	t.Run("marker holds no secret", func(t *testing.T) {
		d := digestcut.New(redact)
		d.Show("k", "pw hunter2")
		_, marker := d.Show("k", "pw hunter2")
		if strings.Contains(marker, "hunter2") || !strings.Contains(marker, "pw [x]") {
			t.Errorf("marker = %q, want the redacted line", marker)
		}
	})

	t.Run("same body under another key gives no marker", func(t *testing.T) {
		d := digestcut.New(redact)
		d.Show("k1", "body")
		if _, marker := d.Show("k2", "body"); marker != "" {
			t.Errorf("marker = %q, want none", marker)
		}
	})

	t.Run("blank body never gives a marker", func(t *testing.T) {
		d := digestcut.New(redact)
		d.Show("k", " \n")
		if _, marker := d.Show("k", " \n"); marker != "" {
			t.Errorf("marker = %q, want none", marker)
		}
	})
}

func TestRepeatRead_MarksOnlyTheSamePathWithTheSameBody(t *testing.T) {
	d := digestcut.New(strings.NewReplacer())
	if _, ok := d.RepeatRead("a.go", "body"); ok {
		t.Fatal("first read marked")
	}
	if _, ok := d.RepeatRead("b.go", "body"); ok {
		t.Error("other path marked")
	}
	if _, ok := d.RepeatRead("a.go", "other"); ok {
		t.Error("other body marked")
	}
	if marker, ok := d.RepeatRead("a.go", "body"); !ok || !strings.Contains(marker, "a.go") {
		t.Errorf("RepeatRead = (%q, %t), want a marker naming a.go", marker, ok)
	}
}
