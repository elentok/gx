package devbuild_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/cmd/serverapi/devbuild"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// fakeServer answers both Dev build routes with fixed bodies.
func fakeServer(t *testing.T, start ops.DevBuildStartResult, status ops.DevBuildStatus) string {
	t.Helper()
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/dev-build/start", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(start)
	})
	mux.HandleFunc("GET /v1/dev-build", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(status)
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return sock
}

// noServer is a socket path nothing listens on.
func noServer(t *testing.T) string {
	return filepath.Join(cmdtest.ShortTempDir(t), "none.sock")
}

func run(t *testing.T, sock string, args ...string) (string, error) {
	t.Helper()
	cmd := devbuild.NewCmd(cmdbase.Env{
		Env:       cmdtest.EnvFor(t),
		NewClient: func() (*apiclient.Client, error) { return apiclient.New(sock), nil },
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func decode(t *testing.T, out string) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(out), &body); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return body
}

func TestBuild_Started(t *testing.T) {
	sock := fakeServer(t, ops.DevBuildStartResult{}, ops.DevBuildStatus{})

	out, err := run(t, sock)
	if err != nil || !strings.Contains(out, "Dev build started") {
		t.Errorf("build = %q, %v", out, err)
	}

	out, err = run(t, sock, "--json")
	if err != nil {
		t.Fatalf("build --json: %v", err)
	}
	if body := decode(t, out); body["refused"] != false {
		t.Errorf("build --json = %s, want refused false", out)
	}
}

func TestBuild_Refusals(t *testing.T) {
	refusal := func(reason string) string {
		return fakeServer(t, ops.DevBuildStartResult{Refused: true, Reason: reason, Message: "why not"}, ops.DevBuildStatus{})
	}
	for _, tc := range []struct{ reason, sock, message string }{
		{ops.ReasonDevBuildNoCheckout, refusal(ops.ReasonDevBuildNoCheckout), "why not"},
		{ops.ReasonDevBuildRunning, refusal(ops.ReasonDevBuildRunning), "why not"},
		{ops.ReasonDevBuildTargetMismatch, refusal(ops.ReasonDevBuildTargetMismatch), "why not"},
		{wire.ReasonServerNotRunning, noServer(t), "gx server start"},
	} {
		out, err := run(t, tc.sock)
		if err == nil || !strings.HasPrefix(err.Error(), "refused ("+tc.reason+"): ") || !strings.Contains(err.Error(), tc.message) || out != "" {
			t.Errorf("%s: build = %q, %v", tc.reason, out, err)
		}

		out, err = run(t, tc.sock, "--json")
		if exit, ok := errors.AsType[*cmdbase.ExitError](err); !ok || exit.Code != 1 {
			t.Errorf("%s: build --json err = %v, want exit 1", tc.reason, err)
		}
		if body := decode(t, out); body["refused"] != true || body["reason"] != tc.reason {
			t.Errorf("%s: build --json = %s", tc.reason, out)
		}
	}
}

// cancelServer answers the cancel route with a fixed body.
func cancelServer(t *testing.T, res ops.DevBuildCancelResult) string {
	t.Helper()
	sock := filepath.Join(cmdtest.ShortTempDir(t), "c.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/dev-build/cancel", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(res)
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return sock
}

func TestCancel_Accepted(t *testing.T) {
	sock := cancelServer(t, ops.DevBuildCancelResult{})

	out, err := run(t, sock, "cancel")
	if err != nil || !strings.Contains(out, "Cancelling the Dev build") {
		t.Errorf("cancel = %q, %v", out, err)
	}

	out, err = run(t, sock, "cancel", "--json")
	if err != nil {
		t.Fatalf("cancel --json: %v", err)
	}
	if body := decode(t, out); body["refused"] != false {
		t.Errorf("cancel --json = %s, want refused false", out)
	}
}

func TestCancel_Refusals(t *testing.T) {
	for _, tc := range []struct{ reason, sock, message string }{
		{ops.ReasonDevBuildNone, cancelServer(t, ops.DevBuildCancelResult{Refused: true, Reason: ops.ReasonDevBuildNone, Message: "why not"}), "why not"},
		{wire.ReasonServerNotRunning, noServer(t), "gx server start"},
	} {
		out, err := run(t, tc.sock, "cancel")
		if err == nil || !strings.HasPrefix(err.Error(), "refused ("+tc.reason+"): ") || !strings.Contains(err.Error(), tc.message) || out != "" {
			t.Errorf("%s: cancel = %q, %v", tc.reason, out, err)
		}

		out, err = run(t, tc.sock, "cancel", "--json")
		if exit, ok := errors.AsType[*cmdbase.ExitError](err); !ok || exit.Code != 1 {
			t.Errorf("%s: cancel --json err = %v, want exit 1", tc.reason, err)
		}
		if body := decode(t, out); body["refused"] != true || body["reason"] != tc.reason {
			t.Errorf("%s: cancel --json = %s", tc.reason, out)
		}
	}
}

func TestStatus_EveryState(t *testing.T) {
	ms := func(n int64) *int64 { return &n }
	code := func(n int) *int { return &n }
	for _, tc := range []struct {
		name   string
		status ops.DevBuildStatus
		want   string
	}{
		{"idle", ops.DevBuildStatus{State: ops.DevBuildStateIdle, Checkout: "/co"},
			"idle: /co\n"},
		{"idle without a checkout", ops.DevBuildStatus{State: ops.DevBuildStateIdle},
			"idle: no Dev checkout\n"},
		{"running", ops.DevBuildStatus{State: ops.DevBuildStateRunning, BuildID: "b", Checkout: "/co", DurationMs: ms(12_000)},
			"running: /co, 12s elapsed\n"},
		{"done", ops.DevBuildStatus{State: ops.DevBuildStateDone, BuildID: "b", Checkout: "/co", DurationMs: ms(62_000), EndedAgoMs: ms(0), ExitCode: code(0)},
			"done: /co, took 1m2s\n"},
		{"failed with an exit code", ops.DevBuildStatus{State: ops.DevBuildStateFailed, BuildID: "b", Checkout: "/co", DurationMs: ms(3_000), EndedAgoMs: ms(5), ExitCode: code(2)},
			"failed: /co, took 3s, exit code 2\n"},
		{"failed with a reason", ops.DevBuildStatus{State: ops.DevBuildStateFailed, BuildID: "b", Checkout: "/co", DurationMs: ms(0), EndedAgoMs: ms(5), Reason: "make not found"},
			"failed: /co, took 0s, make not found\n"},
	} {
		sock := fakeServer(t, ops.DevBuildStartResult{}, tc.status)

		out, err := run(t, sock, "status")
		if err != nil || out != tc.want {
			t.Errorf("%s: status = %q, %v; want %q", tc.name, out, err, tc.want)
		}

		out, err = run(t, sock, "status", "--json")
		if err != nil {
			t.Fatalf("%s: status --json: %v", tc.name, err)
		}
		body := decode(t, out)
		_, hasExit := body["exit_code"]
		if body["state"] != string(tc.status.State) || hasExit != (tc.status.ExitCode != nil) {
			t.Errorf("%s: status --json = %s", tc.name, out)
		}
	}
}

func TestStatus_OutputAndLogPath(t *testing.T) {
	ms := int64(2_000)
	code := 0
	for _, tc := range []struct {
		status ops.DevBuildStatus
		want   string
	}{
		{ops.DevBuildStatus{State: ops.DevBuildStateRunning, Checkout: "/co", DurationMs: &ms, LogPath: "/logs/b.log", Output: []string{"one", "two"}},
			"running: /co, 2s elapsed\nlog: /logs/b.log\none\ntwo\n"},
		{ops.DevBuildStatus{State: ops.DevBuildStateDone, Checkout: "/co", DurationMs: &ms, ExitCode: &code, LogPath: "/logs/b.log", Output: []string{"ok"}},
			"done: /co, took 2s\nlog: /logs/b.log\nok\n"},
	} {
		sock := fakeServer(t, ops.DevBuildStartResult{}, tc.status)

		out, err := run(t, sock, "status")
		if err != nil || out != tc.want {
			t.Errorf("status = %q, %v; want %q", out, err, tc.want)
		}

		out, err = run(t, sock, "status", "--json")
		if err != nil {
			t.Fatalf("status --json: %v", err)
		}
		body := decode(t, out)
		if lines, _ := body["output"].([]any); len(lines) != len(tc.status.Output) || body["log_path"] != "/logs/b.log" {
			t.Errorf("status --json = %s, want output and log_path", out)
		}
	}
}

func TestStatus_BuildOff(t *testing.T) {
	sock := fakeServer(t, ops.DevBuildStartResult{}, ops.DevBuildStatus{
		State: ops.DevBuildStateIdle, Checkout: "/co", InstallTarget: "/a/gx", RestartBinary: "/b/gx",
		OffCode: ops.ReasonDevBuildTargetMismatch, OffReason: "Build is off. Why.",
	})

	out, err := run(t, sock, "status")
	if want := "idle: /co\nBuild is off. Why.\n"; err != nil || out != want {
		t.Errorf("status = %q, %v; want %q", out, err, want)
	}

	out, err = run(t, sock, "status", "--json")
	if err != nil {
		t.Fatalf("status --json: %v", err)
	}
	body := decode(t, out)
	for key, want := range map[string]string{
		"install_target": "/a/gx", "restart_binary": "/b/gx",
		"off_code": ops.ReasonDevBuildTargetMismatch, "off_reason": "Build is off. Why.",
	} {
		if body[key] != want {
			t.Errorf("status --json %s = %v, want %q", key, body[key], want)
		}
	}
}

func TestStatus_NoServer(t *testing.T) {
	sock := noServer(t)
	for _, args := range [][]string{{"status"}, {"status", "--json"}} {
		out, err := run(t, sock, args...)
		if err == nil || !strings.Contains(err.Error(), "server read failed") || out != "" {
			t.Errorf("%v = %q, %v; want a read error", args, out, err)
		}
	}
}
