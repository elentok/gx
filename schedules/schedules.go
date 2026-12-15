// Package schedules stores Schedules: a prompt plus run times, one markdown
// file per Schedule at <ticket store>/<project dir>/.schedules/<slug>.md. The
// folder is dot-prefixed so every store scan skips it, and nothing
// per-machine (no lock file) lives in it: the store commit loop shares it.
package schedules

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
)

const (
	// Version is the stored format version. 2 added the action; a reader
	// skips a file with a higher version.
	Version = 2
	// DefaultLateLimitHours is the Late limit when none is given.
	DefaultLateLimitHours = 2.0
	// DefaultRunLimitHours is the shell run time limit when none is given.
	DefaultRunLimitHours = 6.0

	dirName = ".schedules"
)

// Reasons a Schedule is refused. The server maps them to refusals.
const (
	ReasonEmptyName        = "empty-name"
	ReasonEmptyPrompt      = "empty-prompt"
	ReasonNoDays           = "no-days"
	ReasonNoTimes          = "no-times"
	ReasonInvalidTime      = "invalid-time"
	ReasonInvalidLateLimit = "invalid-late-limit"
	ReasonInvalidHarness   = "invalid-harness"
	ReasonInvalidTier      = "invalid-tier"
	ReasonSlugExists       = "slug-exists"
	ReasonInvalidProject   = "invalid-project"
	ReasonInvalidAction    = "invalid-action"
	// ReasonDailyCheckText refuses text for a Daily full check, which has no command.
	ReasonDailyCheckText = "daily-check-has-no-text"
	// ReasonUnsupported is the reason of ErrUnsupported.
	ReasonUnsupported = "unsupported-schedule"
)

// Action is what a Schedule does when it is due.
type Action string

const (
	// ActionAgentPrompt is the default: a file with no action runs a prompt.
	ActionAgentPrompt    Action = "agent-prompt"
	ActionShell          Action = "shell"
	ActionCleanup        Action = "cleanup"
	ActionDailyFullCheck Action = "daily-full-check"
)

// Actions lists the known actions.
var Actions = []Action{ActionAgentPrompt, ActionShell, ActionCleanup, ActionDailyFullCheck}

// Normalized maps the empty action to Agent prompt.
func (a Action) Normalized() Action {
	if a == "" {
		return ActionAgentPrompt
	}
	return a
}

// IsShellLike reports whether the action runs a command: Shell or Daily full check.
func (a Action) IsShellLike() bool {
	n := a.Normalized()
	return n == ActionShell || n == ActionDailyFullCheck
}

// IsDaily reports whether the action is a Daily full check.
func (a Action) IsDaily() bool { return a.Normalized() == ActionDailyFullCheck }

// IsCleanup reports whether the action is Cleanup.
func (a Action) IsCleanup() bool { return a.Normalized() == ActionCleanup }

// IsAgentPrompt reports whether the action runs an Agent prompt.
func (a Action) IsAgentPrompt() bool { return a.Normalized() == ActionAgentPrompt }

// ExitCodeOf turns a finished command's error into its exit code. ok is false
// when the error is not an exit status; a nil error is code 0.
func ExitCodeOf(err error) (code int, ok bool) {
	if err == nil {
		return 0, true
	}
	if ee, isExit := errors.AsType[*exec.ExitError](err); isExit {
		return ee.ExitCode(), true
	}
	return 0, false
}

// ErrNotFound is returned when a Schedule does not exist.
var ErrNotFound = errors.New("schedule not found")

// ErrUnsupported is returned by Get for a file this reader cannot run: an
// unknown action or a version above Version. List skips such files.
var ErrUnsupported = &Error{Reason: ReasonUnsupported, Detail: "unknown action or newer version"}

// Error is a refusal with a stable Reason.
type Error struct {
	Reason string
	Detail string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Reason
	}
	return e.Reason + ": " + e.Detail
}

// ReasonOf returns the Reason of a refusal, or "" for any other error.
func ReasonOf(err error) string {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Reason
	}
	return ""
}

func refuse(reason, detail string) error { return &Error{Reason: reason, Detail: detail} }

// Schedule is a stored prompt plus its run times. The project is the
// directory it lives in and is never written to the file.
type Schedule struct {
	Name string `yaml:"name"`
	Slug string `yaml:"-"`
	// Project is the project name (tickets.ProjectName of its directory).
	Project string `yaml:"-"`
	// Prompt is the Agent prompt, or the command of a Shell Schedule; empty for
	// Cleanup and Daily full check. Never part of the inline frontmatter.
	Prompt string `yaml:"-"`
	// Action is "" (Agent prompt) or one of Actions. It never changes after create.
	Action Action `yaml:"action,omitempty"`
	// Days are weekdays; Times are "HH:MM" local time. Sorted, no duplicates.
	Days  []time.Weekday `yaml:"days"`
	Times []string       `yaml:"times"`
	// Harness is "" (Default, resolved on every run), "claude" or "codex".
	Harness string `yaml:"harness,omitempty"`
	// Tier is "" (worker), "light", "worker" or "strongest"; each run launches on it.
	Tier           string  `yaml:"tier,omitempty"`
	LateLimitHours float64 `yaml:"late_limit_hours"`
	// RunLimitHours is how long a shell run may hold its locks; zero means DefaultRunLimitHours.
	// An old reader ignores the key, so the file version stays.
	RunLimitHours float64   `yaml:"run_limit_hours,omitempty"`
	CreatedAt     time.Time `yaml:"created_at"`
	UpdatedAt     time.Time `yaml:"updated_at"`
}

// frontmatter is the stored form. Unknown keys are ignored on read, so a later
// "when" form (cron) does not break older readers.
type frontmatter struct {
	Version int `yaml:"version"`
	// Command holds a Shell Schedule's command. The body stays empty for every
	// non-Agent action, so an old reader finds no prompt to run.
	Command  string `yaml:"command,omitempty"`
	Schedule `yaml:",inline"`
}

// Item is one listed Schedule.
type Item struct {
	Schedule
	// Registered reports whether the project directory has a project.json.
	Registered bool
}

var timeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// Validate checks s and normalises it: times and days sorted with duplicates
// collapsed, a zero Late limit defaulted. Project and slug are not checked here.
func Validate(s *Schedule) error {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		return refuse(ReasonEmptyName, "")
	}
	if !slices.Contains(Actions, s.Action.Normalized()) {
		return refuse(ReasonInvalidAction, string(s.Action))
	}
	switch s.Action.Normalized() {
	case ActionAgentPrompt, ActionShell:
		if strings.TrimSpace(s.Prompt) == "" {
			return refuse(ReasonEmptyPrompt, "")
		}
	case ActionDailyFullCheck:
		if strings.TrimSpace(s.Prompt) != "" {
			return refuse(ReasonDailyCheckText, "")
		}
		s.Prompt = ""
	case ActionCleanup:
		s.Prompt = ""
	}
	if len(s.Days) == 0 {
		return refuse(ReasonNoDays, "")
	}
	for _, d := range s.Days {
		if d < time.Sunday || d > time.Saturday {
			return refuse(ReasonNoDays, fmt.Sprintf("invalid weekday %d", int(d)))
		}
	}
	if len(s.Times) == 0 {
		return refuse(ReasonNoTimes, "")
	}
	for _, tm := range s.Times {
		if !timeRe.MatchString(tm) {
			return refuse(ReasonInvalidTime, tm)
		}
	}
	if s.LateLimitHours == 0 {
		s.LateLimitHours = DefaultLateLimitHours
	}
	if !(s.LateLimitHours > 0) {
		return refuse(ReasonInvalidLateLimit, fmt.Sprint(s.LateLimitHours))
	}
	if err := agent.ValidateAgentKind(agent.AgentKind(s.Harness)); err != nil {
		return refuse(ReasonInvalidHarness, err.Error())
	}
	if s.Tier != "" && !agent.Tier(s.Tier).Valid() {
		return refuse(ReasonInvalidTier, s.Tier)
	}
	s.Times = uniqueSorted(s.Times)
	s.Days = uniqueSorted(s.Days)
	return nil
}

func uniqueSorted[T cmp.Ordered](in []T) []T {
	out := slices.Clone(in)
	slices.Sort(out)
	return slices.Compact(out)
}

// Store reads and writes Schedules under one ticket store directory.
type Store struct {
	dir string
	mu  sync.Mutex
	now func() time.Time
}

// NewStore returns a Store over the ticket store directory dir.
func NewStore(dir string) *Store {
	return &Store{dir: dir, now: time.Now}
}

// WithClock sets the clock that stamps created_at and updated_at.
func (st *Store) WithClock(now func() time.Time) *Store {
	st.now = now
	return st
}

// ProjectNameOf is the project name for a project directory.
func ProjectNameOf(dir string) string { return tickets.ProjectName(dir) }

func (st *Store) path(project, slug string) string {
	return filepath.Join(st.dir, project, dirName, slug+".md")
}

// projectDir resolves a project name to its directory under the store. A
// project is a plain directory name directly under the store.
func (st *Store) projectDir(project string) (string, error) {
	if project == "" || project != filepath.Base(project) || strings.HasPrefix(project, ".") {
		return "", refuse(ReasonInvalidProject, project)
	}
	info, err := os.Stat(filepath.Join(st.dir, project))
	if err != nil || !info.IsDir() {
		return "", refuse(ReasonInvalidProject, project)
	}
	return filepath.Join(st.dir, project), nil
}

// Create validates s and stores it under project (a directory name in the
// store). The slug comes from the name and is fixed from then on.
func (st *Store) Create(project string, s Schedule) (Schedule, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, err := st.projectDir(project); err != nil {
		return Schedule{}, err
	}
	if err := Validate(&s); err != nil {
		return Schedule{}, err
	}
	s.Slug = oneoff.Slug(s.Name)
	s.Project = ProjectNameOf(filepath.Join(st.dir, project))
	if _, err := os.Stat(st.path(project, s.Slug)); err == nil {
		return Schedule{}, refuse(ReasonSlugExists, s.Slug)
	}
	now := st.now().UTC()
	s.CreatedAt, s.UpdatedAt = now, now
	return s, st.write(project, s)
}

// Get reads one Schedule.
func (st *Store) Get(project, slug string) (Item, error) {
	pdir, err := st.projectDir(project)
	if err != nil {
		return Item{}, err
	}
	s, err := readFile(st.path(project, slug), slug)
	if err != nil {
		return Item{}, err
	}
	_, statErr := os.Stat(filepath.Join(pdir, "project.json"))
	return Item{Schedule: s, Registered: statErr == nil}, nil
}

var dayNames = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// FormatDays names days as three-letter lowercase abbreviations.
func FormatDays(days []time.Weekday) []string {
	out := make([]string, len(days))
	for i, d := range days {
		out[i] = dayNames[d]
	}
	return out
}

// ParseDays is the inverse of FormatDays.
func ParseDays(names []string) ([]time.Weekday, error) {
	days := make([]time.Weekday, 0, len(names))
	for _, n := range names {
		i := slices.Index(dayNames, strings.ToLower(strings.TrimSpace(n)))
		if i < 0 {
			return nil, errors.New("invalid day " + n)
		}
		days = append(days, time.Weekday(i))
	}
	return days, nil
}

// Update replaces the editable fields of an existing Schedule. The slug and
// project never change: s.Project, when set, must equal project.
func (st *Store) Update(project, slug string, s Schedule) (Schedule, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if s.Project != "" && s.Project != project && s.Project != ProjectNameOf(filepath.Join(st.dir, project)) {
		return Schedule{}, refuse(ReasonInvalidProject, "project cannot change")
	}
	got, err := st.Get(project, slug)
	if err != nil {
		return Schedule{}, err
	}
	old := got.Schedule
	s.Action = old.Action
	if err := Validate(&s); err != nil {
		return Schedule{}, err
	}
	s.Slug, s.Project = old.Slug, old.Project
	s.CreatedAt = old.CreatedAt
	s.UpdatedAt = st.now().UTC()
	return s, st.write(project, s)
}

// Delete removes a Schedule.
func (st *Store) Delete(project, slug string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, err := st.projectDir(project); err != nil {
		return err
	}
	err := os.Remove(st.path(project, slug))
	if os.IsNotExist(err) {
		return ErrNotFound
	}
	return err
}

// List returns every Schedule in every directory directly under the store,
// registered project or not, ordered by project then slug.
func (st *Store) List() ([]Item, error) {
	entries, err := os.ReadDir(st.dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []Item
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		pdir := filepath.Join(st.dir, e.Name())
		files, err := os.ReadDir(filepath.Join(pdir, dirName))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		_, statErr := os.Stat(filepath.Join(pdir, "project.json"))
		for _, f := range files {
			slug, ok := strings.CutSuffix(f.Name(), ".md")
			if !ok || f.IsDir() {
				continue
			}
			s, err := readFile(filepath.Join(pdir, dirName, f.Name()), slug)
			if errors.Is(err, ErrUnsupported) {
				continue
			}
			if err != nil {
				return nil, err
			}
			items = append(items, Item{Schedule: s, Registered: statErr == nil})
		}
	}
	return items, nil
}

func (st *Store) write(project string, s Schedule) error {
	f := frontmatter{Version: Version, Schedule: s}
	body := s.Prompt
	if s.Action.Normalized() != ActionAgentPrompt {
		body = ""
		if s.Action == ActionShell {
			f.Command = s.Prompt
		}
	}
	fm, err := yaml.Marshal(f)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	b.WriteString("---\n")
	b.Write(fm)
	b.WriteString("---\n")
	b.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		b.WriteString("\n")
	}
	p := st.path(project, s.Slug)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(p, b.Bytes())
}

func readFile(path, slug string) (Schedule, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Schedule{}, ErrNotFound
	}
	if err != nil {
		return Schedule{}, err
	}
	rest, ok := strings.CutPrefix(string(data), "---\n")
	if !ok {
		return Schedule{}, fmt.Errorf("%s: missing frontmatter", path)
	}
	head, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		head, ok = strings.CutSuffix(rest, "\n---")
		if !ok {
			return Schedule{}, fmt.Errorf("%s: unterminated frontmatter", path)
		}
	}
	var fm frontmatter
	if err := yaml.Unmarshal([]byte(head), &fm); err != nil {
		return Schedule{}, fmt.Errorf("%s: %w", path, err)
	}
	if fm.Version > Version || !slices.Contains(Actions, fm.Action.Normalized()) {
		return Schedule{}, ErrUnsupported
	}
	s := fm.Schedule
	s.Slug, s.Project = slug, ProjectNameOf(filepath.Dir(filepath.Dir(path)))
	s.Prompt = strings.TrimSuffix(body, "\n")
	switch s.Action {
	case ActionShell:
		s.Prompt = fm.Command
	case ActionCleanup, ActionDailyFullCheck:
		s.Prompt = ""
	}
	return s, nil
}
