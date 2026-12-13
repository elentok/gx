// Package agentenv holds the rules for agent environment variables: which
// NAME=value entry is good and how a launch expands the lists. Stdlib only,
// so config, the registry and the server can all import it. It never reads
// the process env: the caller passes the server's env in.
package agentenv

import (
	"errors"
	"strings"
)

// Skipped is an entry a launch did not apply.
type Skipped struct {
	Entry   string
	Reason  string
	Project bool
}

const (
	reasonGX      = "names that start with GX_ are reserved for gx."
	reasonNeeded  = "gx needs this name."
	reasonSession = "gx reads this name to find the agent's session."
	reasonNoEq    = "there is no = after the name."
	reasonName    = "the name must use letters, digits and _ and not start with a digit."
)

var refused = map[string]string{
	"HOME":                      reasonNeeded,
	"CLAUDE_CONFIG_DIR":         reasonNeeded,
	"CODEX_HOME":                reasonNeeded,
	"XDG_DATA_HOME":             reasonNeeded,
	"XDG_STATE_HOME":            reasonNeeded,
	"XDG_CACHE_HOME":            reasonNeeded,
	"XDG_CONFIG_HOME":           reasonNeeded,
	"TERM":                      reasonNeeded,
	"COLORTERM":                 reasonNeeded,
	"DISABLE_AUTOUPDATER":       reasonNeeded,
	"CLAUDECODE":                reasonNeeded,
	"CLAUDE_CODE_ENTRYPOINT":    reasonNeeded,
	"CLAUDE_CODE_CHILD_SESSION": reasonNeeded,
	"CLAUDE_CODE_SESSION_ID":    reasonSession,
	"CODEX_THREAD_ID":           reasonSession,
}

// validName reports whether s matches [A-Za-z_][A-Za-z0-9_]*.
func validName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !letter && (i == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// Parse splits an entry at the first = and returns the name and the value as
// typed. The error text is the reason the entry is not good.
func Parse(entry string) (name, value string, err error) {
	name, value, ok := strings.Cut(entry, "=")
	if !ok {
		return "", "", errors.New(reasonNoEq)
	}
	if !validName(name) {
		return "", "", errors.New(reasonName)
	}
	if strings.HasPrefix(name, "GX_") {
		return "", "", errors.New(reasonGX)
	}
	if reason, ok := refused[name]; ok {
		return "", "", errors.New(reason)
	}
	return name, value, nil
}

// SkipReasons returns one reason per entry, by index. An empty string means a
// launch applies the entry. The first good entry of a name applies; a bad
// entry does not claim its name.
func SkipReasons(entries []string) []string {
	reasons := make([]string, len(entries))
	seen := map[string]bool{}
	for i, e := range entries {
		name, _, err := Parse(e)
		switch {
		case err != nil:
			reasons[i] = err.Error()
		case seen[name]:
			reasons[i] = "the name " + name + " is set by an earlier entry."
		default:
			seen[name] = true
		}
	}
	return reasons
}

// Build returns the variables a launch sets, as NAME=value, one per name, plus
// the skipped entries. It does not return serverEnv: the caller appends the
// result after it. A row sees the server env, then the rows above it (global
// first); a project row wins over a global row of the same name.
func Build(serverEnv, global, project []string) ([]string, []Skipped) {
	env := make(map[string]string, len(serverEnv))
	for _, e := range serverEnv {
		if k, v, ok := strings.Cut(e, "="); ok {
			env[k] = v
		}
	}
	var order []string
	set := map[string]string{}
	var skipped []Skipped
	apply := func(entries []string, isProject bool) {
		reasons := SkipReasons(entries)
		for i, e := range entries {
			if reasons[i] != "" {
				skipped = append(skipped, Skipped{Entry: e, Reason: reasons[i], Project: isProject})
				continue
			}
			name, value, _ := Parse(e)
			value = expand(value, env)
			env[name] = value
			if _, ok := set[name]; !ok {
				order = append(order, name)
			}
			set[name] = value
		}
	}
	apply(global, false)
	apply(project, true)
	vars := make([]string, 0, len(order))
	for _, n := range order {
		vars = append(vars, n+"="+set[n])
	}
	return vars, skipped
}

// CheckWrite returns the reason a write of next must be refused, or nil. An
// entry whose text is already in stored (counted per occurrence) is kept as
// it is, so a hand-typed bad entry survives other edits. A new entry the
// rules would skip is refused, and so is a name that ends up with more good
// entries than one or the stored list held.
func CheckWrite(stored, next []string) error {
	left := map[string]int{}
	storedGood := map[string]int{}
	for _, e := range stored {
		left[e]++
		if name, _, err := Parse(e); err == nil {
			storedGood[name]++
		}
	}
	reasons := SkipReasons(next)
	nextGood := map[string]int{}
	for i, e := range next {
		name, _, perr := Parse(e)
		if perr == nil {
			nextGood[name]++
		}
		if left[e] > 0 {
			left[e]--
			continue
		}
		if reasons[i] != "" {
			return errors.New(reasons[i])
		}
	}
	for _, e := range next {
		if name, _, err := Parse(e); err == nil && nextGood[name] > max(1, storedGood[name]) {
			return errors.New("the name " + name + " is set by an earlier entry.")
		}
	}
	return nil
}

// expand replaces ${NAME} with its value in env in one pass: text that arrives
// inside a value is not scanned again. Anything else stays as typed.
func expand(s string, env map[string]string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '$' && i+1 < len(s) && s[i+1] == '{' {
			if end := strings.IndexByte(s[i+2:], '}'); end >= 0 {
				if name := s[i+2 : i+2+end]; validName(name) {
					b.WriteString(env[name])
					i += 2 + end
					continue
				}
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
