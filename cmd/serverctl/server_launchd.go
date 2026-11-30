package serverctl

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/config"
)

const launchdLabel = "com.elentok.gx.server"

// errLaunchdOnly is what install and uninstall say off macOS.
var errLaunchdOnly = errors.New("gx server install is only supported on macOS")

// serviceManager is the seam for OS supervisors. Only launchd exists today;
// a systemd user unit would be a second implementation.
type serviceManager interface {
	Installed() bool
	Install() error
	// Uninstall boots the job out, removes its definition and reports to w.
	Uninstall(w io.Writer) error
	Start() error
	Stop() error
	// Status describes the job as the supervisor sees it, for the report
	// saved after a start that never answered.
	Status() string
}

// launchdAgent manages the gx server's launchd agent. run executes launchctl
// and is replaced in tests.
type launchdAgent struct {
	agentsDir string
	stateDir  string
	exe       string
	uid       int
	// environ is written into the plist: launchd's own PATH is
	// /usr/bin:/bin:/usr/sbin:/sbin, which has neither git nor the agents.
	environ map[string]string
	run     func(args ...string) error
	// output runs launchctl and returns its combined output.
	output func(args ...string) (string, error)
}

// launchdEnvKeys are the installing shell's variables the server needs: PATH
// to find git and the agent CLIs.
var launchdEnvKeys = []string{"PATH"}

// launchdEnviron picks launchdEnvKeys' non-empty values via getenv.
func launchdEnviron(getenv func(string) string) map[string]string {
	environ := map[string]string{}
	for _, key := range launchdEnvKeys {
		if v := getenv(key); v != "" {
			environ[key] = v
		}
	}
	return environ
}

func newLaunchdAgent(dirs config.Dirs, stateDir string) (*launchdAgent, error) {
	if runtime.GOOS != "darwin" {
		return nil, errLaunchdOnly
	}
	home, err := dirs.Home()
	if err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &launchdAgent{
		agentsDir: filepath.Join(home, "Library", "LaunchAgents"),
		stateDir:  stateDir,
		exe:       exe,
		uid:       os.Getuid(),
		environ:   launchdEnviron(dirs.Getenv),
		run:       runLaunchctl(dirs.Environ()),
		output:    outputLaunchctl(dirs.Environ()),
	}, nil
}

func runLaunchctl(env []string) func(args ...string) error {
	return func(args ...string) error { return launchctl(env, args...) }
}

func outputLaunchctl(env []string) func(args ...string) (string, error) {
	return func(args ...string) (string, error) {
		cmd := exec.Command("launchctl", args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

func launchctl(env []string, args ...string) error {
	cmd := exec.Command("launchctl", args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl %s: %w: %s", strings.Join(args, " "), err, bytes.TrimSpace(out))
	}
	return nil
}

func (a *launchdAgent) plistPath() string {
	return filepath.Join(a.agentsDir, launchdLabel+".plist")
}

func (a *launchdAgent) domain() string { return fmt.Sprintf("gui/%d", a.uid) }

func (a *launchdAgent) target() string { return a.domain() + "/" + launchdLabel }

func (a *launchdAgent) Installed() bool {
	_, err := os.Stat(a.plistPath())
	return err == nil
}

var plistProgramRE = regexp.MustCompile(`(?s)<key>ProgramArguments</key>\s*<array>\s*<string>(.*?)</string>`)

// installedBinary is the binary the installed agent starts, read from its
// plist; false when the plist is missing or has none.
func (a *launchdAgent) installedBinary() (string, bool) {
	raw, err := os.ReadFile(a.plistPath())
	if err != nil {
		return "", false
	}
	m := plistProgramRE.FindSubmatch(raw)
	if m == nil {
		return "", false
	}
	return html.UnescapeString(string(m[1])), true
}

var plistStderrRE = regexp.MustCompile(`(?s)<key>StandardErrorPath</key>\s*<string>(.*?)</string>`)

// otherStateDir is the installed job's state dir when it is not this agent's:
// the label is machine-wide, so a server with its own state dir must leave the
// job alone. A plist that names none counts as this agent's.
func (a *launchdAgent) otherStateDir() (string, bool) {
	raw, err := os.ReadFile(a.plistPath())
	if err != nil {
		return "", false
	}
	m := plistStderrRE.FindSubmatch(raw)
	if m == nil {
		return "", false
	}
	dir := filepath.Dir(html.UnescapeString(string(m[1])))
	return dir, dir != filepath.Clean(a.stateDir)
}

// servesThisStateDir reports an installed job this agent may control.
func (a *launchdAgent) servesThisStateDir() bool {
	_, other := a.otherStateDir()
	return a.Installed() && !other
}

func (a *launchdAgent) refuseOtherStateDir() error {
	if dir, other := a.otherStateDir(); other {
		return fmt.Errorf("the launchd job %s serves another state dir: %s", launchdLabel, dir)
	}
	return nil
}

// restartBinary is the binary a restart would start: the launchd agent's when
// it serves this state dir, else this executable. Empty when neither is known.
func restartBinary(dirs config.Dirs, stateDir string) string {
	if a, err := newLaunchdAgent(dirs, stateDir); err == nil && a.servesThisStateDir() {
		if exe, ok := a.installedBinary(); ok {
			return exe
		}
	}
	exe, _ := os.Executable()
	return exe
}

// plist renders the agent definition. KeepAlive restarts the server only after
// a crash: a clean exit (`gx server stop`) stays stopped.
func (a *launchdAgent) plist() (string, error) {
	esc := func(s string) (string, error) {
		var b bytes.Buffer
		if err := xml.EscapeText(&b, []byte(s)); err != nil {
			return "", err
		}
		return b.String(), nil
	}
	exe, err := esc(a.exe)
	if err != nil {
		return "", err
	}
	stderr, err := esc(filepath.Join(a.stateDir, "server.stderr"))
	if err != nil {
		return "", err
	}
	// So the launchd server resolves the same state dir as the installing shell.
	vars := map[string]string{"XDG_STATE_HOME": filepath.Dir(a.stateDir)}
	maps.Copy(vars, a.environ)
	var environ strings.Builder
	for _, key := range slices.Sorted(maps.Keys(vars)) {
		k, err := esc(key)
		if err != nil {
			return "", err
		}
		v, err := esc(vars[key])
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&environ, "\t\t<key>%s</key>\n\t\t<string>%s</string>\n", k, v)
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>server</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>StandardOutPath</key>
	<string>%s</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
	<key>EnvironmentVariables</key>
	<dict>
%s	</dict>
</dict>
</plist>
`, launchdLabel, exe, stderr, stderr, environ.String()), nil
}

// Install writes the definition and (re)loads it; RunAtLoad starts the server.
func (a *launchdAgent) Install() error {
	if err := a.refuseOtherStateDir(); err != nil {
		return err
	}
	content, err := a.plist()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.agentsDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(a.stateDir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(a.plistPath(), []byte(content), 0o644); err != nil {
		return err
	}
	_ = a.run("bootout", a.target()) // not loaded yet is fine
	return a.bootstrap()
}

// Uninstall boots the job out (which stops a running server) and removes the
// plist. It never runs `launchctl disable`, so a later Install needs no
// `enable`. A loaded job whose plist is gone is still booted out.
func (a *launchdAgent) Uninstall(w io.Writer) error {
	if err := a.refuseOtherStateDir(); err != nil {
		return err
	}
	loaded, running := true, false
	if a.output != nil {
		out, err := a.output("print", a.target())
		loaded = err == nil
		running = loaded && launchctlPrintHasPid(out)
	}
	if loaded {
		if err := a.run("bootout", a.target()); err != nil {
			return err
		}
	}
	removed := false
	if err := os.Remove(a.plistPath()); err == nil {
		removed = true
	} else if !os.IsNotExist(err) {
		return err
	}
	if !loaded && !removed {
		_, err := fmt.Fprintln(w, "not installed")
		return err
	}
	var report strings.Builder
	if removed {
		fmt.Fprintf(&report, "removed %s\n", a.plistPath())
	}
	if running {
		report.WriteString("stopped the running server\n")
	} else {
		report.WriteString("no server was running\n")
	}
	report.WriteString("agent holders keep running\n")
	_, err := io.WriteString(w, report.String())
	return err
}

// launchctlPrintHasPid reports whether `launchctl print` output shows a live
// process: a loaded job between runs has no pid line.
func launchctlPrintHasPid(out string) bool {
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "pid = ") {
			return true
		}
	}
	return false
}

// bootstrapAttempts and bootstrapRetryDelay bound how long bootstrap waits for
// a bootout to finish: it stops the old server asynchronously, and a bootstrap
// racing it fails with "Input/output error".
var (
	bootstrapAttempts   = 20
	bootstrapRetryDelay = 250 * time.Millisecond
)

func (a *launchdAgent) bootstrap() error {
	var err error
	for i := 0; i < bootstrapAttempts; i++ {
		if err = a.run("bootstrap", a.domain(), a.plistPath()); err == nil {
			return nil
		}
		time.Sleep(bootstrapRetryDelay)
	}
	return err
}

// startCheckAttempts and startCheckDelay bound how long Start watches the job
// after starting it for launchd refusing to spawn it.
var (
	startCheckAttempts = 20
	startCheckDelay    = 250 * time.Millisecond
)

// Start starts the job and watches it briefly: launchctl succeeds even when
// launchd then refuses to spawn the binary, and a refused job stays refused
// until it is loaded again. The fallback is Install, which also rewrites the
// plist.
func (a *launchdAgent) Start() error {
	start := func() error { return a.run("kickstart", a.target()) }
	if a.needsReload() {
		start = a.reload
	}
	if err := start(); err != nil {
		return err
	}
	if a.output == nil {
		return nil
	}
	for i := 0; i < startCheckAttempts; i++ {
		out, err := a.output("print", a.target())
		if err == nil {
			switch {
			// First: a running job still shows an earlier run's exit reason.
			case strings.Contains(out, "state = running"):
				return nil
			case strings.Contains(out, "spawn failed"), strings.Contains(out, "OS_REASON_CODESIGNING"):
				saveStartIncident(a.stateDir, out)
				return a.Install()
			}
		}
		time.Sleep(startCheckDelay)
	}
	return nil
}

// needsReload reports an installed job that has no process. launchd pins the
// loaded job to the binary's cdhash, which every rebuild of the ad hoc signed
// binary changes, so spawning such a job as it stands can be refused.
func (a *launchdAgent) needsReload() bool {
	if a.output == nil || !a.Installed() {
		return false
	}
	out, err := a.output("print", a.target())
	return err != nil || !launchctlPrintHasPid(out)
}

// reload loads the job again from the plist on disk; RunAtLoad starts it. Not
// Install, which would rewrite the plist from the caller's PATH and executable.
func (a *launchdAgent) reload() error {
	_ = a.run("bootout", a.target()) // not loaded is fine
	return a.bootstrap()
}

// Status is `launchctl print` for the job: its state, last exit code and
// launch constraints, which is what shows a spawn that launchd refused.
func (a *launchdAgent) Status() string {
	if a.output == nil {
		return ""
	}
	out, err := a.output("print", a.target())
	if err != nil {
		return fmt.Sprintf("launchctl print %s: %v\n%s", a.target(), err, out)
	}
	return out
}

func (a *launchdAgent) Stop() error { return a.run("kill", "SIGTERM", a.target()) }
