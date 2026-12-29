package fixturectl

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/output"
)

var secrets = []string{"cookie-secret", "password-secret", "totp-secret"}

const (
	noFailure   = -1
	cookieCode  = `async page => { await page.context().addCookies([{"name":"gx_login","value":"cookie-secret","url":"https://127.0.0.1:1/","secure":true}]) }`
	dashEncoded = `"value":"-dash\"quoted"`
)

func signedInOutput() output.Output {
	return output.Output{
		WebURL: "https://127.0.0.1:1/", MockURL: "http://127.0.0.1:2/", BrowserSession: "wt", PID: 11,
		CookieName: "gx_login", Cookie: secrets[0], Password: secrets[1], TOTPSecret: secrets[2],
	}
}

// fakeBrowser records each call and echoes every secret, as playwright-cli
// echoes the code it ran. The calls at the failAt indexes fail.
func fakeBrowser(calls *[][]string, failAt ...int) runner {
	return func(args ...string) ([]byte, error) {
		*calls = append(*calls, args)
		out := []byte(args[1] + " output " + strings.Join(secrets, " "))
		if slices.Contains(failAt, len(*calls)-1) {
			return out, errors.New("exit status 1 " + secrets[0])
		}
		return out, nil
	}
}

func assertNoSecrets(t *testing.T, printed string) {
	t.Helper()
	for _, s := range secrets {
		if strings.Contains(printed, s) {
			t.Errorf("printed %q:\n%s", s, printed)
		}
	}
}

func TestOpenPage(t *testing.T) {
	signIn := [][]string{
		{"-s=wt", "open", "about:blank"},
		{"-s=wt", "run-code", cookieCode},
		{"-s=wt", "goto", "https://127.0.0.1:1/"},
		{"-s=wt", "run-code", waitForHeading},
	}
	facts := "web_url: https://127.0.0.1:1/\nmock_url: http://127.0.0.1:2/\nbrowser_session: wt\npid: 11\n"
	for _, tc := range []struct {
		name         string
		withSnapshot bool
		webkit       bool
		wantCalls    [][]string
		wantPrinted  string
	}{
		{"default prints only the facts", false, false, signIn, facts},
		{
			"snapshot appends the page", true, false,
			append(slices.Clone(signIn), []string{"-s=wt", "snapshot"}),
			facts + "snapshot output <redacted> <redacted> <redacted>\n",
		},
		{
			"webkit picks the browser and blocks service workers before goto", false, true,
			[][]string{
				{"-s=wt", "open", "--browser=webkit", "about:blank"},
				{"-s=wt", "run-code", blockServiceWorkers},
				signIn[1], signIn[2], signIn[3],
			},
			facts,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls [][]string
			var printed strings.Builder
			if err := openPage(signedInOutput(), fakeBrowser(&calls, noFailure), &printed, tc.withSnapshot, tc.webkit); err != nil {
				t.Fatal(err)
			}
			if !slices.EqualFunc(calls, tc.wantCalls, slices.Equal) {
				t.Errorf("calls = %q, want %q", calls, tc.wantCalls)
			}
			if printed.String() != tc.wantPrinted {
				t.Errorf("printed %q, want %q", printed.String(), tc.wantPrinted)
			}
		})
	}
}

// The value goes into code, so it is encoded there, and the echoed encoded
// form is redacted like the raw one.
func TestOpenPage_CookieValueIsEncoded(t *testing.T) {
	var calls [][]string
	info := signedInOutput()
	info.Cookie = `-dash"quoted`
	echo := func(args ...string) ([]byte, error) {
		calls = append(calls, args)
		return []byte(strings.Join(args, " ")), nil
	}
	var printed strings.Builder
	if err := openPage(info, echo, &printed, false, false); err != nil {
		t.Fatal(err)
	}
	code := calls[1][len(calls[1])-1]
	if !strings.Contains(code, dashEncoded) {
		t.Errorf("code = %q, want it to hold %q", code, dashEncoded)
	}

	failCookieStep := func(args ...string) ([]byte, error) {
		if args[1] == "run-code" {
			return []byte(strings.Join(args, " ")), errors.New("exit status 1")
		}
		return nil, nil
	}
	err := openPage(info, failCookieStep, &printed, false, false)
	if err == nil || strings.Contains(err.Error(), "quoted") {
		t.Errorf("err = %v, want a failure without the cookie value", err)
	}
}

func TestOpenPage_SignedOut(t *testing.T) {
	var calls [][]string
	var printed strings.Builder
	info := signedInOutput()
	info.Cookie, info.MockURL = "", ""
	if err := openPage(info, fakeBrowser(&calls, noFailure), &printed, false, false); err != nil {
		t.Fatal(err)
	}
	var verbs []string
	for _, c := range calls {
		verbs = append(verbs, c[1])
	}
	if want := []string{"open", "goto", "run-code"}; !slices.Equal(verbs, want) {
		t.Errorf("verbs = %v, want %v", verbs, want)
	}
	if strings.Contains(printed.String(), "mock_url") {
		t.Errorf("printed an unset mock_url:\n%s", printed.String())
	}
}

func TestOpenPage_FailedStep(t *testing.T) {
	steps := []struct {
		name, verb string
		webkit     bool
	}{
		{"open", "open", false},
		{"set cookie", "run-code", false},
		{"goto", "goto", false},
		{"wait", "run-code", false},
		{"snapshot", "snapshot", false},
		{"webkit block service workers", "run-code", true},
	}
	for i, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			var calls [][]string
			var printed strings.Builder
			failAt := i
			if step.webkit {
				failAt = 1
			}
			err := openPage(signedInOutput(), fakeBrowser(&calls, failAt), &printed, true, step.webkit)
			if err == nil || !strings.Contains(err.Error(), step.verb+" failed") || !strings.Contains(err.Error(), step.verb+" output") {
				t.Fatalf("err = %v, want the step name and its output", err)
			}
			ran := calls
			// The first step opens the browser: only after it is there one to close.
			if failAt > 0 {
				if last := calls[len(calls)-1]; !slices.Equal(last, []string{"-s=wt", "close"}) {
					t.Fatalf("last call = %q, want the close", last)
				}
				ran = calls[:len(calls)-1]
			}
			if len(ran) != failAt+1 || ran[failAt][1] != step.verb {
				t.Errorf("calls = %q, want to stop at call %d (%s)", calls, failAt, step.verb)
			}
			assertNoSecrets(t, err.Error()+printed.String())
		})
	}
}

func TestOpenPage_FailedCloseKeepsTheFirstError(t *testing.T) {
	var calls [][]string
	var printed strings.Builder
	const goTo, closing = 2, 3
	err := openPage(signedInOutput(), fakeBrowser(&calls, goTo, closing), &printed, false, false)
	if len(calls) != closing+1 || calls[closing][1] != "close" {
		t.Fatalf("calls = %q, want a close after goto", calls)
	}
	if err == nil || !strings.Contains(err.Error(), "goto failed") || strings.Contains(err.Error(), "close") {
		t.Errorf("err = %v, want only the goto failure", err)
	}
}
