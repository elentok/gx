package web

import (
	"net"
	neturl "net/url"
	"slices"
	"strings"

	"github.com/elentok/gx/server/webtls"
)

// ViewerLinkPath is the file path in a viewer link (files.ViewerURL) of this
// server, under any name or address of this machine. Another machine's link is
// false, even on the same port: its path means a file over there.
func (w *Web) ViewerLinkPath(link string) (string, bool) {
	if w.ln == nil {
		return "", false
	}
	u, err := neturl.Parse(link)
	if err != nil || u.Scheme != "https" || (u.Path != "" && u.Path != "/") {
		return "", false
	}
	_, port, _ := net.SplitHostPort(w.ln.Addr().String())
	if u.Port() != port || !w.ownHost(webtls.NormalizeHost(u.Host)) {
		return "", false
	}
	// A "?" in a file name is escaped, so a literal one starts the viewer query.
	route, _, _ := strings.Cut(u.EscapedFragment(), "?")
	escaped, ok := strings.CutPrefix(route, "/files/")
	if !ok {
		return "", false
	}
	path, err := neturl.PathUnescape(escaped)
	if err != nil {
		return "", false
	}
	return "/" + path, true
}

// ownHost reports whether a normalized host names this machine.
func (w *Web) ownHost(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || slices.ContainsFunc(w.interfaceIPs(), ip.Equal)
	}
	return host == "localhost" || slices.ContainsFunc(w.host.Settings().WebAllowedHosts, func(name string) bool {
		return webtls.NormalizeHost(name) == host
	})
}
