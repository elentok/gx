package webauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// rotationLogin sets up one web login whose device has sent its first value.
func rotationLogin(t *testing.T) (w *WebAuth, clock *storeClock, dir, cookie, id string) {
	t.Helper()
	w, clock, dir = newStoreForTest(t)
	cookie, _ = finishStoreSetup(t, w, clock)
	wantMatch(t, w, cookie, ValueCurrent)
	return w, clock, dir, cookie, w.List()[0].ID
}

func wantMatch(t *testing.T, w *WebAuth, cookie string, want ValueMatch) {
	t.Helper()
	if _, got := w.LookupValue(cookie, "1.1.1.1", nil); got != want {
		t.Fatalf("LookupValue = %d, want %d", got, want)
	}
}

// mustRotate swaps the value of the login whose device holds cookie.
func mustRotate(t *testing.T, w *WebAuth, id, cookie string) string {
	t.Helper()
	next, swapped, err := w.RefreshValue(id, cookie, true)
	if !swapped || err != nil {
		t.Fatalf("RefreshValue = %v, %v, want a new value", swapped, err)
	}
	return next
}

func wantNotDue(t *testing.T, w *WebAuth, id, cookie string) {
	t.Helper()
	if got, swapped, err := w.RefreshValue(id, cookie, true); got != cookie || swapped || err != nil {
		t.Fatalf("RefreshValue = %q, %v, %v, want not due", got, swapped, err)
	}
}

// jsonStrings returns every string value in a decoded JSON document.
func jsonStrings(v any) []string {
	var out []string
	switch v := v.(type) {
	case string:
		out = append(out, v)
	case []any:
		for _, item := range v {
			out = append(out, jsonStrings(item)...)
		}
	case map[string]any:
		for _, item := range v {
			out = append(out, jsonStrings(item)...)
		}
	}
	return out
}

func TestWebAuthStoreRotationFileAloneGivesNoLiveValue(t *testing.T) {
	t.Parallel()
	w, clock, dir, old, id := rotationLogin(t)
	clock.t = clock.t.Add(webValueRotationAge)
	mustRotate(t, w, id, old)

	var file any
	if err := json.Unmarshal([]byte(readStoreFile(t, dir)), &file); err != nil {
		t.Fatal(err)
	}
	reopened := openStoreForTest(t, dir, clock)
	// The control: the store does accept a value, so a refusal below means something.
	wantMatch(t, reopened, old, ValuePrevious)
	values := jsonStrings(file)
	for _, encodedKey := range values {
		key, err := base64.StdEncoding.DecodeString(encodedKey)
		if err != nil {
			continue
		}
		for _, message := range values {
			mac := hmac.New(sha256.New, key)
			mac.Write([]byte(message))
			candidate := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
			if _, got := reopened.LookupValue(candidate, "1.1.1.1", nil); got != ValueUnknown {
				t.Fatalf("value computed from key %q and message %q matched as %d", encodedKey, message, got)
			}
		}
	}
}

func TestWebAuthStoreRotationPreviousValueDerivesTheCurrentOneAfterReopen(t *testing.T) {
	t.Parallel()
	w, clock, dir, old, id := rotationLogin(t)
	clock.t = clock.t.Add(webValueRotationAge)
	next := mustRotate(t, w, id, old)

	got, swapped, err := openStoreForTest(t, dir, clock).RefreshValue(id, old, true)
	if got != next || swapped || err != nil {
		t.Fatalf("RefreshValue(previous) = %q, %v, %v, want %q, false, nil", got, swapped, err, next)
	}
}

func TestWebAuthStoreRotationEachSwapSavesAFreshKey(t *testing.T) {
	t.Parallel()
	w, clock, dir, old, id := rotationLogin(t)
	savedKey := func() string {
		var file struct {
			ValueKey string `json:"value_key"`
			Logins   []struct {
				ValueKey string `json:"value_key"`
			} `json:"logins"`
		}
		if err := json.Unmarshal([]byte(readStoreFile(t, dir)), &file); err != nil {
			t.Fatal(err)
		}
		if file.ValueKey != "" {
			t.Errorf("the file holds a file-wide key")
		}
		return file.Logins[0].ValueKey
	}

	clock.t = clock.t.Add(webValueRotationAge)
	second := mustRotate(t, w, id, old)
	first := savedKey()
	wantMatch(t, w, second, ValueCurrent)
	clock.t = clock.t.Add(webValueRotationAge)
	mustRotate(t, w, id, second)
	if next := savedKey(); first == "" || next == "" || next == first {
		t.Fatalf("saved keys %q then %q, want a fresh key at each swap", first, next)
	}
}

func readStoreFile(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, webAuthFileName))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func valueHash(cookie string) string {
	sum := sha256.Sum256([]byte(cookie))
	return hex.EncodeToString(sum[:])
}
