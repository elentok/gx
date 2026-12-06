// Package readfake holds scripted stand-ins for the `claude` and `codex`
// programs a limits reading runs, for fixtures with a real gx server. Put the
// built cmd/claude and cmd/codex binaries first on its PATH, point ControlEnv
// at a JSON control file and LaunchLogEnv at a log file. The programs only read
// the control file, so a fixture changes the next reading by rewriting it.
//
// Anything but a reading exits non-zero at once and is not logged: the server
// also runs both programs to list models and commands.
//
// The programs trap no signal, so the caller's stop ends them wherever they are.
package readfake

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"time"
)

const (
	// ControlEnv names the environment variable holding the control file path.
	ControlEnv = "READFAKE_CONTROL"
	// LaunchLogEnv names the environment variable holding the launch log path.
	LaunchLogEnv = "READFAKE_LAUNCH_LOG"
)

// The values of Provider.Mode. An empty mode is ModeOK.
const (
	ModeOK          = "ok"
	ModeLoggedOut   = "logged-out"
	ModeFetchFailed = "fetch-failed"
	ModeHold        = "hold" // block until the mode changes
	ModeHang        = "hang" // never answer, whatever the file says later
	// ModeGateway prints no usage_report, as claude on a gateway does: the
	// reading is the Provider's Text, in the result line.
	ModeGateway = "gateway"
)

// Provider says what one program's next reading does.
type Provider struct {
	Mode string `json:"mode,omitempty"`
	// FiveHour and Weekly are the used percent ModeOK reports. A nil window is
	// not carried.
	FiveHour *float64 `json:"five_hour,omitempty"`
	Weekly   *float64 `json:"weekly,omitempty"`
	// Text is the result text ModeGateway prints.
	Text string `json:"text,omitempty"`
}

// Control is the control file's content. An absent file means both readings
// succeed with no window.
type Control struct {
	Claude Provider `json:"claude"`
	Codex  Provider `json:"codex"`
}

// Launch is one line of the launch log.
type Launch struct {
	Provider string `json:"provider"`
	PID      int    `json:"pid"`
}

// WriteControl replaces the control file's content in one rename, so a polling
// fake never reads it half written.
func WriteControl(path string, c Control) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

const (
	pollInterval = 20 * time.Millisecond

	fiveHours = 5 * time.Hour
	week      = 7 * 24 * time.Hour

	codexLoggedOut   = -32600
	codexFetchFailed = -32603
)

// RunClaude behaves as claude with this process's arguments and returns the
// exit code.
func RunClaude() int {
	if args := os.Args[1:]; len(args) < 2 || !slices.Equal(args[:2], []string{"-p", "/usage"}) {
		return fail("claude", fmt.Errorf("unsupported arguments %q", args))
	}
	p, err := nextReading("claude", func(c Control) Provider { return c.Claude })
	if err != nil {
		return fail("claude", err)
	}
	msg := map[string]any{"type": "assistant"}
	enc := json.NewEncoder(os.Stdout)
	switch p.Mode {
	case ModeGateway:
		result := map[string]any{"type": "result", "subtype": "success", "result": p.Text}
		if err := errors.Join(enc.Encode(msg), enc.Encode(result)); err != nil {
			return fail("claude", err)
		}
		return 0
	case ModeLoggedOut:
	case ModeFetchFailed:
		msg["usage_report"] = map[string]any{"rate_limits": nil}
	default:
		msg["usage_report"] = map[string]any{"rate_limits": map[string]any{"limits": claudeLimits(p)}}
	}
	if err := enc.Encode(msg); err != nil {
		return fail("claude", err)
	}
	return 0
}

func claudeLimits(p Provider) []any {
	limits := []any{} // not nil: claude's `null` is a failed reading
	add := func(kind string, percent *float64, length time.Duration) {
		if percent != nil {
			limits = append(limits, map[string]any{"kind": kind, "percent": *percent,
				"resets_at": time.Now().Add(length).UTC().Format(time.RFC3339)})
		}
	}
	add("session", p.FiveHour, fiveHours)
	add("weekly_all", p.Weekly, week)
	return limits
}

// RunCodex behaves as `codex app-server` answering a rate limit read, and
// returns the exit code. Like the real server it stays up until stdin closes.
func RunCodex() int {
	if err := serveCodex(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		return fail("codex", err)
	}
	return 0
}

func serveCodex(args []string, stdin io.Reader, stdout io.Writer) error {
	if !slices.Equal(args, []string{"app-server"}) {
		return fmt.Errorf("unsupported arguments %q", args)
	}
	enc := json.NewEncoder(stdout)
	sc := bufio.NewScanner(stdin)
	for sc.Scan() {
		var req struct {
			ID     *int   `json:"id"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			return fmt.Errorf("request %q: %w", sc.Text(), err)
		}
		if req.ID == nil {
			continue // a notification
		}
		reply := map[string]any{"id": *req.ID}
		switch req.Method {
		case "initialize":
			reply["result"] = map[string]any{}
		case "account/rateLimits/read":
			p, err := nextReading("codex", func(c Control) Provider { return c.Codex })
			if err != nil {
				return err
			}
			addCodexRateLimits(reply, p)
		default:
			return fmt.Errorf("unsupported method %q", req.Method)
		}
		if err := enc.Encode(reply); err != nil {
			return err
		}
	}
	return sc.Err()
}

func addCodexRateLimits(reply map[string]any, p Provider) {
	fail := func(code int, message string) {
		reply["error"] = map[string]any{"code": code, "message": message}
	}
	switch p.Mode {
	case ModeLoggedOut:
		fail(codexLoggedOut, "scripted logged out")
	case ModeFetchFailed:
		fail(codexFetchFailed, "scripted fetch failure")
	default:
		limits := map[string]any{}
		add := func(name string, percent *float64, length time.Duration) {
			if percent != nil {
				limits[name] = map[string]any{"usedPercent": *percent,
					"windowDurationMins": int(length.Minutes()), "resetsAt": time.Now().Add(length).Unix()}
			}
		}
		add("primary", p.FiveHour, fiveHours)
		add("secondary", p.Weekly, week)
		reply["result"] = map[string]any{"rateLimits": limits}
	}
}

// nextReading logs the launch, then returns the setting to answer under: it
// waits out ModeHold, and never returns once it sees ModeHang.
func nextReading(provider string, pick func(Control) Provider) (Provider, error) {
	if err := logLaunch(os.Getenv(LaunchLogEnv), provider); err != nil {
		return Provider{}, err
	}
	for {
		c, err := readControl(os.Getenv(ControlEnv))
		if err != nil {
			return Provider{}, err
		}
		p := pick(c)
		switch p.Mode {
		case "", ModeOK, ModeLoggedOut, ModeFetchFailed, ModeGateway:
			return p, nil
		case ModeHold:
			<-time.After(pollInterval)
		case ModeHang:
			// A pending timer, unlike a bare `select {}`, is not a deadlock
			// to the Go runtime.
			for {
				<-time.After(time.Hour)
			}
		default:
			return Provider{}, fmt.Errorf("unknown mode %q", p.Mode)
		}
	}
}

func readControl(path string) (Control, error) {
	var c Control
	if path == "" {
		return c, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(data, &c)
}

// logLaunch appends in one write, so two programs never mix their lines.
func logLaunch(path, provider string) error {
	if path == "" {
		return nil
	}
	line, err := json.Marshal(Launch{Provider: provider, PID: os.Getpid()})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return errors.Join(err, f.Close())
}

func fail(program string, err error) int {
	fmt.Fprintf(os.Stderr, "readfake %s: %v\n", program, err)
	return 2
}
