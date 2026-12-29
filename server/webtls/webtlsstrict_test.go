package webtls

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testCert(t *testing.T) *tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// strictFixture serves a sniff listener over loopback TCP. Flip strict.Store.
func strictFixture(t *testing.T, log *slog.Logger, opts ...SniffOption) (addr string, strict *atomic.Bool, l *sniffListener) {
	t.Helper()
	cert := testCert(t)
	getCert := func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return cert, nil }
	rawLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	strict = &atomic.Bool{}
	l = NewSniffListener(rawLn, DefaultConfig(getCert), StrictConfig(getCert), strict.Load, log, opts...)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	return rawLn.Addr().String(), strict, l
}

func dialTLS(addr string, cfg *tls.Config) (*tls.Conn, error) {
	cfg.InsecureSkipVerify = true
	d := &net.Dialer{Timeout: 5 * time.Second}
	return tls.DialWithDialer(d, "tcp", addr, cfg)
}

func TestStrictRefuses(t *testing.T) {
	for _, g := range StrictGroups {
		if StrictRefuses(tls.VersionTLS13, g) {
			t.Errorf("group %v on 1.3 must pass", g)
		}
		if !StrictRefuses(tls.VersionTLS12, g) {
			t.Errorf("group %v on 1.2 must be refused", g)
		}
	}
	for _, g := range []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384, 0} {
		if !StrictRefuses(tls.VersionTLS13, g) {
			t.Errorf("classical group %v must be refused", g)
		}
	}
	want := []tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024}
	if !slices.Equal(StrictGroups, want) {
		t.Errorf("StrictGroups = %v, want %v", StrictGroups, want)
	}
}

func TestSniffListener_StrictRefusesOldClients(t *testing.T) {
	addr, strict, _ := strictFixture(t, nil)
	clients := map[string]*tls.Config{
		"tls12-only":     {MaxVersion: tls.VersionTLS12},
		"classical-only": {CurvePreferences: []tls.CurveID{tls.X25519}},
	}
	for name, cfg := range clients {
		strict.Store(true)
		if c, err := dialTLS(addr, cfg.Clone()); err == nil {
			c.Close()
			t.Errorf("%s: connected under strict", name)
		}
		strict.Store(false)
		c, err := dialTLS(addr, cfg.Clone())
		if err != nil {
			t.Errorf("%s: non-strict: %v", name, err)
			continue
		}
		c.Close()
	}
}

func TestSniffListener_StrictAlerts(t *testing.T) {
	addr, strict, _ := strictFixture(t, nil)
	strict.Store(true)
	_, err := dialTLS(addr, &tls.Config{MaxVersion: tls.VersionTLS12})
	if err == nil || !strings.Contains(err.Error(), "protocol version") {
		t.Errorf("tls12 err = %v, want protocol_version alert", err)
	}
	_, err = dialTLS(addr, &tls.Config{CurvePreferences: []tls.CurveID{tls.X25519}})
	if err == nil || !strings.Contains(err.Error(), "handshake failure") {
		t.Errorf("classical err = %v, want handshake_failure alert", err)
	}
}

func TestSniffListener_StrictNegotiatesHybrid(t *testing.T) {
	addr, strict, _ := strictFixture(t, nil)
	strict.Store(true)
	c, err := dialTLS(addr, &tls.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	st := c.ConnectionState()
	if st.CurveID != tls.X25519MLKEM768 || st.Version != tls.VersionTLS13 {
		t.Errorf("negotiated version %x group %v", st.Version, st.CurveID)
	}
	if StrictRefuses(st.Version, st.CurveID) {
		t.Error("negotiated result is refused by the predicate")
	}
}

func TestSniffListener_StrictHelloRetryRequest(t *testing.T) {
	addr, strict, _ := strictFixture(t, nil)
	strict.Store(true)
	c, err := dialTLS(addr, &tls.Config{CurvePreferences: []tls.CurveID{tls.X25519, tls.X25519MLKEM768}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if got := c.ConnectionState().CurveID; got != tls.X25519MLKEM768 {
		t.Errorf("group = %v, want X25519MLKEM768", got)
	}
}

func get(t *testing.T, c *tls.Conn, br *bufio.Reader) string {
	t.Helper()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func TestSniffListener_LiveFlip(t *testing.T) {
	addr, strict, _ := strictFixture(t, nil)
	classical := func() *tls.Config { return &tls.Config{CurvePreferences: []tls.CurveID{tls.X25519}} }

	open, err := dialTLS(addr, classical())
	if err != nil {
		t.Fatalf("non-strict classical: %v", err)
	}
	defer open.Close()
	br := bufio.NewReader(open)

	strict.Store(true)
	if c, err := dialTLS(addr, classical()); err == nil {
		c.Close()
		t.Fatal("classical client connected after flip to strict")
	}
	if got := get(t, open, br); got != "ok" {
		t.Errorf("open connection after flip: body %q", got)
	}

	strict.Store(false)
	c, err := dialTLS(addr, classical())
	if err != nil {
		t.Fatalf("after flip back: %v", err)
	}
	c.Close()
}

func TestSniffListener_StalledHandshakeIsClosed(t *testing.T) {
	_, _, l := strictFixture(t, nil)
	l.handshakeTimeout = 100 * time.Millisecond
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte{tlsRecordHandshake}); err != nil {
		t.Fatal(err)
	}
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	n, err := c.Read(make([]byte, 16))
	if n != 0 || err != io.EOF {
		t.Errorf("read = %d, %v; want quiet close (EOF, no alert)", n, err)
	}
}

func TestSniffListener_PlainHTTPStillServed(t *testing.T) {
	addr, strict, _ := strictFixture(t, nil)
	strict.Store(true)
	resp, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("status = %d", resp.StatusCode)
	}
}
