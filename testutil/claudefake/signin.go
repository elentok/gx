package claudefake

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

// The values of State.SignIn; empty means SignInOK.
const (
	SignInOK          = "ok"
	SignInHoldLink    = "hold-link"    // no link, and no end
	SignInHoldCode    = "hold-code"    // takes a code and says nothing
	SignInBadCode     = "bad-code"     // takes no code, and stays open
	SignInRefusedCode = "refused-code" // says it cannot log in, then exits 1
	SignInFail        = "fail"         // exits 1 with no link
	SignInNoLink      = "no-link"      // opens the browser line only, and no end
)

// What `auth login` prints, and who SignInOK logs in.
const (
	SignInURL        = "https://claude.com/cai/oauth/authorize?code=true&client_id=fake&state=fake"
	SignInBadLine    = "That doesn't look like the full code. Copy all of it, including the # in the middle."
	SignInRefusal    = "Couldn't log in: That code wasn't accepted. It may be incomplete, expired, already used, or from an earlier sign-in attempt. Sign in again to get a new code."
	SignInFailure    = "Couldn't log in: Token exchange failed (500): Internal Server Error"
	SignInEmail      = "signin@example.com"
	SignInPlan       = "pro"
	signInOpening    = "Opening browser to sign in…"
	signInPrompt     = "Paste code here if prompted > "
	signInExitDelay  = 100 * time.Millisecond
	quietBrowserPath = "/usr/bin/true"
)

func isSignIn(args []string) bool {
	n := len(args)
	return n >= 2 && args[n-2] == "auth" && args[n-1] == "login"
}

// signIn is the whole of one `auth login`.
func signIn(state State, stdin io.Reader, stdout, stderr io.Writer) int {
	// The real claude opens $BROWSER, so a test sees an opener gx let through.
	if browser := os.Getenv("BROWSER"); browser != "" && browser != quietBrowserPath {
		cmd := exec.Command(browser, SignInURL)
		cmd.Env = os.Environ()
		if err := cmd.Run(); err != nil {
			return fail(err)
		}
	}
	mode := state.SignIn
	if mode == "" {
		mode = SignInOK
	}
	switch mode {
	case SignInFail:
		fmt.Fprintln(stderr, SignInFailure)
		return 1
	case SignInHoldLink:
		return hold()
	}
	fmt.Fprintln(stdout, signInOpening)
	if mode == SignInNoLink {
		return hold()
	}
	// The prompt has no newline, so what follows it is on its line.
	fmt.Fprintf(stdout, "If the browser didn't open, visit:\n%s\n%s", SignInURL, signInPrompt)
	codes := bufio.NewScanner(stdin)
	for codes.Scan() {
		switch mode {
		case SignInOK:
			if err := Edit(os.Getenv(DirEnv), logIn); err != nil {
				return fail(err)
			}
			fmt.Fprintln(stdout, "Login successful.")
			return 0
		case SignInHoldCode:
			return hold()
		case SignInBadCode:
			fmt.Fprintf(stdout, "%s\n%s", SignInBadLine, signInPrompt)
		case SignInRefusedCode:
			fmt.Fprintln(stderr, SignInRefusal)
			delay := state.SignInExitDelay
			if delay == 0 {
				delay = signInExitDelay
			}
			time.Sleep(delay)
			return 1
		default:
			return fail(fmt.Errorf("unknown SignIn %q", mode))
		}
	}
	if err := codes.Err(); err != nil {
		return fail(err)
	}
	// A closed stdin does not end the real process.
	return hold()
}

func logIn(s *State) {
	s.LoggedIn, s.AuthMethod, s.Email, s.SubscriptionType = true, "claude.ai", SignInEmail, SignInPlan
	if s.API == APILoggedOut {
		s.API = APIOK
	}
}

// hold waits to be killed; the limit is so one nobody stopped does not stay.
func hold() int {
	time.Sleep(hangFor)
	return 1
}
