// Package webcookie moves a web login cookie to another listener port.
package webcookie

import (
	"net/http"
	"net/url"
	"strings"
)

// ForBase renames the login cookie for the port of base. The server names the
// cookie after its listener's port, and a restart changes the port while the
// persisted login stays valid.
func ForBase(c *http.Cookie, base string) *http.Cookie {
	u, err := url.Parse(base)
	i := strings.LastIndex(c.Name, "_")
	if err != nil || u.Port() == "" || i < 0 {
		return c
	}
	renamed := *c
	renamed.Name = c.Name[:i+1] + u.Port()
	return &renamed
}
