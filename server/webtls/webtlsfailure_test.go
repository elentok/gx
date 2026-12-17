package webtls

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type fakeSink struct {
	mu sync.Mutex
	ch chan HandshakeFailure
}

func newFakeSink() *fakeSink { return &fakeSink{ch: make(chan HandshakeFailure, 8)} }

func (s *fakeSink) RecordHandshakeFailure(f HandshakeFailure) bool { s.ch <- f; return true }

func (s *fakeSink) next(t *testing.T) HandshakeFailure {
	t.Helper()
	select {
	case f := <-s.ch:
		return f
	case <-time.After(5 * time.Second):
		t.Fatal("no failure recorded")
	}
	return HandshakeFailure{}
}

func (s *fakeSink) none(t *testing.T) {
	t.Helper()
	select {
	case f := <-s.ch:
		t.Fatalf("unexpected failure recorded: %+v", f)
	case <-time.After(300 * time.Millisecond):
	}
}

func withLog(log *slog.Logger) SniffOption { return func(l *sniffListener) { l.log = log } }

func TestSniffListener_ClassifiesRefusals(t *testing.T) {
	tls12 := &tls.Config{MaxVersion: tls.VersionTLS12}
	classical := &tls.Config{CurvePreferences: []tls.CurveID{tls.X25519}}
	tests := []struct {
		name   string
		strict bool
		cfg    *tls.Config
		verify bool
		kind   FailureKind
		reason string
		alert  string
	}{
		{name: "tls12 strict", strict: true, cfg: tls12, kind: FailureTLS12Only,
			reason: "This client only supports TLS 1.2 or older. Strict mode needs TLS 1.3."},
		{name: "classical strict", strict: true, cfg: classical, kind: FailureNoPQ,
			reason: "This client has no post-quantum key exchange (ML-KEM). Strict mode needs one."},
		{name: "untrusted root", strict: true, cfg: &tls.Config{}, verify: true, kind: FailureClientAlert, alert: "bad certificate",
			reason: "The client stopped the handshake and sent this alert: bad certificate."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sink := newFakeSink()
			addr, strict, _ := strictFixture(t, WithFailureSink(sink))
			strict.Store(tc.strict)
			cfg := tc.cfg.Clone()
			var err error
			if tc.verify {
				_, err = tls.Dial("tcp", addr, cfg)
			} else {
				_, err = dialTLS(addr, cfg)
			}
			if err == nil {
				t.Fatal("handshake succeeded")
			}
			f := sink.next(t)
			if f.Kind != tc.kind || f.Reason() != tc.reason || f.Alert != tc.alert {
				t.Errorf("got kind %q reason %q alert %q", f.Kind, f.Reason(), f.Alert)
			}
			if f.IP != "127.0.0.1" || !f.Strict || f.Time.IsZero() || f.GoError == "" {
				t.Errorf("bad fields: %+v", f)
			}
			if len(f.Versions) == 0 || len(f.Groups) == 0 {
				t.Errorf("hello not recorded: %+v", f)
			}
		})
	}
}

func TestSniffListener_StrictOffNeverAOrB(t *testing.T) {
	sink := newFakeSink()
	addr, strict, _ := strictFixture(t, WithFailureSink(sink))
	strict.Store(false)
	for _, cfg := range []*tls.Config{{MaxVersion: tls.VersionTLS12}, {CurvePreferences: []tls.CurveID{tls.X25519}}} {
		c, err := dialTLS(addr, cfg)
		if err == nil {
			c.Close()
		}
	}
	sink.none(t)
	// A malformed hello is reason (d).
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, _ = c.Write([]byte{tlsRecordHandshake, 3, 1, 0, 5, 9, 9, 9, 9, 9})
	if f := sink.next(t); f.Kind != FailureOther || f.Strict {
		t.Errorf("got %+v", f)
	}
}

func TestSniffListener_IgnoresDisconnects(t *testing.T) {
	sink := newFakeSink()
	addr, _, l := strictFixture(t, WithFailureSink(sink))
	l.handshakeTimeout = 200 * time.Millisecond
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	c.Close() // closes before the first byte
	c, err = net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Write([]byte{tlsRecordHandshake, 3, 3, 0, 200}) // then stalls past the deadline
	defer c.Close()
	c2, _ := net.Dial("tcp", addr)
	_, _ = c2.Write([]byte{tlsRecordHandshake, 3, 3, 0, 200})
	c2.Close()   // closes mid-hello
	sink.none(t) // waits past the 200ms handshake deadline
}

func TestClassifyHandshake(t *testing.T) {
	hello13 := &tls.ClientHelloInfo{SupportedVersions: []uint16{tls.VersionTLS13}, SupportedCurves: []tls.CurveID{tls.X25519}}
	hello12 := &tls.ClientHelloInfo{SupportedVersions: []uint16{tls.VersionTLS12}}
	ignored := []error{
		io.EOF, io.ErrUnexpectedEOF, syscall.ECONNRESET, syscall.EPIPE, os.ErrDeadlineExceeded, net.ErrClosed,
	}
	for _, e := range ignored {
		for _, err := range []error{e, fmt.Errorf("wrap: %w", e), &net.OpError{Op: "read", Err: e}} {
			if _, ok := classifyHandshake(err, hello13, true); ok {
				t.Errorf("%v recorded", err)
			}
		}
	}
	tests := []struct {
		name   string
		err    error
		hello  *tls.ClientHelloInfo
		strict bool
		kind   FailureKind
	}{
		{"a", errors.New("tls: client offered only unsupported versions: [303]"), hello12, true, FailureTLS12Only},
		{"a strict off", errors.New("tls: client offered only unsupported versions: [303]"), hello12, false, FailureOther},
		{"b", errors.New("tls: no key exchanges supported by both client and server"), hello13, true, FailureNoPQ},
		{"b strict off", errors.New("tls: no key exchanges supported by both client and server"), hello13, false, FailureOther},
		{"c", &net.OpError{Op: "remote error", Err: errors.New("tls: bad certificate")}, hello13, true, FailureClientAlert},
		{"d", errors.New("tls: oversized record"), hello13, true, FailureOther},
		{"no hello", errors.New("tls: first record does not look like a TLS handshake"), nil, true, FailureOther},
	}
	for _, tc := range tests {
		f, ok := classifyHandshake(tc.err, tc.hello, tc.strict)
		if !ok || f.Kind != tc.kind {
			t.Errorf("%s: kind %q ok %v, want %q", tc.name, f.Kind, ok, tc.kind)
		}
	}
	if f, _ := classifyHandshake(errors.New("tls: oversized record"), nil, false); f.Reason() != "The handshake failed: tls: oversized record." {
		t.Errorf("reason (d) = %q", f.Reason())
	}
}

func TestSniffListener_LogLine(t *testing.T) {
	for _, tc := range []struct {
		cfg     *tls.Config
		verify  bool
		command bool
	}{
		{&tls.Config{MaxVersion: tls.VersionTLS12}, false, true},
		{&tls.Config{CurvePreferences: []tls.CurveID{tls.X25519}}, false, true},
		{&tls.Config{}, true, false},
	} {
		buf := &lockedBuffer{written: make(chan struct{})}
		sink := newFakeSink()
		addr, strict, _ := strictFixture(t, WithFailureSink(sink), withLog(slog.New(slog.NewTextHandler(buf, nil))))
		strict.Store(true)
		if tc.verify {
			_, _ = tls.Dial("tcp", addr, tc.cfg.Clone())
		} else {
			_, _ = dialTLS(addr, tc.cfg.Clone())
		}
		f := sink.next(t)
		// The listener logs after the sink returns.
		select {
		case <-buf.written:
		case <-time.After(5 * time.Second):
			t.Fatal("no log line")
		}
		out := buf.String()
		if !strings.Contains(out, "127.0.0.1") || !strings.Contains(out, "reason=") {
			t.Errorf("log lacks ip or reason: %s", out)
		}
		if got := strings.Contains(out, StrictRecoveryCommand); got != tc.command {
			t.Errorf("%v: command present = %v, want %v: %s", f.Kind, got, tc.command, out)
		}
	}
	if StrictRecoveryCommand != "gx server settings-set --set server.web.strict-tls=false" {
		t.Error("recovery command changed")
	}
}

type lockedBuffer struct {
	mu      sync.Mutex
	b       bytes.Buffer
	once    sync.Once
	written chan struct{} // closed on the first write; lazily made
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.written != nil {
		l.once.Do(func() { close(l.written) })
	}
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}
