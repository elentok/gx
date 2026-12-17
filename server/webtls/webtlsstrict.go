package webtls

import (
	"crypto/tls"
	"slices"
)

// StrictGroups are the only key exchange groups strict mode accepts: all hybrid
// post-quantum. The list is fixed in code on purpose, with no setting.
var StrictGroups = []tls.CurveID{
	tls.X25519MLKEM768,
	tls.SecP256r1MLKEM768,
	tls.SecP384r1MLKEM1024,
}

// StrictRefuses reports whether strict mode would refuse a connection that
// negotiated this TLS version and key exchange group.
func StrictRefuses(version uint16, group tls.CurveID) bool {
	return version < tls.VersionTLS13 || !slices.Contains(StrictGroups, group)
}

// StrictConfig is the TLS 1.3, hybrid-groups-only config.
func StrictConfig(getCert func(*tls.ClientHelloInfo) (*tls.Certificate, error)) *tls.Config {
	return &tls.Config{
		GetCertificate:   getCert,
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: slices.Clone(StrictGroups),
	}
}

// DefaultConfig is the non-strict config: TLS 1.2 minimum, Go default groups.
func DefaultConfig(getCert func(*tls.ClientHelloInfo) (*tls.Certificate, error)) *tls.Config {
	return &tls.Config{GetCertificate: getCert, MinVersion: tls.VersionTLS12}
}
