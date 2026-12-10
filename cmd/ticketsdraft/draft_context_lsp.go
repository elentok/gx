package ticketsdraft

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// The TypeScript server loaded a 1,000-file project in under a second on
	// gx, and pyrefly a 227-file one in 0.2s, so these are loose: a hung server
	// costs at most contextLSPTotal.
	contextLSPFirst = 20 * time.Second
	contextLSPTotal = 40 * time.Second
)

// tscPlatform is the suffix of the native TypeScript package for this machine
// (typescript-darwin-arm64, typescript-linux-x64, typescript-win32-x64), or "".
func tscPlatform() string {
	goos := map[string]string{"darwin": "darwin", "linux": "linux", "windows": "win32"}[runtime.GOOS]
	arch := map[string]string{"arm64": "arm64", "amd64": "x64"}[runtime.GOARCH]
	if goos == "" || arch == "" {
		return ""
	}
	return goos + "-" + arch
}

// findTsc looks for the native TypeScript binary (TypeScript 7 and later) in
// node_modules, from the directory of file up to root. It returns the binary
// and the directory whose node_modules holds it, or "". It covers pnpm
// (node_modules/.pnpm/@typescript+typescript-<platform>@<v>/...) and a hoisted
// npm or yarn install (node_modules/@typescript/typescript-<platform>). It runs
// no node and no package manager.
func findTsc(root, file string) (bin, projectDir string) {
	plat := tscPlatform()
	if plat == "" {
		return "", ""
	}
	exe := "tsc"
	if runtime.GOOS == "windows" {
		exe = "tsc.exe"
	}
	dir := filepath.Dir(filepath.Join(root, file))
	for {
		nm := filepath.Join(dir, "node_modules")
		patterns := []string{
			filepath.Join(nm, ".pnpm", "@typescript+typescript-"+plat+"@*", "node_modules", "@typescript", "typescript-"+plat, "lib", exe),
			filepath.Join(nm, "@typescript", "typescript-"+plat, "lib", exe),
		}
		for _, pat := range patterns {
			matches, _ := filepath.Glob(pat)
			// Glob sorts, so the last match is the highest version.
			for i := len(matches) - 1; i >= 0; i-- {
				if st, err := os.Stat(matches[i]); err == nil && !st.IsDir() {
					return matches[i], dir
				}
			}
		}
		parent := filepath.Dir(dir)
		if dir == root || parent == dir {
			return "", ""
		}
		dir = parent
	}
}

// lspClient is one language server process spoken to over stdio.
type lspClient struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	msgs   chan lspMessage
	done   chan struct{}
	nextID int
	opened map[string]bool
	root   string
	once   sync.Once
}

// lspMessage is one JSON-RPC message from the server.
type lspMessage struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// startLSP starts `bin args...` in dir and does the handshake.
func startLSP(ctx context.Context, bin string, args []string, dir string, env []string) (*lspClient, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append([]string{}, env...)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &lspClient{cmd: cmd, in: in, msgs: make(chan lspMessage), done: make(chan struct{}), opened: map[string]bool{}, root: dir}
	go c.read(bufio.NewReader(out))
	_, err = c.request(ctx, "initialize", map[string]any{
		"processId": nil, "rootUri": fileURI(dir), "capabilities": map[string]any{},
	})
	if err != nil {
		c.Close()
		return nil, err
	}
	if err := c.send(map[string]any{"jsonrpc": "2.0", "method": "initialized", "params": map[string]any{}}); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// read pumps the server's messages until its output closes. A send waits for
// the reader of msgs or for Close.
func (c *lspClient) read(r *bufio.Reader) {
	defer close(c.msgs)
	for {
		n := -1
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				break
			}
			if v, ok := strings.CutPrefix(strings.ToLower(line), "content-length:"); ok {
				n, _ = strconv.Atoi(strings.TrimSpace(v))
			}
		}
		if n < 0 {
			return
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			return
		}
		var m lspMessage
		if json.Unmarshal(body, &m) != nil {
			continue
		}
		select {
		case c.msgs <- m:
		case <-c.done:
			return
		}
	}
}

func (c *lspClient) send(msg any) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = c.in.Write(append([]byte(fmt.Sprintf("Content-Length: %d\r\n\r\n", len(body))), body...))
	return err
}

// request sends one request and waits for its answer until ctx ends. A request
// the server makes meanwhile is answered with null; notifications are dropped.
func (c *lspClient) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.nextID++
	id := c.nextID
	if err := c.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return nil, err
	}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case m, ok := <-c.msgs:
			if !ok {
				return nil, errors.New("the server closed its output")
			}
			switch {
			case m.Method != "" && len(m.ID) > 0:
				_ = c.send(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": nil})
			case m.Method == "" && bytes.Equal(bytes.TrimSpace(m.ID), []byte(strconv.Itoa(id))):
				if m.Error != nil {
					return nil, errors.New(m.Error.Message)
				}
				return m.Result, nil
			}
		}
	}
}

// Close kills the server. It is safe to call twice.
func (c *lspClient) Close() {
	c.once.Do(func() {
		close(c.done)
		_ = c.in.Close()
		_ = c.cmd.Process.Kill()
		_ = c.cmd.Wait()
	})
}

func fileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}

// lspLocation is a location the server returns.
type lspLocation struct {
	URI   string `json:"uri"`
	Range struct {
		Start struct {
			Line int `json:"line"`
		} `json:"start"`
	} `json:"range"`
}

// references opens file (a path relative to the server's root) as language
// lang and asks for the references of the symbol at the 1-based line and
// column, without its declaration. It returns absolute-path:line text, each
// line once.
func (c *lspClient) references(ctx context.Context, file, lang, text string, line, col int) ([]string, error) {
	uri := fileURI(filepath.Join(c.root, file))
	if !c.opened[uri] {
		c.opened[uri] = true
		err := c.send(map[string]any{"jsonrpc": "2.0", "method": "textDocument/didOpen", "params": map[string]any{
			"textDocument": map[string]any{"uri": uri, "languageId": lang, "version": 1, "text": text},
		}})
		if err != nil {
			return nil, err
		}
	}
	raw, err := c.request(ctx, "textDocument/references", map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": line - 1, "character": col - 1},
		"context":      map[string]any{"includeDeclaration": false},
	})
	if err != nil {
		return nil, err
	}
	var locs []lspLocation
	if err := json.Unmarshal(raw, &locs); err != nil {
		return nil, err
	}
	var out []string
	for _, l := range locs {
		u, err := url.Parse(l.URI)
		if err != nil {
			continue
		}
		// pyrefly answers once per use, so a line with two uses comes twice.
		if ref := fmt.Sprintf("%s:%d", filepath.FromSlash(u.Path), l.Range.Start.Line+1); !slices.Contains(out, ref) {
			out = append(out, ref)
		}
	}
	return out, nil
}

// lspLang is what the servers of one language need.
type lspLang struct {
	// tool is the call log's tool name; server names it in notes.
	tool, server string
	// name is the language in notes: "used rg for N <name> symbol(s)".
	name string
	args []string
	// globs narrow the rg check command to the language's files.
	globs  []string
	isFile func(file string) bool
	// find is the binary and the project directory the server runs in for
	// file, or why there is none.
	find       func(root, file string) (bin, dir, missing string)
	languageID func(file string) string
}

var tsLang = lspLang{
	tool: "tsc-lsp", server: "tsc language server", name: "TypeScript",
	args: []string{"--lsp", "--stdio"}, globs: []string{"*.ts", "*.tsx"}, isFile: isTS,
	find: func(root, file string) (string, string, string) {
		if bin, dir := findTsc(root, file); bin != "" {
			return bin, dir, ""
		}
		return "", "", "no native TypeScript binary under node_modules (TypeScript 7)"
	},
	languageID: func(file string) string {
		if strings.HasSuffix(file, ".tsx") {
			return "typescriptreact"
		}
		return "typescript"
	},
}

// lspServers are the servers of one language in one run, one per project
// directory, started on first use and killed by Close.
type lspServers struct {
	lang                lspLang
	env                 []string
	root, commit        string
	finder              *callerFinder
	clients             map[string]*lspClient
	failure             string
	fallbacks           int
	deadline, firstDead time.Time
	firstDone           bool
	first, total        time.Duration
	disabled            bool
	// empties counts the symbols the server answered with no references.
	empties int
}

func newTSServers(finder *callerFinder, noLSP bool) *lspServers {
	return newLSPServers(tsLang, finder, noLSP)
}

func newLSPServers(lang lspLang, finder *callerFinder, noLSP bool) *lspServers {
	return &lspServers{
		lang: lang, env: finder.env, root: finder.root, commit: finder.commit, finder: finder, clients: map[string]*lspClient{},
		first: contextLSPFirst, total: contextLSPTotal, disabled: noLSP,
	}
}

// Close kills every server.
func (s *lspServers) Close() {
	for _, c := range s.clients {
		c.Close()
	}
}

// note is the one-line notice that the server was missing or failed and rg
// stood in, or "".
func (s *lspServers) note() string {
	var notes []string
	if s.failure != "" {
		notes = append(notes, fmt.Sprintf("%s; used rg for %d %s symbol(s)", s.failure, s.fallbacks-s.empties, s.lang.name))
	}
	if s.empties > 0 {
		notes = append(notes, fmt.Sprintf("%s returned no references; used rg for %d %s symbol(s)", s.lang.server, s.empties, s.lang.name))
	}
	return strings.Join(notes, "; ")
}

// usages is the verified usage list of the symbol declared at line and col of
// file, and whether the server answered. It records why when it did not.
func (s *lspServers) usages(file string, text []byte, line, col int) (string, bool) {
	if s.disabled {
		return "", false
	}
	bin, dir, missing := s.lang.find(s.root, file)
	if missing != "" {
		s.fail(missing, false)
		return "", false
	}
	if s.deadline.IsZero() {
		s.deadline = time.Now().Add(s.total)
		s.firstDead = time.Now().Add(min(s.first, s.total))
	}
	deadline := s.deadline
	if !s.firstDone {
		deadline = s.firstDead
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	defer func() { s.firstDone = true }()

	tool := s.lang.tool
	client := s.clients[dir]
	if client == nil {
		start := time.Now()
		c, err := startLSP(ctx, bin, s.lang.args, dir, s.env)
		s.finder.logLSPCall(tool, "initialize", dir, start, err)
		if err != nil {
			s.fail(s.lang.server+" failed ("+lspReason(err)+")", true)
			return "", false
		}
		client = c
		s.clients[dir] = c
	}
	pos := fmt.Sprintf("%s:%d:%d", file, line, col)
	start := time.Now()
	inProject, relErr := filepath.Rel(dir, filepath.Join(s.root, file))
	if relErr != nil {
		inProject = file
	}
	refs, err := client.references(ctx, inProject, s.lang.languageID(file), string(text), line, col)
	logged := err
	if err == nil && len(refs) == 0 {
		logged = errEmptyResult
	}
	s.finder.logLSPCall(tool, "textDocument/references", pos, start, logged)
	if err != nil {
		s.fail(s.lang.server+" failed ("+lspReason(err)+")", true)
		return "", false
	}
	if len(refs) == 0 {
		// A project that failed to load, or tsconfig project references the
		// server did not follow, answers like this; so does an unused symbol.
		s.empties++
		return "", false
	}
	for i, r := range refs {
		if rel, err := filepath.Rel(s.root, r); err == nil && !strings.HasPrefix(rel, "..") {
			// The path is lexical, so its :line suffix stays.
			refs[i] = rel
		}
	}
	return fmt.Sprintf("verified at %s: %s", s.commit, s.finder.summarize(refs)), true
}

// fail turns the servers off for the rest of the run and remembers why.
func (s *lspServers) fail(reason string, kill bool) {
	if s.failure == "" {
		s.failure = reason
	}
	s.disabled = true
	if kill {
		s.Close()
	}
}

func lspReason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out"
	}
	return err.Error()
}
