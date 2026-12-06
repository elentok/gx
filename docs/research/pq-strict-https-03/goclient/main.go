// Probe client: one TLS handshake with Go's default client config, prints
// the negotiated version and group or the error.
// usage: go run ./docs/research/pq-strict-https-03/goclient host:port [tls12]
package main

import (
	"crypto/tls"
	"fmt"
	"os"
	"runtime"
)

func main() {
	cfg := &tls.Config{InsecureSkipVerify: true}
	if len(os.Args) > 2 && os.Args[2] == "tls12" {
		cfg.MaxVersion = tls.VersionTLS12
	}
	if len(os.Args) > 2 && os.Args[2] == "nohybrid" {
		cfg.CurvePreferences = []tls.CurveID{tls.X25519, tls.CurveP256}
	}
	conn, err := tls.Dial("tcp", os.Args[1], cfg)
	if err != nil {
		fmt.Printf("go %s: FAILED: %v\n", runtime.Version(), err)
		os.Exit(1)
	}
	defer conn.Close()
	cs := conn.ConnectionState()
	fmt.Printf("go %s: %s group=%s (0x%04x)\n", runtime.Version(), tls.VersionName(cs.Version), cs.CurveID, uint16(cs.CurveID))
}
