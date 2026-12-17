package files

import "path/filepath"

// GxDirs are gx's own folders: the part of the hosted-files rule that also
// guards folder completion.
type GxDirs struct {
	State, Sessions, Conversations string
	// ConfigPath is the config file; its folder is denied.
	ConfigPath string
	// Data is denied except TicketsStore.
	Data         string
	TicketsStore string
}

// NewDenyChecker builds a Checker that holds only the gx-folder and secret-name
// rules: no roots, no git process, so it is cheap enough to run per keystroke.
// The hosted-files checker adds its roots on top.
func NewDenyChecker(d GxDirs) *Checker {
	denied := []string{d.State, d.Sessions, d.Conversations}
	if d.ConfigPath != "" {
		denied = append(denied, filepath.Dir(d.ConfigPath))
	}
	c := &Checker{
		DeniedDirs:   func() []string { return denied },
		TicketsStore: func() string { return d.TicketsStore },
	}
	if d.Data != "" {
		c.DataDir = func() string { return d.Data }
	}
	return c
}

// DeniedDir reports whether path, typed or symlink-resolved, is inside a gx
// folder or has a secret name in it.
func (c *Checker) DeniedDir(path string) bool {
	requested := filepath.Clean(path)
	resolved := Resolve(requested)
	return c.inGxFolder(requested) || c.inGxFolder(resolved) || denied(requested) || denied(resolved)
}
