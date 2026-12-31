package websignin

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/wire"
)

// Star stars the chat or epic with this key, as the signed-in person: the route
// is web-only, so no socket client reaches it.
func Star(stateDir, webURL string, in SignIn, key string) error {
	root, err := os.ReadFile(filepath.Join(stateDir, "web-tls", "root.pem"))
	if err != nil {
		return err
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(root)
	u, err := url.Parse(webURL)
	if err != nil {
		return err
	}
	origin := u.Scheme + "://" + u.Host
	raw, err := json.Marshal(wire.WorkspaceRequest{Targets: []string{key}})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, origin+"/v1/workspaces/star", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	req.AddCookie(&http.Cookie{Name: in.CookieName, Value: in.Cookie})
	client := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var res wire.TargetsResult
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("star %s: %s", key, resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return fmt.Errorf("star %s: %w", key, err)
	}
	for _, r := range res.Results {
		if r.Status != wire.TargetDone {
			return fmt.Errorf("star %s: %s %s", key, r.Status, r.Message)
		}
	}
	return nil
}
