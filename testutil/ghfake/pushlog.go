package ghfake

import (
	"os"
	"path/filepath"
	"strings"
)

// Push is one ref update the code under test sent to the bare origin.
type Push struct {
	Old, New, Ref string
	// Refused is true when the origin's pre-receive hook rejected the update.
	Refused bool
}

// A push log is plain text in the bare repo, one "old new ref pushed|refused"
// line per ref. git does not tell a hook whether the client sent a lease, so
// the log cannot say.
const (
	pushLogFile   = "gx-push.log"
	pushRefuseRef = "gx-push-refuse"
)

// InstallPushLog makes every push to the bare repo after this call land in its
// push log. A push to a branch in refuse is rejected and logged as refused.
// Call it once the scenario has seeded the origin, so seeding is not logged.
func InstallPushLog(bare string, refuse []string) error {
	log := filepath.Join(bare, pushLogFile)
	refs := filepath.Join(bare, pushRefuseRef)
	var refusing strings.Builder
	for _, b := range refuse {
		refusing.WriteString("refs/heads/")
		refusing.WriteString(b)
		refusing.WriteString("\n")
	}
	if err := os.WriteFile(refs, []byte(refusing.String()), 0o644); err != nil {
		return err
	}
	pre := "#!/bin/sh\nstatus=0\nwhile read old new ref; do\n" +
		"  if grep -qxF \"$ref\" '" + refs + "'; then echo \"$old $new $ref refused\" >> '" + log + "'; status=1; fi\n" +
		"done\nexit $status\n"
	post := "#!/bin/sh\nwhile read old new ref; do echo \"$old $new $ref pushed\" >> '" + log + "'; done\n"
	for name, body := range map[string]string{"pre-receive": pre, "post-receive": post} {
		if err := os.WriteFile(filepath.Join(bare, "hooks", name), []byte(body), 0o755); err != nil {
			return err
		}
	}
	return nil
}

// ReadPushLog is every push logged at the bare repo since InstallPushLog, in
// order. A repo with no pushes yet gives none.
func ReadPushLog(bare string) ([]Push, error) {
	data, err := os.ReadFile(filepath.Join(bare, pushLogFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Push
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		if f := strings.Fields(line); len(f) == 4 {
			out = append(out, Push{Old: f[0], New: f[1], Ref: f[2], Refused: f[3] == "refused"})
		}
	}
	return out, nil
}
