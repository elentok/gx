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
// echoes the code it ran. The call at index failAt fails.
func fakeBrowser(calls *[][]string, failAt int) runner {
	return func(args ...string) ([]byte, error) {
		*calls = append(*calls, args)
		out := []byte(args[1] + " output " + strings.Join(secrets, " "))
		if len(*calls)-1 == failAt {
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
	var calls [][]string
	var printed strings.Builder
	if err := openPage(signedInOutput(), fakeBrowser(&calls, noFailure), &printed); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"-s=wt", "open", "about:blank"},
		{"-s=wt", "run-code", cookieCode},
		{"-s=wt", "goto", "https://127.0.0.1:1/"},
		{"-s=wt", "run-code", waitForHeading},
		{"-s=wt", "snapshot"},
	}
	if !slices.EqualFunc(calls, want, slices.Equal) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
	wantPrinted := "web_url: https://127.0.0.1:1/\nmock_url: http://127.0.0.1:2/\nbrowser_session: wt\npid: 11\n" +
		"snapshot output <redacted> <redacted> <redacted>\n"
	if printed.String() != wantPrinted {
		t.Errorf("printed %q, want %q", printed.String(), wantPrinted)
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
	if err := openPage(info, echo, &printed); err != nil {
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
	err := openPage(info, failCookieStep, &printed)
	if err == nil || strings.Contains(err.Error(), "quoted") {
		t.Errorf("err = %v, want a failure without the cookie value", err)
	}
}

func TestOpenPage_SignedOut(t *testing.T) {
	var calls [][]string
	var printed strings.Builder
	info := signedInOutput()
	info.Cookie, info.MockURL = "", ""
	if err := openPage(info, fakeBrowser(&calls, noFailure), &printed); err != nil {
		t.Fatal(err)
	}
	var verbs []string
	for _, c := range calls {
		verbs = append(verbs, c[1])
	}
	if want := []string{"open", "goto", "run-code", "snapshot"}; !slices.Equal(verbs, want) {
		t.Errorf("verbs = %v, want %v", verbs, want)
	}
	if strings.Contains(printed.String(), "mock_url") {
		t.Errorf("printed an unset mock_url:\n%s", printed.String())
	}
}

func TestOpenPage_FailedStep(t *testing.T) {
	steps := []struct{ name, verb string }{
		{"open", "open"},
		{"set cookie", "run-code"},
		{"goto", "goto"},
		{"wait", "run-code"},
		{"snapshot", "snapshot"},
	}
	for i, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			var calls [][]string
			var printed strings.Builder
			err := openPage(signedInOutput(), fakeBrowser(&calls, i), &printed)
			if err == nil || !strings.Contains(err.Error(), step.verb+" failed") || !strings.Contains(err.Error(), step.verb+" output") {
				t.Fatalf("err = %v, want the step name and its output", err)
			}
			if len(calls) != i+1 || calls[i][1] != step.verb {
				t.Errorf("calls = %q, want to stop at call %d (%s)", calls, i, step.verb)
			}
			assertNoSecrets(t, err.Error()+printed.String())
		})
	}
}
