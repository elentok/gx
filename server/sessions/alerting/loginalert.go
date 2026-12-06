package alerting

// LoginState is what the session alerts need of the watched Claude login.
type LoginState struct {
	// Applies: gx watches a Claude login, which then decides what a session's
	// login error alerts.
	Applies bool
	// Blocking: the login has its own notice, so a session sends none.
	Blocking bool
}

// loginAlertCase is one moment where a login error alert may go out.
type loginAlertCase struct {
	LoginState
	// FromTest: the alert is the session's own, sent once the test of its login
	// error has ended; otherwise it comes from the session's transcript failure.
	FromTest bool
}

// sendsLoginAlert is the one decision whether a login error alert goes out.
// Blocking only matters at the moment the test ends, so the banner firing
// later leaves it unset.
func sendsLoginAlert(c loginAlertCase) bool {
	if c.FromTest {
		return !c.Blocking
	}
	return !c.Applies
}
