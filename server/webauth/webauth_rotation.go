package webauth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"time"

	"github.com/elentok/gx/server/wire/ops"
)

const (
	webValueRotationAge     = 24 * time.Hour
	webValueGrace           = 5 * time.Minute
	webRetiredValueLifetime = 90 * 24 * time.Hour
	webValueKeyBytes        = 32
)

// ValueMatch says how a cookie value matched the store.
type ValueMatch int

const (
	// ValueUnknown is a value never seen, or one whose login is idle too long.
	ValueUnknown ValueMatch = iota
	// ValueCurrent is the login's newest value.
	ValueCurrent
	// ValuePrevious is the value before the newest one, inside its grace.
	ValuePrevious
	// ValueReplaced is an older value the server still remembers.
	ValueReplaced
)

// accepted reports whether a value that matched like this signs a request in.
func (m ValueMatch) accepted() bool { return m == ValueCurrent || m == ValuePrevious }

// webRetiredValue is the hash of a value that a swap retired.
type webRetiredValue struct {
	Hash string    `json:"hash"`
	At   time.Time `json:"at"`
}

// RefreshValue returns the value the device that sent cookie should hold now.
// For the current value it swaps when mayRotate is true and the swap is due; for
// the previous one it derives the current value again. It returns "" when the
// login is gone or the value cannot be derived. A swap is on disk before it
// returns; a failed one changes nothing and returns cookie with the error.
func (w *WebAuth) RefreshValue(id, cookie string, mayRotate bool) (current string, swapped bool, err error) {
	sum := sha256.Sum256([]byte(cookie))
	w.mu.Lock()
	defer w.mu.Unlock()
	i := slices.IndexFunc(w.file.Logins, func(rec *webLoginRecord) bool { return rec.ID == id })
	if i < 0 {
		return "", false, nil
	}
	rec := w.file.Logins[i]
	if sameHash(rec.CookieHash, sum[:]) {
		if !mayRotate || !rec.swapDue(w.now()) {
			return cookie, false, nil
		}
		value, err := w.swapLocked(i, cookie)
		if err != nil {
			return cookie, false, err
		}
		return value, true, nil
	}
	if sameHash(rec.PrevHash, sum[:]) && rec.ValueKey != nil {
		if value, hash := swappedValue(rec.ValueKey, cookie); hash == rec.CookieHash {
			return value, false, nil
		}
	}
	return "", false, nil
}

// swapLocked replaces the current value, cookie, of the login at index i.
func (w *WebAuth) swapLocked(i int, cookie string) (string, error) {
	now := w.now()
	old := w.file.Logins[i]
	// A copy, so a failed save leaves the record as it was.
	rec := *old
	// A fresh key, so an old copy of the file does not help with later swaps.
	rec.ValueKey = make([]byte, webValueKeyBytes)
	if _, err := rand.Read(rec.ValueKey); err != nil {
		return "", err
	}
	value, hash := swappedValue(rec.ValueKey, cookie)
	rec.Retired = unexpiredRetired(old.Retired, now)
	if old.PrevHash != "" {
		rec.Retired = append(rec.Retired, webRetiredValue{Hash: old.PrevHash, At: now})
	}
	rec.PrevHash, rec.CookieHash = old.CookieHash, hash
	rec.ValueMade, rec.ValueSeen = now, time.Time{}
	rec.savedAt = rec.LastUsed
	next := w.file
	next.Logins = slices.Clone(w.file.Logins)
	next.Logins[i] = &rec
	if err := w.commitLocked(next); err != nil {
		return "", err
	}
	return value, nil
}

// swappedValue is the value that replaces replaced. It is derived, not random,
// so the server can compute it again from what a device on the replaced value
// sends, even after a restart. The raw replaced value is never on disk, so a
// copy of the file alone does not give the new one. Accepted limit: someone with
// a current copy of the file and also the raw previous value can compute the
// current one.
func swappedValue(key []byte, replaced string) (value, hash string) {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(replaced))
	value = base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	sum := sha256.Sum256([]byte(value))
	return value, hex.EncodeToString(sum[:])
}

// LookupValue finds the web login for a cookie and says which of its values
// matched. An accepted value renews the login's last used time, and records the
// TLS version and key-exchange group when cs is not nil. A login idle for
// webLoginIdleLimit is dropped. For ValueReplaced it returns the login and
// leaves it untouched: signing it out also has to end its event streams, which
// is the caller's job.
func (w *WebAuth) LookupValue(cookie, ip string, cs *tls.ConnectionState) (ops.WebLogin, ValueMatch) {
	sum := sha256.Sum256([]byte(cookie))
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	var found *webLoginRecord
	match := ValueUnknown
	for _, rec := range w.file.Logins {
		if m := rec.match(sum[:], now); m != ValueUnknown {
			found, match = rec, m
		}
	}
	switch match {
	case ValueUnknown:
		return ops.WebLogin{}, ValueUnknown
	case ValueReplaced:
		return w.viewLocked(found), ValueReplaced
	}
	if now.Sub(found.LastUsed) >= webLoginIdleLimit {
		w.dropLoginLocked(found.ID)
		return ops.WebLogin{}, ValueUnknown
	}
	if match == ValueCurrent && found.ValueSeen.IsZero() {
		found.ValueSeen = now
	}
	found.LastUsed, found.LastIP = now, ip
	if cs != nil {
		found.TLSVersion, found.TLSGroup = tls.VersionName(cs.Version), cs.CurveID.String()
	}
	if now.Sub(found.savedAt) >= webLoginWriteInterval {
		w.saveUseLocked(now)
	}
	return w.viewLocked(found), match
}

// saveUseLocked writes what lookups changed in memory. A failed write is tried
// again by a later lookup.
func (w *WebAuth) saveUseLocked(now time.Time) {
	for _, rec := range w.file.Logins {
		rec.Retired = unexpiredRetired(rec.Retired, now)
	}
	if err := saveWebAuthFile(w.dir, w.file); err != nil {
		return
	}
	for _, rec := range w.file.Logins {
		rec.savedAt = rec.LastUsed
	}
}

func (rec *webLoginRecord) swapDue(now time.Time) bool {
	if now.Sub(rec.ValueMade) < webValueRotationAge || rec.ValueSeen.IsZero() {
		return false
	}
	return rec.PrevHash == "" || !rec.graceOpen(now)
}

// graceOpen reports whether the previous value is still accepted.
func (rec *webLoginRecord) graceOpen(now time.Time) bool {
	return rec.ValueSeen.IsZero() || now.Sub(rec.ValueSeen) < webValueGrace
}

func (rec *webLoginRecord) match(sum []byte, now time.Time) ValueMatch {
	switch {
	case sameHash(rec.CookieHash, sum):
		return ValueCurrent
	case sameHash(rec.PrevHash, sum):
		if rec.graceOpen(now) {
			return ValuePrevious
		}
		// The newest value was made by the swap that replaced this one.
		if now.Sub(rec.ValueMade) < webRetiredValueLifetime {
			return ValueReplaced
		}
	}
	for _, old := range rec.Retired {
		if sameHash(old.Hash, sum) && now.Sub(old.At) < webRetiredValueLifetime {
			return ValueReplaced
		}
	}
	return ValueUnknown
}

func sameHash(stored string, sum []byte) bool {
	want, err := hex.DecodeString(stored)
	return err == nil && subtle.ConstantTimeCompare(want, sum) == 1
}

// unexpiredRetired returns a new slice, so records that share the old one keep it.
func unexpiredRetired(retired []webRetiredValue, now time.Time) []webRetiredValue {
	var kept []webRetiredValue
	for _, old := range retired {
		if now.Sub(old.At) < webRetiredValueLifetime {
			kept = append(kept, old)
		}
	}
	return kept
}

// newCookieValue returns a cookie value and the hex SHA-256 the store keeps.
func newCookieValue() (value, hash string, err error) {
	raw := make([]byte, webCookieBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	value = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(value))
	return value, hex.EncodeToString(sum[:]), nil
}
