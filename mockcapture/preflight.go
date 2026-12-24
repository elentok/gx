package mockcapture

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Preflight names every tool the screen check is missing in env, for a check
// that runs in the worktree dir.
func Preflight(env []string, dir string) error {
	var missing []error
	for _, tool := range []string{"go", "node", "pnpm"} {
		_, err := lookTool(env, tool)
		missing = append(missing, err)
	}
	webui := filepath.Join(dir, "webui")
	if info, err := os.Stat(filepath.Join(webui, "node_modules")); err != nil || !info.IsDir() {
		missing = append(missing, fmt.Errorf("web dependencies missing in %s: run `pnpm install` there", webui))
	}
	if _, err := lookTool(env, "playwright-cli"); err != nil {
		missing = append(missing, err)
	} else {
		missing = append(missing, openBrowser(env, dir))
	}
	return errors.Join(missing...)
}

// openBrowser opens a browser and closes it again. It runs in dir because
// playwright-cli picks its browser from that folder's config.
func openBrowser(env []string, dir string) error {
	session := fmt.Sprintf("-s=gx-preflight-%d", os.Getpid())
	out, stderr, err := playwrightCLI(env, dir, session, "open", "about:blank")
	opened := err == nil && bytes.Contains(out, []byte("### Browser "))
	// A failed open can leave a session behind, so close either way.
	closeOut, closeStderr, closeErr := playwrightCLI(env, dir, session, "close")
	switch {
	case !opened:
		printed := strings.TrimSpace(string(out) + "\n" + string(stderr))
		return fmt.Errorf("playwright-cli cannot open a browser in %s: %w", dir, errors.Join(err, errors.New(printed)))
	case closeErr != nil:
		printed := strings.TrimSpace(string(closeOut) + "\n" + string(closeStderr))
		return fmt.Errorf("playwright-cli cannot close its browser: %w: %s", closeErr, printed)
	}
	return nil
}
