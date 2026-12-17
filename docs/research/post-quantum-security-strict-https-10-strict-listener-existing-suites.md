# Strict listener against the existing test suites (C18) and Go error text (C22)

Map ticket `gx:post-quantum-security-strict-https/10`. Run at gx `e7d7da703` with Go 1.27.4 (`go.mod` says 1.27.3), OpenSSL 4.1.0, Playwright `@playwright/test ^1.64.1` (bundled Chromium). Product code was not changed in the committed tree. The strict config was applied as a temporary local edit of `server/web/web.go` (text under `Probe commands`).

## Verdict

- **C18 holds.** With the strict config on the real web listener, every Go suite and every Playwright flow that failed also fails on the unmodified baseline, or is a load flake that passes alone, or is a dirty-checkout artifact (see `Playwright e2e`). No failure is a TLS refusal.
- Proof that the strict config really was in force: a hook in the listener logged `ConnectionState.Version` and `CurveID` for each handshake. The Go run logged 1964 handshakes and the e2e run 3661, and all of them were `TLS 1.3 X25519MLKEM768`. No test client fell back to another group.
- **C22 holds for refusals versus bare closes, with one gap.** TLS 1.2-only and no-hybrid clients get two distinct Go error strings. A close and a stall give `EOF`, `unexpected EOF` and `i/o timeout`, which do not look like them. The gap is `unknown_ca`: OpenSSL 4.1.0 sends it in plaintext and Go reports `local error: tls: bad record MAC`, and a Go client sends `bad_certificate`, not `unknown_ca`. The text `remote error: tls: unknown certificate authority` was not seen on the wire (see `C22 error text`).
- Today's gx never hands a silent connection to TLS (see the last part of `C22 error text`), so "closed right after connecting" and "stalls with no bytes" do not reach `Handshake` in the current listener.

## Go suites against the strict listener

Setup: `server/web/web.go:158` temporarily set to `MinVersion: tls.VersionTLS13` with `CurvePreferences {X25519MLKEM768, SecP256r1MLKEM768, SecP384r1MLKEM1024}`. Every test that starts the web listener (`servertest` harness, `cmd/cmdtest/web.go`, `testutil/gxfixture`) gets it. The client side stays as is: `server/servertest/webclient.go:49` builds a default `tls.Config`, which offers `X25519MLKEM768` first.

Run: `go test -count=1 -p 4 -exec scripts/proc-cap ./server/... ./cmd/... ./testutil/...`. 176 packages passed. Six failed. None is a TLS failure:

| Package | Failing tests | Why | On baseline `e7d7da703` |
|---|---|---|---|
| `server/diff` | `TestWorktreeCleanHasNoUncommittedChanges`, `TestWorktreeCountsLeftOutUntracked`, `TestWorktreePlainChat`, `TestWorktreeFixAgentChat`, `TestWorktreeTargetLabel`, `TestWorktreeEmptyStates` | `server returned 500 ... start session holder: fork/exec /nonexistent/servertest-no-holder: no such file or directory` | Same six fail |
| `cmd/ticketsmove` | five `TestExecute_TicketsClose_*` | `stdout = "mine:follow-ups-archived/05"`, then the ticket file is not found: the test expects another archive id | Same five fail |
| `testutil/gxfixture` | `TestBgProgress_Shapes` (codex) | a codex `item_completed` command shape assertion | Same fail |
| `server/sessions/prompt/promptflows` | `TestSessionPrompt_PromoteRefusals` | `queue agent ... Refused:true Reason:queue-session`, wants `unknown-session` | Same fails |
| `server/sessions/prompt/promptflows` | `TestNextPromptJoin_RaceWithTheIdleEdgeLosesNoPart` | `submitted = "second","first"`, wants one joined prompt (an ordering race) | Passes alone (strict, `-count=3`). Failed only in the full run, under load |
| `server/sessions/convflows` | `TestClaudeStartRefusal_LiveSessionIsAllowed/logged_out` | `operation not permitted` after 10.6 s | Passes alone (strict, `-count=3`). Passed in the baseline run |
| `server/limits/tokenpolltests` | `TestTokenPoll_WaitsForTheMigrationsToEnd` hung to the 10 min timeout | a wait that never ends | Hangs sometimes on baseline too: 2 of 8 `-count=1` runs, and `-count=5` hung. Strict: 1 of 6 runs |

Notes:

- The "holder" and archive-id failures are in the baseline, so they are not caused by strict mode. I did not look for their cause.
- `tokenpolltests` is flaky with or without strict mode. It is worth a follow-up but is out of this research (not filed here).
- `server/servertest/webclient.go` itself needed no change.

## Playwright e2e

How the fixtures start: `webui/e2e/global-setup.ts` builds `gx` from the worktree (`go build -tags gxfixture`) into `webui/.e2e-bin`, and each flow starts its own `gxfixture` server. So the strict edit in the worktree reaches every flow. Run: `gx brief -C webui playwright --all` (72 flow files, Chromium, `ignoreHTTPSErrors: true`).

Result: 12 failed in 9 min 42 s, and every web request in the run was `TLS 1.3 X25519MLKEM768`. The bundled Chromium negotiates the hybrid group, so no flow failed on the handshake.

I re-ran the 11 failing files on a clean baseline worktree. Nine flows fail there too:

| Flow | Why it fails | Also on baseline |
|---|---|---|
| `chat-images.e2e.ts` 189 Send images | a toast covers the send button (`locator.click` timeout) | yes |
| `diff-page.e2e.ts` Diff page | a chip is 50 px from the heading, wants within 1 px (layout assertion) | yes |
| `judge.e2e.ts` 234 closes | `gx tickets show demo:follow-ups-archived/01`: unknown ticket | yes |
| `judge-question.e2e.ts` 235 questions | expected `demo:follow-ups/1013`, got `1015` | yes |
| `map.e2e.ts` 231 Map page | menu has an extra "Star" item | yes |
| `epics.e2e.ts` 2 Epic looks right | menu has an extra "Star" item | yes |
| `migration.e2e.ts` 169 and 173 | step list has an extra `replay-removed` | yes (both) |
| `spend.e2e.ts` 254 | the limit-line tooltip with "Total $" is not found | yes |

Three flows failed only in the strict full run. None is a TLS failure:

| Flow | Strict full run | Cause |
|---|---|---|
| `sidebar-rows.e2e.ts` Sidebar rows | geometry assertion (100 vs 1.5) | passes when re-run alone under strict |
| `vi-editor.e2e.ts` 124 | a toast covers the click target | passes when re-run alone under strict |
| `dev-mode.e2e.ts` Dev mode | an open menu covers the "Dev mode" switch at line 111 | fails with ANY edit to a tracked product file, even a comment-only edit with no TLS change, and passes on a clean tree. Results: it failed 3 times with the strict edit, once with the permissive config plus the logging hook, and once with a comment-only edit. It passed once on the clean worktree after the edit was reverted, and twice on the clean baseline worktree. So it is a dirty-checkout artifact of the probe, not strict mode. I did not find the reason a dirty tree changes it |

Not run: `playwright-cli` through `fixturectl open` (it uses the same Chromium; `skills/gx-ui-check`).

## GODEBUG and hybrid-off settings

Search: `rg -n -i "godebug|tlsmlkem|tlssecpmlkem|X25519|mlkem"` over the repo (not `node_modules`, `docs`, `.scratch`); the same for `^godebug` and `//go:debug` in `go.mod` and `*.go`; `printenv GODEBUG`; `go env GODEBUG GOFLAGS`; `webui/e2e/cliEnv.ts`; `testutil/gxfixture/env.go`; `*.sh`, `*.ts`, `*.json`, `*.yml`, `*.toml`, `Makefile`, `.env*`.

- No `GODEBUG`, `tlsmlkem`, `tlssecpmlkem`, `//go:debug` or `godebug` directive exists in code, scripts, workflows or env files. The only hits for `MinVersion` are `server/web/web.go:158` and the Ghostty version helpers.
- `go env GODEBUG` is empty, `GOFLAGS` is empty, and `GODEBUG` is not set in this shell.
- `testutil/gxfixture/env.go:isolatedEnv` copies the caller's whole environment except `HOME`, `PATH`, `GIT_CONFIG_GLOBAL`, `AI_AGENT`, `CODEX_HOME`, `XDG_*`, `GX_*`, `CLAUDE*`, `HERDR_*`. It adds `GOFLAGS=-modcacherw` and Go cache variables, and no TLS setting. So a `GODEBUG` set by the person's shell would reach the fixture server and the test binaries. Whoever runs the suites must not set `tlsmlkem=0`.
- With an explicit `CurvePreferences`, `GODEBUG=tlsmlkem=0` does not remove the hybrids (ticket 02, probe E3), so the strict server is safe against it. A client built with `tlsmlkem=0` and no hybrid would be refused. No gx client does that.
- The repo does not reach gx test clients with a setting that turns the hybrid group off.

## C22 error text

Probe: the program is in `Probe commands`. A loopback `tls.Server` with the strict config; the server calls `Handshake()` itself with a 1 s deadline, as a listener that handshakes in `sniff` would. The listener is not gx's `sniffListener`: it is the same `tls.Server` that `sniffListener` wraps (`webtlslistener.go:213`). `http.Server` logs a failure as `http: TLS handshake error from <ip:port>: <text>` (`net/http/server.go:2009`), with the same text. Run on Go 1.27.4.

| Case | Server `Handshake()` error (exact) | Type | Client side (exact) |
|---|---|---|---|
| Control: Go default client | `<nil>`; TLS 1.3, `X25519MLKEM768` | | OK, same |
| TLS 1.2-only Go client (`MaxVersion` 1.2) | `tls: client offered only unsupported versions: [303]` | `*errors.errorString` | `remote error: tls: protocol version not supported` |
| No hybrid group (`CurvePreferences {X25519}`) | `tls: no key exchanges supported by both client and server` | `*errors.errorString` | `remote error: tls: handshake failure` |
| No hybrid group (`{CurveP256}`) | `tls: no key exchanges supported by both client and server` | `*errors.errorString` | `remote error: tls: handshake failure` |
| Go client rejects the cert (no root) | `remote error: tls: bad certificate` | `*tls.permanentError` | `tls: failed to verify certificate: x509: certificate signed by unknown authority` (`*tls.CertificateVerificationError`) |
| `openssl s_client -tls1_3 -groups X25519MLKEM768 -verify_return_error` against a self-signed cert (unknown_ca class) | `local error: tls: bad record MAC` | `*tls.permanentError` | `verify error:num=18:self-signed certificate` and `certificate verify failed` |
| Closes right after connect, no bytes | `EOF` | `*errors.errorString` | none (client closed) |
| Sends `16 03 01` then closes | `unexpected EOF` | `*errors.errorString` | none |
| Stalls with no bytes until the 1 s deadline | `read tcp 127.0.0.1:65402->127.0.0.1:65411: i/o timeout` | `*net.OpError`, `Timeout()` true, `errors.Is(err, os.ErrDeadlineExceeded)` true | raw `Read` after 1 s: `EOF` (the server closed) |
| Sends `16 03 01` then stalls | `read tcp 127.0.0.1:65402->127.0.0.1:65420: i/o timeout` | same | raw `Read` after 1 s: `EOF` |
| Sends plain HTTP bytes | `tls: first record does not look like a TLS handshake` | `tls.RecordHeaderError` | raw `Read`: `EOF`, no bytes (Go does not answer; `net/http` writes a 400 itself) |

Reading the table:

- A strict-mode refusal has its own text (`client offered only unsupported versions` for TLS 1.2, `no key exchanges supported by both client and server` for no hybrid group). A bare close is `EOF` or `unexpected EOF`. A stall is a timeout error that `errors.Is(err, os.ErrDeadlineExceeded)` and `net.Error.Timeout()` catch. C22 holds for these.
- Both refusal errors are untyped (`*errors.errorString`). The only discriminator is the string, as ticket 02 found. Deriving the reason from the recorded ClientHello is sturdier than matching these strings.
- The client's alert text maps: TLS 1.2 gives `protocol version not supported`; no hybrid group gives `handshake failure`.
- Unknown CA: a Go client never sends `unknown_ca` (`handshake_client*.go` use `alertBadCertificate`), so a Go client shows `remote error: tls: bad certificate` on the server. OpenSSL 4.1.0 sent the alert as a plaintext record (`15 03 03 00 02`, recorded by the probe), which the Go server cannot read after the keys switch, so it reports `local error: tls: bad record MAC`. The text for a protected `unknown_ca` would be `remote error: tls: unknown certificate authority` (from `alert.go:80`), but I did not see it on the wire. A browser (BoringSSL) was not probed for it. So the spec must not depend on the string `unknown certificate authority` for an OpenSSL client; the `bad record MAC` text also hides that the cert was the reason.
- After a failed handshake `ConnectionState` is partial: version `0x0000` for TLS 1.2, and TLS 1.3 with `CurveID(0)` for no hybrid group; the hybrid group and version are set on the cert-rejection cases (TLS 1.3, `X25519MLKEM768`), which a refusal does not reach.

What the current gx listener does with each close/stall case (read from `server/webtls/webtlslistener.go:202-220` and `server/web/web.go:178`, not run):

- `sniff` peeks one byte with a 10 s deadline (`webSniffTimeout`). A client that connects and closes, or stalls with no byte, makes `Peek` fail and `sniff` closes the conn silently. It never reaches `tls.Server`, so there is no `Handshake` error to see. A listener that handshakes itself has to decide whether to log this.
- After the first byte `sniff` clears the deadline and `http.Server` (no `ReadTimeout`, no `ReadHeaderTimeout` set at `web.go:178`) runs the handshake with no deadline. So a client that sends `16` and stalls holds a goroutine forever today; the `i/o timeout` rows exist only if the new listener sets its own handshake deadline.

## Probe commands

```sh
SCRATCH=/private/tmp/claude-501/s/242723984414/scratchpad   # any temp dir
git worktree add -b research/pq-strict-https-10-strict-listener "$SCRATCH/wt" e7d7da703
git worktree add --detach "$SCRATCH/base" e7d7da703          # clean baseline
```

Temporary strict edit in `$SCRATCH/wt/server/web/web.go` (replace the `ln := webtls.NewSniffListener(...)` line at 158; also logs each handshake). Not committed:

```go
ln := webtls.NewSniffListener(webtls.NewSourceIPListener(rawLn, w.log, time.Now), &tls.Config{
	GetCertificate:   certs.GetCertificate,
	MinVersion:       tls.VersionTLS13,
	CurvePreferences: []tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024},
	VerifyConnection: func(cs tls.ConnectionState) error {
		p := os.Getenv("PQ_PROBE_LOG")
		if p == "" {
			p = "/private/tmp/claude-501/s/242723984414/scratchpad/e2e-tls.log" // fixtures drop the env var
		}
		f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			_, _ = f.WriteString(tls.VersionName(cs.Version) + " " + cs.CurveID.String() + "\n")
			f.Close()
		}
		return nil
	},
})
```

Go suites (strict), then the failing packages on the baseline, then flake checks:

```sh
cd "$SCRATCH/wt"
PQ_PROBE_LOG="$SCRATCH/suite.log" go test -count=1 -p 4 -exec "$PWD/scripts/proc-cap" ./server/... ./cmd/... ./testutil/... > "$SCRATCH/suite-out.txt" 2>&1
sort "$SCRATCH/suite.log" | uniq -c          # 1964 x "TLS 1.3 X25519MLKEM768"
cd "$SCRATCH/base"
go test -count=1 -p 3 -exec "$PWD/scripts/proc-cap" ./server/diff ./server/sessions/convflows ./server/sessions/prompt/promptflows ./cmd/ticketsmove ./testutil/gxfixture
for i in 1 2 3 4 5 6; do go test -count=1 -timeout 60s -exec "$PWD/scripts/proc-cap" ./server/limits/tokenpolltests 2>&1 | tail -1; done
```

Playwright (strict, then baseline for the failing files):

```sh
cd "$SCRATCH/wt/webui" && pnpm install --frozen-lockfile --offline
gx brief -C "$SCRATCH/wt/webui" playwright --all
sort "$SCRATCH/e2e-tls.log" | uniq -c        # 3661 x "TLS 1.3 X25519MLKEM768"
cd "$SCRATCH/base/webui" && pnpm install --frozen-lockfile --offline
gx brief -C "$SCRATCH/base/webui" playwright e2e/chat-images.e2e.ts e2e/diff-page.e2e.ts e2e/judge.e2e.ts e2e/judge-question.e2e.ts e2e/map.e2e.ts e2e/migration.e2e.ts e2e/sidebar-rows.e2e.ts e2e/spend.e2e.ts e2e/vi-editor.e2e.ts e2e/dev-mode.e2e.ts e2e/epics.e2e.ts
gx brief -C "$SCRATCH/wt/webui" playwright e2e/sidebar-rows.e2e.ts e2e/vi-editor.e2e.ts e2e/dev-mode.e2e.ts
```

For the `dev-mode` check, edit only a comment in `server/web/web.go` (dirty tree) and rerun `gx brief -C "$SCRATCH/wt/webui" playwright e2e/dev-mode.e2e.ts`: it fails. After `git checkout -- server/web/web.go` it passes.

GODEBUG search:

```sh
rg -n -i "godebug|tlsmlkem|tlssecpmlkem|X25519|mlkem" "$SCRATCH/wt" --glob '!docs/**' --glob '!node_modules' --glob '!pnpm-lock.yaml' --glob '!.scratch/**' --glob '!.ai/**' --glob '!*.sum'
printenv GODEBUG; go env GODEBUG GOFLAGS
```

C22 probe: save the program below as `$SCRATCH/probe/main.go` with a `go.mod` of `module probe` and `go 1.27`, then run `cd "$SCRATCH/probe" && go run .` (needs `openssl` on PATH; it starts only its own loopback listener and one `openssl s_client`).

```go
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"
)

func cert() tls.Certificate {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	t := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, _ := x509.CreateCertificate(rand.Reader, t, t, &k.PublicKey, k)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: k}
}

// recConn records the first bytes of every Read (TLS record type and length).
type recConn struct {
	net.Conn
	reads []string
}

func (r *recConn) Read(b []byte) (int, error) {
	n, err := r.Conn.Read(b)
	if n > 0 {
		m := n
		if m > 5 {
			m = 5
		}
		r.reads = append(r.reads, fmt.Sprintf("n=%d[% x]", n, b[:m]))
	}
	return n, err
}

func typ(err error) string {
	if err == nil {
		return "nil"
	}
	var ae tls.AlertError
	var rh tls.RecordHeaderError
	var ne net.Error
	s := fmt.Sprintf("%T", err)
	if errors.As(err, &ae) {
		s += " (AlertError)"
	}
	if errors.As(err, &rh) {
		s += " (RecordHeaderError)"
	}
	if errors.As(err, &ne) {
		s += fmt.Sprintf(" (net.Error timeout=%v)", ne.Timeout())
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		s += " (is ErrDeadlineExceeded)"
	}
	return s
}

func main() {
	strict := &tls.Config{
		Certificates:     []tls.Certificate{cert()},
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024},
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := ln.Addr().String()
	type res struct {
		name string
		err  error
		took time.Duration
		st   tls.ConnectionState
	}
	results := make(chan res, 1)
	// serve handles one connection at a time with a 1s handshake deadline, as a
	// listener that handshakes itself would.
	serve := func(name string) res {
		c, err := ln.Accept()
		if err != nil {
			panic(err)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(1 * time.Second))
		rc := &recConn{Conn: c}
		s := tls.Server(rc, strict)
		defer func() { fmt.Printf("   [server reads: %s]\n", strings.Join(rc.reads, " ")) }()
		t0 := time.Now()
		herr := s.Handshake()
		return res{name, herr, time.Since(t0), s.ConnectionState()}
	}
	run := func(name string, client func() string) {
		go func() { results <- serve(name) }()
		cl := client()
		r := <-results
		fmt.Printf("== %s\n", name)
		fmt.Printf("server Handshake err: %q\n", fmtErr(r.err))
		fmt.Printf("server err type:      %s\n", typ(r.err))
		fmt.Printf("server took:          %s\n", r.took.Round(10*time.Millisecond))
		fmt.Printf("server state:         version=%s curve=%s\n", tls.VersionName(r.st.Version), r.st.CurveID)
		fmt.Printf("client side:          %s\n\n", cl)
	}

	roots := x509.NewCertPool()
	leaf, _ := x509.ParseCertificate(strict.Certificates[0].Certificate[0])
	roots.AddCert(leaf)

	goClient := func(cfg *tls.Config) func() string {
		return func() string {
			cfg.ServerName = "localhost"
			cfg.RootCAs = roots
			c, err := net.Dial("tcp", addr)
			if err != nil {
				return "dial: " + err.Error()
			}
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(3 * time.Second))
			tc := tls.Client(c, cfg)
			err = tc.Handshake()
			if err != nil {
				return fmt.Sprintf("Handshake err %q type %s", err.Error(), typ(err))
			}
			st := tc.ConnectionState()
			return fmt.Sprintf("OK version=%s curve=%s", tls.VersionName(st.Version), st.CurveID)
		}
	}

	run("0 control: Go default client", goClient(&tls.Config{}))
	run("1 TLS 1.2-only Go client", goClient(&tls.Config{MaxVersion: tls.VersionTLS12}))
	run("2 Go client, no hybrid group (X25519 only)", goClient(&tls.Config{CurvePreferences: []tls.CurveID{tls.X25519}}))
	run("2b Go client, classical P256 only", goClient(&tls.Config{CurvePreferences: []tls.CurveID{tls.CurveP256}}))
	run("3a Go client rejects cert (no root): alert sent by Go client", func() string {
		cfg := &tls.Config{ServerName: "localhost"} // no RootCAs -> unknown authority
		c, _ := net.Dial("tcp", addr)
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		err := tls.Client(c, cfg).Handshake()
		return fmt.Sprintf("Handshake err %q type %s", fmtErr(err), typ(err))
	})
	run("3b openssl s_client rejects self-signed cert (sends unknown_ca)", func() string {
		cmd := exec.Command("openssl", "s_client", "-connect", addr, "-tls1_3", "-groups", "X25519MLKEM768", "-verify_return_error", "-servername", "localhost")
		cmd.Stdin = strings.NewReader("")
		out, _ := cmd.CombinedOutput()
		var keep []string
		for _, l := range strings.Split(string(out), "\n") {
			if strings.Contains(l, "alert") || strings.Contains(l, "error") || strings.Contains(l, "verify") {
				keep = append(keep, strings.TrimSpace(l))
			}
		}
		return strings.Join(keep, " | ")
	})
	run("4 client closes right after connect (no bytes)", func() string {
		c, _ := net.Dial("tcp", addr)
		c.Close()
		return "closed immediately, sent nothing"
	})
	run("4b client sends 3 bytes of a record then closes", func() string {
		c, _ := net.Dial("tcp", addr)
		_, _ = c.Write([]byte{0x16, 0x03, 0x01})
		c.Close()
		return "sent 16 03 01 then closed"
	})
	run("5 client stalls, sends nothing, until deadline", func() string {
		c, _ := net.Dial("tcp", addr)
		defer c.Close()
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		t0 := time.Now()
		n, err := c.Read(make([]byte, 16))
		return fmt.Sprintf("raw Read after %s: n=%d err=%v", time.Since(t0).Round(10*time.Millisecond), n, err)
	})
	run("5b client sends 3 bytes of a record then stalls", func() string {
		c, _ := net.Dial("tcp", addr)
		defer c.Close()
		_, _ = c.Write([]byte{0x16, 0x03, 0x01})
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		t0 := time.Now()
		n, err := c.Read(make([]byte, 16))
		return fmt.Sprintf("raw Read after %s: n=%d err=%v", time.Since(t0).Round(10*time.Millisecond), n, err)
	})
	run("6 client sends plain HTTP bytes", func() string {
		c, _ := net.Dial("tcp", addr)
		defer c.Close()
		_, _ = c.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"))
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		b := make([]byte, 64)
		n, err := c.Read(b)
		return fmt.Sprintf("raw Read: n=%d bytes=% x err=%v", n, b[:n], err)
	})
}

func fmtErr(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}
```

Cleanup: `git worktree remove --force "$SCRATCH/wt"` and `"$SCRATCH/base"`.
