// Package check runs a project's check config (format, lint, typecheck, test)
// on the changed files or on the whole repo and reports a short result.
package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Kinds lists the check kinds in output order.
var Kinds = []string{"format", "lint", "typecheck", "guards", "test"}

// Command is one kind's config. Changed is empty when the pair has no changed
// command, which means "use the gx default".
type Command struct {
	Off     bool
	Changed string
	// Affected is the command of an --affected run; empty means the kind has none.
	Affected string
	Full     string
	Limits   Limits
	// Always are extra commands that run in every non-full run, next to the
	// scoped command. A --full run already covers them.
	Always []AlwaysEntry
	// BinaryTests are tests that build the project's binary, as `./pkg` or
	// `./pkg:regexp`. The Go affected default adds them on any Go file change.
	BinaryTests []string
	// GoTags are the build tags of the Go affected default's package graph.
	GoTags []string
	// Fallback are globs of files that make an --affected run run Full, next to
	// the file defaults (see fallbackReason).
	Fallback []string
	// AffectedMap maps a glob to extra packages (`./pkg`) a matching changed file
	// adds to the affected set: the reads a package makes outside itself.
	AffectedMap map[string][]string
}

// AlwaysEntry is one extra command. With Files set it runs only when a changed
// file matches one of the globs.
type AlwaysEntry struct {
	Command string
	Files   []string
}

// Limits are the optional time limits of a test entry. A zero duration means
// that limit is off.
type Limits struct {
	Suite time.Duration
	Hang  time.Duration
	Slow  SlowLimits
}

// SlowLimits is the per-test slow limit by brief tool name; a tool that is
// absent has no limit.
type SlowLimits map[string]time.Duration

// slowToolAliases maps the tool names a config spells to brief tool names.
var slowToolAliases = map[string]string{"go": "go-test", "vitest": "vitest", "playwright": "playwright"}

// kindTest is the check kind that runs tests, the only one with limits.
const kindTest = "test"

// kindGuards and kindLint are the check kinds whose failure skips the tests of
// an incremental run.
const (
	kindGuards = "guards"
	kindLint   = "lint"
)

// warnings collects config problems that do not stop a run: a field or kind
// this gx does not know, usually from a repo newer than the installed gx.
type warnings []string

// unknown notes each key of the object raw that is not in known. raw that is
// not an object notes nothing; the caller reports its shape.
func (w *warnings) unknown(where string, raw json.RawMessage, known ...string) {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	for _, key := range slices.Sorted(maps.Keys(m)) {
		if !slices.Contains(known, key) {
			*w = append(*w, fmt.Sprintf("%sunknown field %q; %s", where, key, RebuildHint))
		}
	}
}

func parseLimits(raw json.RawMessage, w *warnings) (Limits, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return Limits{}, errors.New(`limits: want an object {"suite", "slow", "hang"}`)
	}
	var l Limits
	for _, key := range slices.Sorted(maps.Keys(m)) {
		var err error
		switch key {
		case "suite":
			l.Suite, err = parseDuration(key, m[key])
		case "hang":
			l.Hang, err = parseDuration(key, m[key])
		case "slow":
			l.Slow, err = parseSlow(m[key])
		default:
			*w = append(*w, fmt.Sprintf("limits: unknown key %q (want suite, slow, hang); %s", key, RebuildHint))
		}
		if err != nil {
			return Limits{}, err
		}
	}
	return l, nil
}

func parseSlow(raw json.RawMessage) (SlowLimits, error) {
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("limits.slow: %v", err)
		}
		s := SlowLimits{}
		for _, tool := range slices.Sorted(maps.Keys(m)) {
			d, err := parseDuration("slow."+tool, m[tool])
			if err != nil {
				return nil, err
			}
			name, ok := slowToolAliases[tool]
			if !ok {
				return nil, fmt.Errorf("limits.slow: unknown tool %q (want %s)", tool, strings.Join(slices.Sorted(maps.Keys(slowToolAliases)), ", "))
			}
			s[name] = d
		}
		return s, nil
	}
	d, err := parseDuration("slow", raw)
	if err != nil {
		return nil, err
	}
	s := SlowLimits{}
	for _, name := range slowToolAliases {
		s[name] = d
	}
	return s, nil
}

func parseDuration(key string, raw json.RawMessage) (time.Duration, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return 0, fmt.Errorf("limits.%s: want a duration string like \"20s\"", key)
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("limits.%s: %q is not a positive duration like \"20s\"", key, s)
	}
	return d, nil
}

// RebuildHint is appended to an unknown-field, unknown-kind or wrong-type
// error: the usual cause is an installed gx older than the config's repo.
const RebuildHint = "this gx may be older than the repo; rebuild it with `go install github.com/elentok/gx@latest` (in the gx repo: `go install .`)"

// Config maps a kind to its command; a missing kind is unconfigured.
type Config map[string]Command

// ParseConfig validates the checks JSON a person writes: a key this gx does
// not know is an error here. The error is one line naming the problem.
// Loading for a run (LoadConfig, LoadSetup, Run) only warns about such a key.
func ParseConfig(data []byte) (Config, error) {
	cfg, extra, err := parseConfig(data)
	if err == nil && len(extra.warnings) > 0 {
		return nil, errors.New(extra.warnings[0])
	}
	return cfg, err
}

// reserved holds the config keys that are not check kinds.
type reserved struct {
	setup      []string
	largeFiles LargeFiles
	// where names the place that holds the checks in force, for messages.
	where string
	// warnings are the ignored keys of the checks in force.
	warnings warnings
}

// noReserved is what a config without reserved keys means. Its where is the
// place a first command would go.
func noReserved() reserved {
	return reserved{largeFiles: LargeFiles{MaxBytes: defaultMaxFileBytes}, where: mainChecksWhere}
}

// SetupKey is a reserved config key, not a check kind: the shell commands to
// run in a fresh worktree, in order.
const SetupKey = "setup"

var errSetupShape = errors.New(`"setup" must be a list of non-empty command strings; ` + RebuildHint)

func parseSetup(raw json.RawMessage) ([]string, error) {
	var cmds []string
	// A nil slice after a clean unmarshal means the value was null.
	if err := json.Unmarshal(raw, &cmds); err != nil || cmds == nil || slices.Contains(cmds, "") {
		return nil, errSetupShape
	}
	return cmds, nil
}

func parseConfig(data []byte) (Config, reserved, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, reserved{}, fmt.Errorf("invalid JSON: %v", err)
	}
	cfg := Config{}
	extra := noReserved()
	for _, key := range slices.Sorted(maps.Keys(top)) {
		var err error
		switch {
		case key == "$schema":
		case key == SetupKey:
			extra.setup, err = parseSetup(top[key])
		case key == LargeFilesKey:
			extra.largeFiles, err = parseLargeFiles(top[key], &extra.warnings)
		case !slices.Contains(Kinds, key):
			extra.warnings = append(extra.warnings, fmt.Sprintf("unknown kind %q (want %s); %s", key, strings.Join(Kinds, ", "), RebuildHint))
		default:
			var c Command
			var w warnings
			if c, err = parseCommand(key, top[key], &w); err != nil {
				err = fmt.Errorf("%s: %w", key, err)
			}
			for _, msg := range w {
				extra.warnings = append(extra.warnings, key+": "+msg)
			}
			cfg[key] = c
		}
		if err != nil {
			return nil, reserved{}, err
		}
	}
	return cfg, extra, nil
}

func parseCommand(kind string, raw json.RawMessage, w *warnings) (Command, error) {
	raw = bytes.TrimSpace(raw)
	switch {
	case string(raw) == "false":
		return Command{Off: true}, nil
	case bytes.HasPrefix(raw, []byte(`"`)):
		var s string
		if err := json.Unmarshal(raw, &s); err != nil || s == "" {
			return Command{}, errors.New("command must not be empty")
		}
		return Command{Changed: s, Full: s}, nil
	case bytes.HasPrefix(raw, []byte("{")):
		var pair struct {
			Changed  *string         `json:"changed"`
			Affected *string         `json:"affected"`
			Full     *string         `json:"full"`
			Limits   json.RawMessage `json:"limits"`
			Always   json.RawMessage `json:"always"`

			BinaryTests []string `json:"binary-tests"`
			GoTags      []string `json:"go-tags"`

			Fallback    []string            `json:"fallback"`
			AffectedMap map[string][]string `json:"affected-map"`
		}
		if err := json.Unmarshal(raw, &pair); err != nil {
			return Command{}, fmt.Errorf("want {\"changed\": string, \"full\": string}: %v; %s", err, RebuildHint)
		}
		w.unknown("", raw, "changed", "affected", "full", "limits", "always",
			"binary-tests", "go-tags", "fallback", "affected-map")
		if pair.Full == nil || *pair.Full == "" {
			return Command{}, errors.New(`"full" is required`)
		}
		c := Command{Full: *pair.Full}
		if pair.Changed != nil {
			if *pair.Changed == "" {
				return Command{}, errors.New(`"changed" must not be empty`)
			}
			c.Changed = *pair.Changed
		}
		if pair.Affected != nil {
			if *pair.Affected == "" {
				return Command{}, errors.New(`"affected" must not be empty`)
			}
			c.Affected = *pair.Affected
		}
		if pair.BinaryTests != nil || pair.GoTags != nil {
			if kind != kindTest {
				return Command{}, fmt.Errorf(`"binary-tests" and "go-tags": only the %q kind takes them`, kindTest)
			}
			if slices.Contains(pair.BinaryTests, "") || slices.Contains(pair.GoTags, "") {
				return Command{}, errors.New(`"binary-tests" and "go-tags" must not hold an empty string`)
			}
			c.BinaryTests, c.GoTags = pair.BinaryTests, pair.GoTags
		}
		if pair.Fallback != nil || pair.AffectedMap != nil {
			if kind != kindTest {
				return Command{}, fmt.Errorf(`"fallback" and "affected-map": only the %q kind takes them`, kindTest)
			}
			if slices.Contains(pair.Fallback, "") {
				return Command{}, errors.New(`"fallback" must not hold an empty glob`)
			}
			for glob, pkgs := range pair.AffectedMap {
				if glob == "" || slices.Contains(pkgs, "") {
					return Command{}, errors.New(`"affected-map" needs non-empty globs and packages`)
				}
			}
			c.Fallback, c.AffectedMap = pair.Fallback, pair.AffectedMap
		}
		if pair.Limits != nil {
			if kind != kindTest {
				return Command{}, fmt.Errorf("limits: only the %q kind takes limits", kindTest)
			}
			l, err := parseLimits(pair.Limits, w)
			if err != nil {
				return Command{}, err
			}
			c.Limits = l
		}
		if pair.Always != nil {
			var items []json.RawMessage
			if err := json.Unmarshal(pair.Always, &items); err != nil {
				return Command{}, errAlwaysShape
			}
			for _, item := range items {
				e, err := parseAlwaysEntry(item, w)
				if err != nil {
					return Command{}, err
				}
				c.Always = append(c.Always, e)
			}
		}
		return c, nil
	}
	return Command{}, errors.New(`want a command string, false or {"changed", "full"}; ` + RebuildHint)
}

var errAlwaysShape = errors.New(`"always" must be a list of command strings or {"command", "files"} objects; ` + RebuildHint)

func parseAlwaysEntry(raw json.RawMessage, w *warnings) (AlwaysEntry, error) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if s == "" {
			return AlwaysEntry{}, errors.New(`"always" must not hold an empty command`)
		}
		return AlwaysEntry{Command: s}, nil
	}
	var obj struct {
		Command string   `json:"command"`
		Files   []string `json:"files"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return AlwaysEntry{}, errAlwaysShape
	}
	w.unknown("always: ", raw, "command", "files")
	if obj.Command == "" {
		return AlwaysEntry{}, errors.New(`"always" object needs a non-empty "command"`)
	}
	if len(obj.Files) == 0 || slices.Contains(obj.Files, "") {
		return AlwaysEntry{}, errors.New(`"always" object needs a non-empty "files" list of globs`)
	}
	return AlwaysEntry{Command: obj.Command, Files: obj.Files}, nil
}

// LoadConfig resolves the config: the repo checks (see RepoChecks), else
// projectChecks (called only when the repo has none), else none.
func LoadConfig(root string, projectChecks func() (json.RawMessage, error)) (Config, error) {
	cfg, _, err := loadParsed(root, projectChecks)
	return cfg, err
}

// LoadSetup resolves the setup commands the same way LoadConfig resolves the
// config. Open decision: when the repo checks exist but have no "setup", the
// result is empty and project.json is not consulted, because the repo checks
// win whole.
func LoadSetup(root string, projectChecks func() (json.RawMessage, error)) ([]string, error) {
	_, extra, err := loadParsed(root, projectChecks)
	return extra.setup, err
}

func loadParsed(root string, projectChecks func() (json.RawMessage, error)) (Config, reserved, error) {
	path, data, fileWarns, err := repoChecks(root)
	if err != nil {
		return nil, reserved{}, err
	}
	withFileWarns := func(extra reserved) reserved {
		extra.warnings = append(fileWarns, extra.warnings...)
		return extra
	}
	if path != "" {
		where, prefix := path, path
		if path == MainConfigPath {
			where, prefix = mainChecksWhere, path+": "+mainChecksKey
		}
		cfg, extra, err := parseConfig(data)
		if err != nil {
			return nil, reserved{}, fmt.Errorf("%s: %w", prefix, err)
		}
		extra.where = where
		extra.warnings = prefixed(prefix+": ", extra.warnings)
		return cfg, withFileWarns(extra), nil
	}
	if projectChecks == nil {
		return Config{}, withFileWarns(noReserved()), nil
	}
	raw, err := projectChecks()
	if err != nil {
		return nil, reserved{}, err
	}
	if len(raw) == 0 {
		return Config{}, withFileWarns(noReserved()), nil
	}
	cfg, extra, err := parseConfig(raw)
	if err != nil {
		return nil, reserved{}, fmt.Errorf("project.json checks: %w", err)
	}
	extra.where = "the checks key of project.json"
	extra.warnings = prefixed("project.json checks: ", extra.warnings)
	return cfg, withFileWarns(extra), nil
}

func prefixed(prefix string, w warnings) warnings {
	out := make(warnings, len(w))
	for i, msg := range w {
		out[i] = prefix + msg
	}
	return out
}
