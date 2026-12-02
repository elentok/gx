package fixturectl

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/output"
)

var secrets = []string{"cookie-secret", "password-secret", "totp-secret"}

func signedInOutput() output.Output {
	return output.Output{
		WebURL: "https://127.0.0.1:1/", MockURL: "http://127.0.0.1:2/", BrowserSession: "wt", PID: 11,
		CookieName: "gx_login", Cookie: secrets[0], Password: secrets[1], TOTPSecret: secrets[2],
	}
}

// fakeBrowser records each call and echoes every secret, as playwright-cli
// echoes the code it ran. The step whose verb is failVerb fails.
func fakeBrowser(calls *[][]string, failVerb string) runner {
	return func(args ...string) ([]byte, error) {
		*calls = append(*calls, args)
		out := []byte(args[1] + " output " + strings.Join(secrets, " "))
		if args[1] == failVerb {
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
	if err := openPage(signedInOutput(), fakeBrowser(&calls, ""), &printed); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"-s=wt", "open", "about:blank"},
		{"-s=wt", "cookie-set", "--domain=127.0.0.1", "--path=/", "--secure", "--", "gx_login", secrets[0]},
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

func TestOpenPage_DashCookieIsPositional(t *testing.T) {
	var calls [][]string
	var printed strings.Builder
	info := signedInOutput()
	info.Cookie = "-dash-cookie"
	if err := openPage(info, fakeBrowser(&calls, ""), &printed); err != nil {
		t.Fatal(err)
	}
	set := calls[1]
	sep := slices.Index(set, "--")
	val := slices.Index(set, info.Cookie)
	if sep < 0 || val < sep {
		t.Errorf("cookie-set = %q, want the value after --", set)
	}
}

func TestOpenPage_SignedOut(t *testing.T) {
	var calls [][]string
	var printed strings.Builder
	info := signedInOutput()
	info.Cookie, info.MockURL = "", ""
	if err := openPage(info, fakeBrowser(&calls, ""), &printed); err != nil {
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
	for _, verb := range []string{"open", "cookie-set", "goto", "run-code", "snapshot"} {
		t.Run(verb, func(t *testing.T) {
			var calls [][]string
			var printed strings.Builder
			err := openPage(signedInOutput(), fakeBrowser(&calls, verb), &printed)
			if err == nil || !strings.Contains(err.Error(), verb+" failed") || !strings.Contains(err.Error(), verb+" output") {
				t.Fatalf("err = %v, want the step name and its output", err)
			}
			if got := calls[len(calls)-1][1]; got != verb {
				t.Errorf("last call = %s, want to stop at %s", got, verb)
			}
			assertNoSecrets(t, err.Error()+printed.String())
		})
	}
}
