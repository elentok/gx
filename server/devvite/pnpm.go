package devvite

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strconv"
	"time"

	"github.com/elentok/gx/server/procgroup"
)

// pnpmLauncher is the production Launcher: it runs pnpm with the caller's env.
type pnpmLauncher struct {
	env    []string
	client *http.Client
	// outputDelay bounds how long a child left by an exited pnpm can hold the
	// output pipe, which would otherwise hide the exit.
	outputDelay time.Duration
}

// NewPnpmLauncher returns the Launcher that runs `pnpm install` and
// `pnpm exec vite`, giving each child env as its environment.
func NewPnpmLauncher(env []string) Launcher {
	return &pnpmLauncher{env: env, client: &http.Client{Timeout: 2 * time.Second}, outputDelay: time.Second}
}

func (p *pnpmLauncher) FreePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func (p *pnpmLauncher) command(dir string, out io.Writer, args ...string) *exec.Cmd {
	cmd := exec.Command("pnpm", args...)
	cmd.Dir = dir
	cmd.Env = p.env
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = p.outputDelay
	procgroup.Configure(cmd)
	return cmd
}

func (p *pnpmLauncher) Install(ctx context.Context, webuiDir string, out io.Writer) error {
	cmd := p.command(webuiDir, out, "install", "--frozen-lockfile")
	if err := cmd.Start(); err != nil {
		return mapStartErr(err)
	}
	proc := newExecProcess(cmd)
	select {
	case err := <-proc.done:
		proc.Stop()
		return err
	case <-ctx.Done():
		proc.Stop()
		<-proc.done
		return ctx.Err()
	}
}

func (p *pnpmLauncher) Start(_ context.Context, webuiDir string, port int, out io.Writer) (Process, error) {
	cmd := p.command(webuiDir, out, "exec", "vite", "--host", "127.0.0.1", "--port", strconv.Itoa(port), "--strictPort")
	if err := cmd.Start(); err != nil {
		return nil, mapStartErr(err)
	}
	return newExecProcess(cmd), nil
}

func (p *pnpmLauncher) Probe(ctx context.Context, port int) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
	if err != nil {
		return err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func mapStartErr(err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return ErrPnpmNotFound
	}
	return err
}

// execProcess adapts a command started in its own process group; the done
// channel holds Wait's result once, so Wait may be called by one reader.
type execProcess struct {
	done  chan error
	pgid  int
	grace time.Duration
}

func newExecProcess(cmd *exec.Cmd) *execProcess {
	e := &execProcess{
		done:  make(chan error, 1),
		pgid:  cmd.Process.Pid,
		grace: 5 * time.Second,
	}
	go func() {
		err := cmd.Wait()
		// ErrWaitDelay means the command succeeded and a child of it held the pipes.
		if errors.Is(err, exec.ErrWaitDelay) {
			err = nil
		}
		e.done <- err
	}()
	return e
}

func (e *execProcess) Wait() error { return <-e.done }

func (e *execProcess) Stop() { procgroup.Stop(e.pgid, e.grace) }
