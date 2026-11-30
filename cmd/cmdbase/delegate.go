package cmdbase

import "github.com/elentok/gx/selfbuild"

// Delegate re-runs gx with the build of the gx checkout the caller is in. done
// true means the build ran and err carries its exit code.
func (e Env) Delegate(d *selfbuild.Delegation) (done bool, err error) {
	if d == nil {
		return false, nil
	}
	dir, err := e.Cwd()
	if err != nil {
		return false, err
	}
	stateDir, err := e.Dirs().StateDir()
	if err != nil {
		return false, err
	}
	done, code, err := d.Run(dir, stateDir, e.Env,
		selfbuild.Streams{In: e.Stdin, Out: e.Stdout, Err: e.Stderr})
	if err == nil && code != 0 {
		err = &ExitError{Code: code}
	}
	return done, err
}
