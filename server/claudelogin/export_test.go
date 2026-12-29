package claudelogin

// SavedUnchecked reports the only state Cancel refuses as already saved: the
// sign-in process has exited and the new login is still being checked. A status
// call cannot show this, since the interval checks make the same call.
func (s *signIns) SavedUnchecked() (saved bool) {
	s.change(func() { saved = s.open() && s.run.exited && s.run.State == SignInChecking })
	return saved
}
