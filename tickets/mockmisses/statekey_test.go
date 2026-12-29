package mockmisses

import "testing"

func TestStateKey(t *testing.T) {
	t.Parallel()
	for text, key := range map[string]StateKey{
		"mocks/a.html|down":   {File: "mocks/a.html", State: "down"},
		"mocks/a|b.html|down": {File: "mocks/a|b.html", State: "down"},
		// A stored line with no "|" is kept as it is.
		"gone": {File: "gone"},
	} {
		if got := ParseStateKey(text); got != key {
			t.Errorf("ParseStateKey(%q) = %#v, want %#v", text, got, key)
		}
		if got := key.String(); got != text {
			t.Errorf("String of %#v = %q, want %q", key, got, text)
		}
	}
}
