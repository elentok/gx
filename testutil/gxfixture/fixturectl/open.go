package fixturectl

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/output"
)

const waitForHeading = "async page => { await page.getByRole('heading').first().waitFor() }"

// runner runs one playwright-cli command and returns everything it printed.
type runner func(args ...string) ([]byte, error)

// Open is the `open` subcommand: it signs the worktree's browser session in to
// a running fixture and prints a snapshot of its page.
func Open(target string) error {
	worktree, roots, err := lookupScope()
	if err != nil {
		return err
	}
	info, err := findFixture("open", target, worktree, roots, openTimeout, func() { <-time.After(openPoll) })
	if err != nil {
		return err
	}
	return openPage(info, playwrightCLI, os.Stdout)
}

func playwrightCLI(args ...string) ([]byte, error) {
	cmd := exec.Command("playwright-cli", args...)
	// The browser daemon `open` starts may keep the output pipe open.
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return out, err
}

// openPage writes to w only on success. playwright-cli echoes the code it runs,
// cookie value included, so every step's output is captured, and what reaches w
// or the error is redacted.
func openPage(info output.Output, run runner, w io.Writer) error {
	steps := [][]string{{"open", "about:blank"}}
	if info.Cookie != "" {
		steps = append(steps, []string{"run-code", addCookie(info)})
	}
	steps = append(steps, []string{"goto", info.WebURL}, []string{"run-code", waitForHeading}, []string{"snapshot"})

	var snapshot []byte
	for _, step := range steps {
		out, err := run(append([]string{"-s=" + info.BrowserSession}, step...)...)
		if err != nil {
			return errors.New(redact(info, fmt.Sprintf("%s failed: %v\n%s", step[0], err, out)))
		}
		snapshot = out
	}

	fmt.Fprintf(w, "web_url: %s\n", info.WebURL)
	if info.MockURL != "" {
		fmt.Fprintf(w, "mock_url: %s\n", info.MockURL)
	}
	fmt.Fprintf(w, "browser_session: %s\npid: %d\n", info.BrowserSession, info.PID)
	_, err := fmt.Fprintln(w, redact(info, strings.TrimRight(string(snapshot), "\n")))
	return err
}

// addCookie sets the cookie by URL: the browser rejects a `__Host-` cookie that
// carries a domain, which `cookie-set` cannot avoid here.
func addCookie(info output.Output) string {
	cookies := jsonLiteral([]any{struct {
		Name   string `json:"name"`
		Value  string `json:"value"`
		URL    string `json:"url"`
		Secure bool   `json:"secure"`
	}{info.CookieName, info.Cookie, info.WebURL, true}})
	return "async page => { await page.context().addCookies(" + cookies + ") }"
}

func jsonLiteral(v any) string {
	b, _ := json.Marshal(v) // strings and bools always marshal
	return string(b)
}

func redact(info output.Output, text string) string {
	for _, secret := range []string{info.Cookie, info.Password, info.TOTPSecret} {
		if secret == "" {
			continue
		}
		// The echoed code holds the encoded form, which may differ from the raw one.
		for _, form := range []string{secret, strings.Trim(jsonLiteral(secret), `"`)} {
			text = strings.ReplaceAll(text, form, "<redacted>")
		}
	}
	return text
}
