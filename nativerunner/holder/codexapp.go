package holder

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// CodexAppLostFile marks a server exit before the holder stopped its TUI.
const CodexAppLostFile = "app-server-lost"

// CodexAppSocket is the private app-server address for this holder. It uses
// the same short-path rules as the holder socket.
func CodexAppSocket(dir string) string { return socketPath(dir, "app.sock") }

func codexRemoteArgs(tui []string, endpoint string) (remote, server []string, err error) {
	remote = []string{"--remote", endpoint}
	for i := 0; i < len(tui); i++ {
		arg := tui[i]
		switch arg {
		case "--no-daemon":
			continue
		case "-c", "--model":
			if i+1 == len(tui) {
				return nil, nil, fmt.Errorf("missing Codex argument for %s", arg)
			}
			i++
			value := tui[i]
			switch arg {
			case "-c":
				server = append(server, arg, value)
				// The remote TUI rejects roots and forwards any remaining
				// sandbox table to the server, replacing its workspace roots.
				key, _, _ := strings.Cut(value, "=")
				if key != "sandbox_workspace_write" && !strings.HasPrefix(key, "sandbox_workspace_write.") {
					remote = append(remote, arg, value)
				}
			case "--model":
				server = append(server, "-c", "model="+strconv.Quote(value))
				remote = append(remote, arg, value)
			}
		case "--approve-for-me", "--dangerously-bypass-hook-trust":
			server = append(server, arg)
			remote = append(remote, arg)
		default:
			return nil, nil, fmt.Errorf("unhandled Codex argument %s for App Server", arg)
		}
	}
	return remote, append(server, "app-server", "--listen", endpoint), nil
}

func startCodexAppServer(dir string, tui *exec.Cmd, log *os.File) (func(), <-chan struct{}, error) {
	sock := CodexAppSocket(dir)
	if err := prepareSocketDir(sock); err != nil {
		return nil, nil, err
	}
	remoteArgs, serverArgs, err := codexRemoteArgs(tui.Args[1:], "unix://"+sock)
	if err != nil {
		return nil, nil, err
	}
	server := exec.Command(tui.Path, serverArgs...)
	server.Env = tui.Env
	server.Dir = tui.Dir
	server.Stdout, server.Stderr = log, log
	server.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := server.Start(); err != nil {
		return nil, nil, fmt.Errorf("start Codex App Server: %w", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := server.Wait(); err != nil {
			_, _ = fmt.Fprintf(log, "Codex App Server exited: %v\n", err)
		}
	}()
	stop := sync.OnceFunc(func() {
		select {
		case <-done:
		default:
			_ = syscall.Kill(-server.Process.Pid, syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(time.Second):
				_ = syscall.Kill(-server.Process.Pid, syscall.SIGKILL)
				<-done
			}
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if err := waitCodexAppSocket(ctx, sock, done); err != nil {
		stop()
		return nil, nil, err
	}
	tui.Args = append(tui.Args[:1], remoteArgs...)
	return stop, done, nil
}

func waitCodexAppSocket(ctx context.Context, path string, done <-chan struct{}) error {
	retry := time.NewTicker(20 * time.Millisecond)
	defer retry.Stop()
	for {
		conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		select {
		case <-done:
			return errors.New("Codex App Server exited before listening")
		case <-ctx.Done():
			return fmt.Errorf("wait for Codex App Server socket: %w", err)
		case <-retry.C:
		}
	}
}
