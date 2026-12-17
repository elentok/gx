package webtls

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"
)

// FailureKind is one of the four fixed reasons a handshake is refused.
type FailureKind string

const (
	FailureTLS12Only   FailureKind = "tls12-only"
	FailureNoPQ        FailureKind = "no-pq"
	FailureClientAlert FailureKind = "client-alert"
	FailureOther       FailureKind = "other"
)

// StrictRecoveryCommand turns strict mode off. The log line names it for the
// two reasons only strict mode causes.
const StrictRecoveryCommand = "gx server settings-set --set server.web.strict-tls=false"

// HandshakeFailure is one recorded, refused handshake.
type HandshakeFailure struct {
	IP       string
	Kind     FailureKind
	Alert    string // the alert name, for FailureClientAlert
	GoError  string
	Versions []uint16      // offered TLS versions
	Groups   []tls.CurveID // offered key exchange groups
	Strict   bool          // the strict config ran the handshake
	Time     time.Time
}

// Reason is the person-facing text for the failure.
func (f HandshakeFailure) Reason() string {
	switch f.Kind {
	case FailureTLS12Only:
		return "This client only supports TLS 1.2 or older. Strict mode needs TLS 1.3."
	case FailureNoPQ:
		return "This client has no post-quantum key exchange (ML-KEM). Strict mode needs one."
	case FailureClientAlert:
		return "The client stopped the handshake and sent this alert: " + f.Alert + "."
	}
	return "The handshake failed: " + f.GoError + "."
}

// FailureSink receives every recorded refusal. The listener works with none.
// It returns false when the refusal was rate limited: the listener then writes
// no log line.
type FailureSink interface {
	RecordHandshakeFailure(HandshakeFailure) (written bool)
}

// SniffOption configures a sniff listener.
type SniffOption func(*sniffListener)

// WithFailureSink sends recorded handshake failures to sink.
func WithFailureSink(sink FailureSink) SniffOption {
	return func(l *sniffListener) { l.sink = sink }
}

// ignoredHandshakeError reports errors that are a client going away, not a refusal.
func ignoredHandshakeError(err error) bool {
	for _, target := range []error{io.EOF, io.ErrUnexpectedEOF, syscall.ECONNRESET, syscall.EPIPE, os.ErrDeadlineExceeded, net.ErrClosed} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

// classifyHandshake turns a handshake error into a failure. ok is false for
// errors that are not recorded. hello is nil when none was parsed.
func classifyHandshake(err error, hello *tls.ClientHelloInfo, strict bool) (f HandshakeFailure, ok bool) {
	if err == nil || ignoredHandshakeError(err) {
		return f, false
	}
	f = HandshakeFailure{Kind: FailureOther, GoError: err.Error(), Strict: strict}
	if hello != nil {
		f.Versions = slices.Clone(hello.SupportedVersions)
		f.Groups = slices.Clone(hello.SupportedCurves)
	}
	var opErr *net.OpError
	switch {
	case errors.As(err, &opErr) && opErr.Op == "remote error":
		f.Kind = FailureClientAlert
		f.Alert = strings.TrimPrefix(opErr.Err.Error(), "tls: ")
	case !strict || hello == nil:
	case !slices.Contains(f.Versions, tls.VersionTLS13):
		if strings.Contains(f.GoError, "unsupported versions") {
			f.Kind = FailureTLS12Only
		}
	case !slices.ContainsFunc(f.Groups, func(g tls.CurveID) bool { return slices.Contains(StrictGroups, g) }):
		if strings.Contains(f.GoError, "no key exchanges supported") {
			f.Kind = FailureNoPQ
		}
	}
	return f, true
}

// recordFailure logs a refusal and hands it to the sink.
func (l *sniffListener) recordFailure(c net.Conn, err error, hello *tls.ClientHelloInfo, strict bool) {
	f, ok := classifyHandshake(err, hello, strict)
	if !ok {
		return
	}
	f.Time = time.Now()
	f.IP = remoteIP(c)
	if l.sink != nil && !l.sink.RecordHandshakeFailure(f) {
		return
	}
	if l.log != nil {
		args := []any{"ip", f.IP, "reason", f.Reason()}
		if f.Kind == FailureTLS12Only || f.Kind == FailureNoPQ {
			args = append(args, "recovery", StrictRecoveryCommand)
		}
		l.log.Warn("web handshake refused", args...)
	}
}

func remoteIP(c net.Conn) string {
	host, _, err := net.SplitHostPort(c.RemoteAddr().String())
	if err != nil {
		return c.RemoteAddr().String()
	}
	return host
}
