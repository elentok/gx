package ticketsdraft

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/lspcalls"
)

// The fake language server is this test binary, started through a tsc or
// pyrefly script that sets fakeLSPEnv. No real tsc, node, pyrefly or gopls runs.
const fakeLSPEnv = "TICKETSDRAFT_FAKE_LSP"

func init() {
	if os.Getenv(fakeLSPEnv) != "" {
		runFakeLSP()
		os.Exit(0)
	}
}

// runFakeLSP speaks LSP on stdio. FAKE_LSP_LOG gets one line per event,
// FAKE_LSP_REFS is a comma list of answers, as paths below the root and a line, FAKE_LSP_MODE is "ok",
// "hang" (never answers a references request), "crash" (exits at it) or "boom"
// (fails at start, with a message on stderr).
func runFakeLSP() {
	logf, _ := os.OpenFile(os.Getenv("FAKE_LSP_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	record := func(format string, a ...any) { fmt.Fprintf(logf, format+"\n", a...) }
	record("pid %d", os.Getpid())
	record("args %s", strings.Join(os.Args[1:], " "))
	if os.Getenv("FAKE_LSP_MODE") == "boom" {
		fmt.Fprintln(os.Stderr, "boom: no packages")
		os.Exit(1)
	}
	in := bufio.NewReader(os.Stdin)
	write := func(v any) {
		b, _ := json.Marshal(v)
		fmt.Fprintf(os.Stdout, "Content-Length: %d\r\n\r\n%s", len(b), b)
	}
	root := ""
	for {
		n := 0
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			if line = strings.TrimSpace(line); line == "" {
				break
			}
			if v, ok := strings.CutPrefix(line, "Content-Length: "); ok {
				n, _ = strconv.Atoi(v)
			}
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(in, body); err != nil {
			return
		}
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
		}
		_ = json.Unmarshal(body, &m)
		switch {
		case m.Method == "initialize":
			var p struct {
				RootURI string `json:"rootUri"`
			}
			_ = json.Unmarshal(m.Params, &p)
			root = strings.TrimPrefix(p.RootURI, "file://")
			record("initialize")
			write(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": map[string]any{"capabilities": map[string]any{}}})
			write(map[string]any{"jsonrpc": "2.0", "id": "srv1", "method": "client/registerCapability", "params": map[string]any{}})
		case m.Method == "":
			if string(m.ID) == `"srv1"` {
				record("server request answered with %s", m.Result)
			}
		case m.Method == "textDocument/didOpen":
			var p struct {
				TextDocument struct {
					URI        string `json:"uri"`
					LanguageID string `json:"languageId"`
				} `json:"textDocument"`
			}
			_ = json.Unmarshal(m.Params, &p)
			_, statErr := os.Stat(strings.TrimPrefix(p.TextDocument.URI, "file://"))
			record("didOpen %s exists=%v", p.TextDocument.LanguageID, statErr == nil)
		case m.Method == "textDocument/references":
			var p struct {
				TextDocument struct{ URI string } `json:"textDocument"`
				Position     struct{ Line, Character int }
				Context      struct{ IncludeDeclaration bool }
			}
			_ = json.Unmarshal(m.Params, &p)
			record("references %s %d:%d includeDeclaration=%v", strings.TrimPrefix(p.TextDocument.URI, "file://"+root+"/"), p.Position.Line, p.Position.Character, p.Context.IncludeDeclaration)
			switch os.Getenv("FAKE_LSP_MODE") {
			case "hang":
				select {}
			case "crash":
				return
			}
			var locs []map[string]any
			for _, r := range strings.Split(os.Getenv("FAKE_LSP_REFS"), ",") {
				if r == "" {
					continue
				}
				file, line, _ := strings.Cut(r, ":")
				l, _ := strconv.Atoi(line)
				locs = append(locs, map[string]any{
					"uri":   "file://" + filepath.Join(root, file),
					"range": map[string]any{"start": map[string]any{"line": l - 1, "character": 0}},
				})
			}
			write(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": locs})
		case m.Method == "shutdown":
			record("shutdown")
			write(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": nil})
		default:
			write(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": nil})
		}
	}
}

// fakeTsc writes the tsc script of the fake server into libDir and returns
// the server's event log.
func fakeTsc(t *testing.T, libDir, mode, refs string) string {
	t.Helper()
	return fakeServer(t, filepath.Join(libDir, "tsc"), mode, refs)
}

// fakeServer writes a script at path that starts the fake server, and returns
// the server's event log. It refuses a path outside the temp directory and a
// file that exists, so it never overwrites a real binary.
func fakeServer(t *testing.T, path, mode, refs string) string {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(path, os.TempDir()) && !strings.HasPrefix(path, tmp) {
		t.Fatalf("fake server at %s: not under the temp directory", path)
	}
	if _, err := os.Lstat(path); err == nil {
		t.Fatalf("fake server at %s: the file exists", path)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "lsp.log")
	script := fmt.Sprintf("#!/bin/sh\n%s=1 FAKE_LSP_LOG=%q FAKE_LSP_MODE=%q FAKE_LSP_REFS=%q exec %q \"$@\"\n", fakeLSPEnv, log, mode, refs, exe)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return log
}

func hoistedLib(root, plat string) string {
	return filepath.Join(root, "webui", "node_modules", "@typescript", "typescript-"+plat, "lib")
}

func tscOrSkip(t *testing.T) string {
	t.Helper()
	plat := tscPlatform()
	if plat == "" {
		t.Skip("no native TypeScript package for this platform")
	}
	return plat
}

func TestFindTsc(t *testing.T) {
	plat := tscOrSkip(t)
	root := t.TempDir()
	file := "webui/src/deep/X.tsx"
	if bin, _ := findTsc(root, file); bin != "" {
		t.Errorf("found %s with no node_modules", bin)
	}
	// A binary for another platform is ignored.
	fakeTsc(t, hoistedLib(root, "plan9-mips"), "ok", "")
	if bin, _ := findTsc(root, file); bin != "" {
		t.Errorf("found %s of another platform", bin)
	}
	// pnpm layout, two versions: the highest wins, and the walk goes up from the file.
	for _, v := range []string{"7.0.2", "7.1.0"} {
		pnpm := filepath.Join(root, "webui", "node_modules", ".pnpm", "@typescript+typescript-"+plat+"@"+v, "node_modules", "@typescript", "typescript-"+plat, "lib")
		fakeTsc(t, pnpm, "ok", "")
	}
	bin, dir := findTsc(root, file)
	if !strings.Contains(bin, "typescript-"+plat+"@7.1.0") || dir != filepath.Join(root, "webui") {
		t.Errorf("pnpm: bin %s, dir %s", bin, dir)
	}
	// A hoisted install of an outer node_modules is found from a package with none.
	outer := t.TempDir()
	fakeTsc(t, filepath.Join(outer, "node_modules", "@typescript", "typescript-"+plat, "lib"), "ok", "")
	bin, dir = findTsc(outer, "pkg/src/a.ts")
	if !strings.HasSuffix(bin, filepath.Join("typescript-"+plat, "lib", "tsc")) || dir != outer {
		t.Errorf("hoisted: bin %s, dir %s", bin, dir)
	}
}

// waitGone fails the test when pid still runs. The client's Close kills the
// server and waits for it before the command returns, so no polling is needed.
func waitGone(t *testing.T, pid int) {
	t.Helper()
	if syscall.Kill(pid, 0) == nil {
		t.Errorf("server %d still runs after the run", pid)
	}
}

func serverPID(t *testing.T, log string) int {
	t.Helper()
	first, _, _ := strings.Cut(readFile(t, log), "\n")
	pid, err := strconv.Atoi(strings.TrimPrefix(first, "pid "))
	if err != nil {
		t.Fatalf("server log %q", readFile(t, log))
	}
	return pid
}

func TestTicketsDraftContext_TypeScriptUsagesFromTheLanguageServer(t *testing.T) {
	plat := tscOrSkip(t)
	d, manifest := tsContextFixture(t)
	cwd, _ := d.Getwd()
	log := fakeTsc(t, hoistedLib(cwd, plat), "ok", "src/List.tsx:2")
	onlyTools(t, false, "rg", "git")
	env := cmdtest.EnvFor(t)
	d.Env.Env = env
	out, err := runContext(t, d, manifest, "alpha:\n  webui/src/Row.tsx:Row\n  webui/src/Row.tsx:formatId\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if n := strings.Count(out, "usages: verified at "); n != 2 || !strings.Contains(out, "webui/src/List.tsx:2") || strings.Contains(out, "rg result") {
		t.Errorf("usages:\n%s", out)
	}
	if strings.Contains(out, "note:") {
		t.Errorf("a working server leaves no note:\n%s", out)
	}
	events := readFile(t, log)
	for _, want := range []string{
		"initialize\n",
		"server request answered with null\n",
		"didOpen typescriptreact exists=true\n",
		"references src/Row.tsx 7:16 includeDeclaration=false\n",  // Row: line 8, column 17
		"references src/Row.tsx 11:13 includeDeclaration=false\n", // formatId: line 12, column 14
	} {
		if !strings.Contains(events, want) {
			t.Errorf("server events lack %q:\n%s", want, events)
		}
	}
	if n := strings.Count(events, "initialize\n"); n != 1 || strings.Count(events, "didOpen") != 1 {
		t.Errorf("one server and one open per run:\n%s", events)
	}
	waitGone(t, serverPID(t, log))

	var tsc []lspcalls.Record
	for _, c := range readLSPLog(t, env) {
		if c.Tool == "tsc-lsp" {
			tsc = append(tsc, c)
		}
	}
	if len(tsc) != 3 || tsc[0].Subcommand != "initialize" || tsc[1].Subcommand != "textDocument/references" ||
		tsc[1].Position != "webui/src/Row.tsx:8:17" || tsc[1].Status != "ok" || tsc[1].FallbackRg || tsc[1].Epic != "mine:demo-impl" {
		t.Errorf("log lines = %+v", tsc)
	}
}

func TestTicketsDraftContext_MissingTypeScriptServerFallsBackToRgWithANote(t *testing.T) {
	d, manifest := tsContextFixture(t)
	onlyTools(t, false, "rg", "git")
	out, err := runContext(t, d, manifest, "alpha:\n  webui/src/Row.tsx:Row\n  webui/src/Row.tsx:formatId\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if strings.Count(out, "usages: rg result, not verified: ") != 2 ||
		!strings.Contains(out, "note: no native TypeScript binary under node_modules (TypeScript 7); used rg for 2 TypeScript symbol(s)\n") {
		t.Errorf("fallback:\n%s", out)
	}
}

func TestTicketsDraftContext_CrashedServerFallsBackToRg(t *testing.T) {
	plat := tscOrSkip(t)
	d, manifest := tsContextFixture(t)
	cwd, _ := d.Getwd()
	log := fakeTsc(t, hoistedLib(cwd, plat), "crash", "")
	onlyTools(t, false, "rg", "git")
	out, err := runContext(t, d, manifest, "alpha:\n  webui/src/Row.tsx:Row\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if !strings.Contains(out, "usages: rg result, not verified: ") || !strings.Contains(out, "note: tsc language server failed (the server closed its output); used rg for 1 TypeScript symbol(s)") {
		t.Errorf("fallback:\n%s", out)
	}
	waitGone(t, serverPID(t, log))
}

func TestTSServers_AHungServerTimesOutAndIsKilled(t *testing.T) {
	plat := tscOrSkip(t)
	root := t.TempDir()
	log := fakeTsc(t, hoistedLib(root, plat), "hang", "")
	file := "webui/src/Row.tsx"
	if err := os.MkdirAll(filepath.Join(root, "webui", "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := cmdtest.EnvFor(t)
	f := newCallerFinder(root, "abc", env, false)
	s := newTSServers(f, false)
	s.first, s.total = 500*time.Millisecond, time.Second
	defer s.Close()
	// Start the server outside the budget: a slow start on a busy machine would
	// end it before it hangs.
	bin, dir, missing := s.lang.find(root, file)
	if missing != "" {
		t.Fatal(missing)
	}
	client, err := startLSP(t.Context(), bin, s.lang.args, dir, env)
	if err != nil {
		t.Fatalf("startLSP: %v", err)
	}
	s.clients[dir] = client
	start := time.Now()
	if _, ok := s.usages(file, []byte("export const x = 1\n"), 1, 14); ok {
		t.Fatal("a hung server answered")
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("took %v for a 500ms budget", time.Since(start))
	}
	if !strings.Contains(s.note(), "tsc language server failed (timed out)") {
		t.Errorf("note = %q", s.note())
	}
	waitGone(t, serverPID(t, log))
	var last lspcalls.Record
	for _, c := range readLSPLog(t, env) {
		last = c
	}
	if last.Tool != "tsc-lsp" || last.Subcommand != "textDocument/references" || last.Status != "timeout" || !last.FallbackRg {
		t.Errorf("last log line = %+v", last)
	}
}

func TestNameColumn(t *testing.T) {
	src := []byte("x\nexport function Row() {}\n")
	if got := nameColumn(src, 2, "Row"); got != 17 {
		t.Errorf("column = %d", got)
	}
	if got := nameColumn(src, 2, "Nope"); got != 0 {
		t.Errorf("missing name column = %d", got)
	}
	if got := nameColumn(src, 9, "Row"); got != 0 {
		t.Errorf("line out of range column = %d", got)
	}
}

func TestTicketsDraftContext_EmptyTypeScriptAnswerFallsBackToRgAndIsLogged(t *testing.T) {
	plat := tscOrSkip(t)
	d, manifest := tsContextFixture(t)
	cwd, _ := d.Getwd()
	fakeTsc(t, hoistedLib(cwd, plat), "ok", "")
	onlyTools(t, false, "rg", "git")
	env := cmdtest.EnvFor(t)
	d.Env.Env = env
	// Row has a user, Mode has none: rg answers both, and Mode reads as no usages.
	out, err := runContext(t, d, manifest, "alpha:\n  webui/src/Row.tsx:Row\n  webui/src/Row.tsx:Mode\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	for _, want := range []string{
		"usages: rg result, not verified: webui/src/List.tsx:1",
		"usages: rg result, not verified: none found; check:",
		"note: tsc language server returned no references; used rg for 2 TypeScript symbol(s)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "verified at") || strings.Contains(out, "failed") {
		t.Errorf("an empty answer is not verified, and not a failure:\n%s", out)
	}
	var refs []lspcalls.Record
	for _, c := range readLSPLog(t, env) {
		if c.Subcommand == "textDocument/references" {
			refs = append(refs, c)
		}
	}
	if len(refs) != 2 {
		t.Fatalf("references log lines = %+v", refs)
	}
	for _, c := range refs {
		if c.Tool != "tsc-lsp" || c.Status != "empty" || c.Error != "empty result" || !c.FallbackRg {
			t.Errorf("log line = %+v", c)
		}
	}
}

func TestTicketsDraftContext_EmptyGoplsAnswerFallsBackToRgAndIsLogged(t *testing.T) {
	d, manifest := contextFixture(t)
	onlyTools(t, true, "rg", "git") // the fake that loggingGopls rewrites, never the real gopls
	loggingGopls(t, "ok", "")
	env := cmdtest.EnvFor(t)
	d.Env.Env = env
	// runAlpha has a caller; runBeta has none.
	out, err := runContext(t, d, manifest, "alpha:\n  cmd/sym.go:runAlpha\n  cmd/sym.go:runBeta\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	for _, want := range []string{
		"callers: rg result, not verified: cmd/sym.go:8;",
		"callers: rg result, not verified: none found; check:",
		"note: gopls returned no references; used rg for 2 symbol(s)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "verified at") || strings.Contains(out, "gopls failed") {
		t.Errorf("an empty answer is not verified, and not a failure:\n%s", out)
	}
	calls := readLSPLog(t, env)
	if len(calls) != 2 {
		t.Fatalf("log = %+v", calls)
	}
	for _, c := range calls {
		if c.Tool != "gopls" || c.Status != "empty" || c.Error != "empty result" || !c.FallbackRg || c.Epic != "mine:demo-impl" {
			t.Errorf("log line = %+v", c)
		}
	}
}

func TestLogEpic(t *testing.T) {
	for _, c := range []struct{ project, design, arg, want string }{
		{"mine", "demo", "mine:demo-impl", "mine:demo"},
		{"mine", "", "mine:demo-impl", "mine:demo-impl"},
		{"mine", "", "demo-impl", "mine:demo-impl"},
	} {
		if got := logEpic(c.project, c.design, c.arg); got != c.want {
			t.Errorf("logEpic(%q, %q, %q) = %q, want %q", c.project, c.design, c.arg, got, c.want)
		}
	}
}
