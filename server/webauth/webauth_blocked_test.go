package webauth

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/elentok/gx/server/webtls"
	"github.com/elentok/gx/server/wire/ops"
)

func listBlocked(t *testing.T, g *Gate) ops.WebLoginList {
	t.Helper()
	rec := httptest.NewRecorder()
	g.webLoginsList(rec, httptest.NewRequest(http.MethodPost, webAuthPathLogins, nil))
	var out ops.WebLoginList
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return out
}

func TestLoginsBlockedHintFollowsMostRecentLogin(t *testing.T) {
	w, clock, _ := newStoreForTest(t)
	firstID, secondID, firstCookie, secret := twoLogins(t, w, clock)
	for id, name := range map[string]string{firstID: "Laptop", secondID: "Phone"} {
		if err := w.RenameLogin(id, name); err != nil {
			t.Fatal(err)
		}
	}
	secondCookie, err := loginTOTPOn(w, storeTestPassword, nextCode(clock, secret), "4.4.4.4", "ua")
	if err != nil {
		t.Fatal(err)
	}
	rows := []webtls.FailureRow{{IP: "9.9.9.9", Count: 2, Reason: "r"}}
	g := NewGate(Config{Store: w, Now: clock.Now, Blocked: func() []webtls.FailureRow { return rows }})

	// The new login (a third one, unnamed by us) and the first share the IP; the first was used last.
	clock.t = clock.t.Add(time.Minute)
	w.Lookup(secondCookie, "9.9.9.9")
	clock.t = clock.t.Add(time.Minute)
	w.Lookup(firstCookie, "9.9.9.9")
	got := listBlocked(t, g).Blocked
	if len(got) != 1 || got[0].PossiblyLogin != "Laptop" {
		t.Fatalf("blocked = %+v, want hint Laptop", got)
	}

	clock.t = clock.t.Add(time.Minute)
	w.Lookup(secondCookie, "9.9.9.9")
	got = listBlocked(t, g).Blocked
	if got[0].PossiblyLogin == "Laptop" || got[0].PossiblyLogin == "" {
		t.Fatalf("hint = %q after the other login was used, want its name", got[0].PossiblyLogin)
	}
}

func TestLoginsBlockedRowsPassThrough(t *testing.T) {
	w, clock, _ := newStoreForTest(t)
	twoLogins(t, w, clock)
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	rows := []webtls.FailureRow{
		{IP: "8.8.8.8", Time: at, Count: 3, Reason: "a", Versions: []uint16{tls.VersionTLS13}, Groups: []tls.CurveID{tls.X25519}},
		{IP: "8.8.8.8", Time: at, Count: 1, Reason: "b"},
	}
	g := NewGate(Config{Store: w, Now: clock.Now, Blocked: func() []webtls.FailureRow { return rows }})
	out := listBlocked(t, g)
	if len(out.Blocked) != 2 {
		t.Fatalf("%d rows, want 2", len(out.Blocked))
	}
	r := out.Blocked[0]
	if r.IP != "8.8.8.8" || !r.Time.Equal(at) || r.Count != 3 || r.Reason != "a" || r.PossiblyLogin != "" ||
		len(r.Versions) != 1 || r.Versions[0] != "TLS 1.3" || len(r.Groups) != 1 || r.Groups[0] != "X25519" {
		t.Fatalf("row = %+v", r)
	}
	if len(out.Logins) != 2 {
		t.Fatalf("%d logins, want 2", len(out.Logins))
	}
}

func TestLoginsBlockedCarriesGoErrorExceptForOther(t *testing.T) {
	w, clock, _ := newStoreForTest(t)
	rows := []webtls.FailureRow{
		{IP: "8.8.8.8", Kind: webtls.FailureNoPQ, Reason: "a", GoError: "tls: no group"},
		{IP: "8.8.8.9", Kind: webtls.FailureOther, Reason: "d tls: bad hello", GoError: "tls: bad hello"},
	}
	g := NewGate(Config{Store: w, Now: clock.Now, Blocked: func() []webtls.FailureRow { return rows }})
	got := listBlocked(t, g).Blocked
	if len(got) != 2 || got[0].Error != "tls: no group" || got[1].Error != "" {
		t.Fatalf("blocked = %+v, want error on the first row only", got)
	}
}

func TestLoginsBlockedNoRows(t *testing.T) {
	w, clock, _ := newStoreForTest(t)
	twoLogins(t, w, clock)
	g := NewGate(Config{Store: w, Now: clock.Now})
	if out := listBlocked(t, g); len(out.Blocked) != 0 {
		t.Fatalf("blocked = %+v, want none", out.Blocked)
	}
}
