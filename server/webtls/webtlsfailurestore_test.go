package webtls

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type storeClock struct{ t time.Time }

func (c *storeClock) now() time.Time          { return c.t }
func (c *storeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func openStore(t *testing.T, dir string, c *storeClock) *FailureStore {
	t.Helper()
	s, err := OpenFailureStore(FailureStoreConfig{Dir: dir, Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func failure(c *storeClock, ip string, kind FailureKind) HandshakeFailure {
	return HandshakeFailure{IP: ip, Kind: kind, GoError: "boom", Time: c.t,
		Versions: []uint16{tls.VersionTLS12}, Groups: []tls.CurveID{tls.X25519}}
}

func storeLines(t *testing.T, dir string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, failureFileName))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func newClock() *storeClock { return &storeClock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)} }

func TestFailureStore_RateLimitAndSkippedCounts(t *testing.T) {
	dir, c := t.TempDir(), newClock()
	s := openStore(t, dir, c)
	defer s.Close()

	if !s.RecordHandshakeFailure(failure(c, "1.1.1.1", FailureOther)) {
		t.Fatal("first failure was not written")
	}
	c.advance(10 * time.Second)
	if s.RecordHandshakeFailure(failure(c, "1.1.1.1", FailureOther)) {
		t.Fatal("second failure in the minute was written")
	}
	if got := len(storeLines(t, dir)); got != 1 {
		t.Fatalf("lines after two failures in a minute = %d, want 1", got)
	}
	c.advance(55 * time.Second)
	if !s.RecordHandshakeFailure(failure(c, "1.1.1.1", FailureOther)) {
		t.Fatal("failure in the next minute was not written")
	}
	lines := storeLines(t, dir)
	if len(lines) != 2 || !strings.Contains(lines[1], `"skipped":1`) {
		t.Fatalf("second line must carry skipped=1: %q", lines)
	}
	if rows := s.Rows(); len(rows) != 1 || rows[0].Count != 3 {
		t.Fatalf("rows = %+v, want one row with count 3", rows)
	}
}

func TestFailureStore_MinuteEndWritesSummaryAndDropsKey(t *testing.T) {
	dir, c := t.TempDir(), newClock()
	s := openStore(t, dir, c)
	defer s.Close()
	s.RecordHandshakeFailure(failure(c, "1.1.1.1", FailureOther))
	s.RecordHandshakeFailure(failure(c, "1.1.1.1", FailureOther))
	s.RecordHandshakeFailure(failure(c, "2.2.2.2", FailureOther)) // no skipped: no summary

	s.Sweep()
	if got := len(storeLines(t, dir)); got != 2 {
		t.Fatalf("sweep inside the minute wrote lines: %d", got)
	}
	c.advance(time.Minute)
	s.Sweep()
	lines := storeLines(t, dir)
	if len(lines) != 3 || !strings.Contains(lines[2], `"summary":true`) || !strings.Contains(lines[2], `"skipped":1`) {
		t.Fatalf("want one summary line with skipped=1: %q", lines)
	}
	if len(s.limits) != 0 {
		t.Fatalf("keys left in memory: %d", len(s.limits))
	}
	if !s.RecordHandshakeFailure(failure(c, "1.1.1.1", FailureOther)) {
		t.Fatal("a dropped key must write again")
	}
	if got := storeLines(t, dir); !strings.Contains(got[3], `"ip":"1.1.1.1"`) || strings.Contains(got[3], "skipped") {
		t.Fatalf("new line after the drop must carry no skipped count: %q", got[3])
	}
}

func TestFailureStore_KeysAreIPAndKind(t *testing.T) {
	dir, c := t.TempDir(), newClock()
	s := openStore(t, dir, c)
	defer s.Close()
	a := failure(c, "1.1.1.1", FailureOther)
	for _, f := range []HandshakeFailure{a, failure(c, "2.2.2.2", FailureOther), failure(c, "1.1.1.1", FailureNoPQ)} {
		if !s.RecordHandshakeFailure(f) {
			t.Errorf("%s/%s shared a limit with another key", f.IP, f.Kind)
		}
	}
	a.GoError = "different text"
	if s.RecordHandshakeFailure(a) {
		t.Error("different Go error text must share the key")
	}
	alert := failure(c, "1.1.1.1", FailureClientAlert)
	alert.Alert = "bad certificate"
	other := alert
	other.Alert = "unknown ca"
	if !s.RecordHandshakeFailure(alert) || !s.RecordHandshakeFailure(other) {
		t.Error("different alert names must not share a limit")
	}
}

func TestFailureStore_CloseFlushesSkippedAndRestartKeepsRows(t *testing.T) {
	dir, c := t.TempDir(), newClock()
	s := openStore(t, dir, c)
	for i := range 4 {
		f := failure(c, "1.1.1.1", FailureOther)
		f.GoError = fmt.Sprint("err ", i)
		s.RecordHandshakeFailure(f)
		c.advance(time.Second)
	}
	s.RecordHandshakeFailure(failure(c, "3.3.3.3", FailureTLS12Only))
	c.advance(time.Second)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	before := s.Rows()
	lines := storeLines(t, dir)
	if !strings.Contains(lines[len(lines)-1], `"summary":true`) {
		t.Fatalf("close must flush skipped counts: %q", lines)
	}
	if before[1].Count != 4 || before[1].GoError != "err 3" {
		t.Fatalf("row = %+v, want count 4 and the latest error", before[1])
	}

	s2 := openStore(t, dir, c)
	defer s2.Close()
	if after := s2.Rows(); !reflect.DeepEqual(after, before) {
		t.Fatalf("rows after restart differ:\n before %+v\n after  %+v", before, after)
	}
	if len(before) != 2 || before[0].IP != "3.3.3.3" {
		t.Fatalf("rows = %+v", before)
	}
}

func TestFailureStore_RowsOrderCapAndCutoff(t *testing.T) {
	dir, c := t.TempDir(), newClock()
	s := openStore(t, dir, c)
	defer s.Close()
	s.RecordHandshakeFailure(failure(c, "9.9.9.9", FailureOther)) // will be 8 days old
	c.advance(8 * 24 * time.Hour)
	for i := range 105 {
		s.RecordHandshakeFailure(failure(c, fmt.Sprintf("10.0.0.%d", i), FailureOther))
		c.advance(time.Second)
	}
	rows := s.Rows()
	if len(rows) != 100 {
		t.Fatalf("rows = %d, want 100", len(rows))
	}
	if rows[0].IP != "10.0.0.104" || rows[99].IP != "10.0.0.5" {
		t.Fatalf("not newest first: %s ... %s", rows[0].IP, rows[99].IP)
	}
	c.advance(7 * 24 * time.Hour)
	if got := s.Rows(); len(got) != 0 {
		t.Fatalf("rows older than 7 days kept: %d", len(got))
	}
}

func TestFailureStore_SweepDropsOldRowsAndMapIsCapped(t *testing.T) {
	dir, c := t.TempDir(), newClock()
	s := openStore(t, dir, c)
	defer s.Close()
	s.RecordHandshakeFailure(failure(c, "9.9.9.9", FailureOther))
	c.advance(8 * 24 * time.Hour)
	s.Sweep()
	if n := len(s.rows); n != 0 {
		t.Fatalf("rows after sweep = %d, want 0", n)
	}
	const capRows = 4 * failureRowsMax
	for i := range capRows + 50 {
		s.RecordHandshakeFailure(failure(c, fmt.Sprintf("10.0.%d.%d", i/250, i%250), FailureOther))
		c.advance(time.Second)
	}
	if n := len(s.rows); n != capRows {
		t.Fatalf("rows = %d, want cap %d", n, capRows)
	}
	if _, ok := s.rows[(failureLine{IP: "10.0.0.0", Kind: FailureOther}).key()]; ok {
		t.Fatal("oldest row kept")
	}
}

func TestFailureStore_RebuildDropsOldRows(t *testing.T) {
	dir, c := t.TempDir(), newClock()
	s := openStore(t, dir, c)
	s.RecordHandshakeFailure(failure(c, "9.9.9.9", FailureOther))
	s.Close()
	c.advance(8 * 24 * time.Hour)
	s = openStore(t, dir, c)
	defer s.Close()
	if n := len(s.rows); n != 0 {
		t.Fatalf("rebuilt rows = %d, want 0", n)
	}
}

func TestFailureStore_FileIsBounded(t *testing.T) {
	dir, c := t.TempDir(), newClock()
	s := openStore(t, dir, c)
	defer s.Close()
	big := strings.Repeat("x", 4000)
	for i := range 1500 { // ~6 MB
		f := failure(c, fmt.Sprintf("10.1.%d.%d", i/250, i%250), FailureOther)
		f.GoError = big
		s.RecordHandshakeFailure(f)
	}
	entries, _ := filepath.Glob(filepath.Join(dir, failureFileName+"*"))
	if len(entries) != 3 {
		t.Fatalf("files = %v, want 3", entries)
	}
	for _, p := range entries {
		if info, _ := os.Stat(p); info.Size() > 1<<20 {
			t.Errorf("%s is %d bytes", p, info.Size())
		}
	}
}

func TestSniffListener_LogsOnlyWrittenLines(t *testing.T) {
	dir, c := t.TempDir(), newClock()
	s := openStore(t, dir, c)
	defer s.Close()
	var buf lockedBuffer
	l := &sniffListener{log: slog.New(slog.NewTextHandler(&buf, nil)), sink: s}
	record := func() {
		a, b := net.Pipe()
		defer a.Close()
		defer b.Close()
		l.recordFailure(a, errors.New("boom"), nil, false)
	}
	record()
	record()
	if got := strings.Count(buf.String(), "web handshake refused"); got != 1 {
		t.Fatalf("log lines = %d, want 1: %s", got, buf.String())
	}
	if !bytes.Contains([]byte(buf.String()), []byte("reason=")) {
		t.Fatalf("log line lacks reason: %s", buf.String())
	}
}
