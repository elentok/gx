package webtls

// PROBE ONLY (research ticket post-quantum-security-strict-https/03). Not the design.

import (
	"crypto/tls"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

func probeVersion(v uint16) string { return tls.VersionName(v) }

func probeGroup(c tls.CurveID) string {
	switch c {
	case tls.X25519MLKEM768:
		return "X25519MLKEM768"
	case tls.SecP256r1MLKEM768:
		return "SecP256r1MLKEM768"
	case tls.SecP384r1MLKEM1024:
		return "SecP384r1MLKEM1024"
	case tls.X25519:
		return "X25519"
	case tls.CurveP256:
		return "P-256"
	case tls.CurveP384:
		return "P-384"
	case tls.CurveP521:
		return "P-521"
	case 0:
		return "none"
	}
	return fmt.Sprintf("0x%04x", uint16(c))
}

// ProbeConfig wraps base so every connection logs the ClientHello and the
// negotiated version and group. Strict mode (a file named probe-strict in the
// state dir) requires TLS 1.3 and hybrid ML-KEM groups only.
func ProbeConfig(base *tls.Config, log *slog.Logger, stateDir string) *tls.Config {
	base = base.Clone()
	base.GetConfigForClient = func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		// Strict mode is on while <state dir>/probe-strict exists, so one
		// instance flips between modes without a restart.
		// A file holding "p256only" narrows strict mode to SecP256r1MLKEM768,
		// a group the browsers do not offer, to simulate a client without hybrid.
		strict, p256only := false, false
		if b, err := os.ReadFile(filepath.Join(stateDir, "probe-strict")); err == nil {
			strict = true
			p256only = strings.Contains(string(b), "p256only")
		}
		mode := "default"
		if strict {
			mode = "strict"
		}
		if p256only {
			mode = "strict-p256only"
		}
		var vers, groups []string
		for _, v := range h.SupportedVersions {
			vers = append(vers, probeVersion(v))
		}
		for _, c := range h.SupportedCurves {
			groups = append(groups, probeGroup(c))
		}
		log.Info("tlsprobe hello", "mode", mode, "remote", h.Conn.RemoteAddr().String(), "sni", h.ServerName,
			"client_versions", strings.Join(vers, ","), "client_groups", strings.Join(groups, ","),
			"alpn", strings.Join(h.SupportedProtos, ","))
		cfg := base.Clone()
		cfg.GetConfigForClient = nil
		cfg.VerifyConnection = func(cs tls.ConnectionState) error {
			log.Info("tlsprobe negotiated", "mode", mode, "remote", h.Conn.RemoteAddr().String(), "sni", cs.ServerName,
				"version", probeVersion(cs.Version), "group", probeGroup(cs.CurveID), "resumed", cs.DidResume,
				"hrr", cs.HelloRetryRequest, "alpn", cs.NegotiatedProtocol)
			return nil
		}
		if strict {
			cfg.MinVersion = tls.VersionTLS13
			cfg.CurvePreferences = []tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024}
			if p256only {
				cfg.CurvePreferences = []tls.CurveID{tls.SecP256r1MLKEM768}
			}
		}
		return cfg, nil
	}
	return base
}
