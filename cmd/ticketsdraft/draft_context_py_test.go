package ticketsdraft

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/lspcalls"
)

const pyFixture = `"""Store."""
from dataclasses import dataclass

LIMIT: int = 10
NAMES = {
    "a": 1,
}


@dataclass
class Item:
    key: str
    value: int = 0


class Store:
    """Keeps items."""

    def __init__(self, limit: int = LIMIT) -> None:
        key = "local"
        self.items: list[Item] = []

    def add(
        self,
        key: str,
        value: int = 0,
    ) -> Item:
        return Item(key, value)

    @property
    def size(self) -> int:
        return len(self.items)


def make_store(limit: int = LIMIT) -> Store:  # a factory
    return Store(limit)


async def fetch_all(store: Store) -> list[Item]:
    return []
`

const pyTest = `from app.store import Store, make_store


def build(n: int) -> Store:
    return make_store()


def test_add() -> None:
    assert build(2).size == 0
`

// pyContextFixture adds a Python project under py/ to contextFixture, with a
// pyproject.toml when config is set.
func pyContextFixture(t *testing.T, config bool) (Deps, string) {
	t.Helper()
	d, manifest := contextFixture(t)
	cwd, _ := d.Getwd()
	files := map[string]string{
		"app/__init__.py":   "",
		"app/store.py":      pyFixture,
		"app/test_store.py": pyTest,
		"app/cli.py":        "from app.store import Store, make_store\n\n\ndef main() -> int:\n    return make_store().size\n",
	}
	if config {
		files["pyproject.toml"] = "[project]\nname = \"demo\"\n"
	}
	for name, content := range files {
		path := filepath.Join(cwd, "py", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return d, manifest
}

func TestPyDeclHead(t *testing.T) {
	src := []byte(pyFixture)
	for name, want := range map[string]struct {
		line int
		text string
	}{
		"LIMIT":      {4, "LIMIT: int = 10"},
		"NAMES":      {5, "NAMES = {\n    \"a\": 1,\n}"},
		"Item":       {11, "@dataclass\nclass Item:\n    key: str\n    value: int = 0"},
		"Item.value": {13, "value: int = 0"},
		"Store.add":  {23, "def add(self, key: str, value: int = 0) -> Item"},
		"Store.size": {31, "@property\ndef size(self) -> int"},
		"make_store": {35, "def make_store(limit: int = LIMIT) -> Store"},
		"fetch_all":  {39, "async def fetch_all(store: Store) -> list[Item]"},
	} {
		line, text, ok := pyDeclHead(src, name)
		if !ok || line != want.line || text != want.text {
			t.Errorf("pyDeclHead(%q) = %d %q %v, want %d %q", name, line, text, ok, want.line, want.text)
		}
	}
	// A local variable of a method is no member; a member is no top-level name.
	for _, name := range []string{"Store.key", "Store.nope", "Nope", "add", "make_store.limit"} {
		if line, text, ok := pyDeclHead(src, name); ok {
			t.Errorf("pyDeclHead(%q) found line %d %q", name, line, text)
		}
	}
}

func TestTicketsDraftContext_PythonSymbolsWithoutPyreflyUseRg(t *testing.T) {
	d, manifest := pyContextFixture(t, true)
	out, err := runContext(t, d, manifest, `
alpha:
  py/app/store.py:make_store
  py/app/store.py:Store.add
  py/app/store.py:Item
  py/app/store.py:Missing
  py/app/store.py:3-4
`)
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	for _, want := range []string{
		"- py/app/store.py: 40 lines,",
		"make_store (py/app/store.py:35):\n    def make_store(limit: int = LIMIT) -> Store\n",
		"Store.add (py/app/store.py:23):\n    def add(self, key: str, value: int = 0) -> Item\n",
		"Item (py/app/store.py:11):\n    @dataclass\n    class Item:\n        key: str\n",
		"usages: rg result, not verified: ",
		"py/app/cli.py:5",
		"check: `rg -n --no-heading -w -F -e 'make_store' -g '*.py' -g '*.pyi' .`",
		"    4| LIMIT: int = 10\n",
		"directory py/app: test files: test_store.py (",
		"helper def build(n: int) -> Store (py/app/test_store.py:4)",
		"- py/app/store.py:Missing: no declaration of `Missing`\n",
		"note: no pyrefly in .venv/bin, venv/bin or on PATH; used rg for 3 Python symbol(s)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "test_add") {
		t.Errorf("a test is not a helper:\n%s", out)
	}
	if strings.Contains(out, "py/app/store.py:35,") {
		t.Errorf("usages lists the declaration:\n%s", out)
	}
}

func fakePyrefly(t *testing.T, cwd, mode, refs string) string {
	t.Helper()
	return fakeServer(t, filepath.Join(cwd, "py", ".venv", "bin", "pyrefly"), mode, refs)
}

func TestTicketsDraftContext_PythonUsagesFromPyrefly(t *testing.T) {
	d, manifest := pyContextFixture(t, true)
	cwd, _ := d.Getwd()
	log := fakePyrefly(t, cwd, "ok", "app/cli.py:5,app/cli.py:5,app/test_store.py:1")
	env := cmdtest.EnvFor(t)
	d.Env.Env = env
	out, err := runContext(t, d, manifest, "alpha:\n  py/app/store.py:make_store\n  py/app/store.py:Store.add\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if n := strings.Count(out, "usages: verified at "); n != 2 || !strings.Contains(out, ": py/app/cli.py:5, py/app/test_store.py:1\n") || strings.Contains(out, "rg result") {
		t.Errorf("usages:\n%s", out)
	}
	if strings.Contains(out, "note:") {
		t.Errorf("a working server leaves no note:\n%s", out)
	}
	events := readFile(t, log)
	for _, want := range []string{
		"args lsp --indexing-mode lazy-blocking\n",
		"didOpen python exists=true\n",
		"references app/store.py 34:4 includeDeclaration=false\n", // make_store: line 35, column 5
		"references app/store.py 22:8 includeDeclaration=false\n", // add: line 23, column 9
	} {
		if !strings.Contains(events, want) {
			t.Errorf("server events lack %q:\n%s", want, events)
		}
	}
	if strings.Count(events, "initialize\n") != 1 || strings.Count(events, "didOpen") != 1 {
		t.Errorf("one server and one open per run:\n%s", events)
	}
	waitGone(t, serverPID(t, log))

	calls := readLSPLog(t, env)
	if len(calls) != 3 || calls[0].Subcommand != "initialize" || !strings.HasSuffix(calls[0].Position, "/py") {
		t.Fatalf("log lines = %+v", calls)
	}
	c := calls[1]
	if c.Tool != "pyrefly-lsp" || c.Subcommand != "textDocument/references" || c.Position != "py/app/store.py:35:5" ||
		c.Status != "ok" || c.FallbackRg || c.Epic != "mine:demo-impl" {
		t.Errorf("log line = %+v", c)
	}
}

func TestTicketsDraftContext_PythonWithoutAProjectConfigUsesRg(t *testing.T) {
	d, manifest := pyContextFixture(t, false)
	cwd, _ := d.Getwd()
	log := fakePyrefly(t, cwd, "ok", "app/cli.py:5")
	out, err := runContext(t, d, manifest, "alpha:\n  py/app/store.py:make_store\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if !strings.Contains(out, "usages: rg result, not verified: ") ||
		!strings.Contains(out, "note: no pyproject.toml or pyrefly.toml from the file up to the checkout root; used rg for 1 Python symbol(s)\n") {
		t.Errorf("fallback:\n%s", out)
	}
	if _, err := os.Stat(log); err == nil {
		t.Errorf("pyrefly started with no project config:\n%s", readFile(t, log))
	}
}

func TestTicketsDraftContext_EmptyPyreflyAnswerFallsBackToRgAndIsLogged(t *testing.T) {
	d, manifest := pyContextFixture(t, true)
	cwd, _ := d.Getwd()
	fakePyrefly(t, cwd, "ok", "")
	env := cmdtest.EnvFor(t)
	d.Env.Env = env
	out, err := runContext(t, d, manifest, "alpha:\n  py/app/store.py:make_store\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if !strings.Contains(out, "usages: rg result, not verified: ") ||
		!strings.Contains(out, "note: pyrefly language server returned no references; used rg for 1 Python symbol(s)\n") {
		t.Errorf("fallback:\n%s", out)
	}
	calls := readLSPLog(t, env)
	last := calls[len(calls)-1]
	if last.Tool != "pyrefly-lsp" || last.Status != lspcalls.StatusEmpty || !last.FallbackRg {
		t.Errorf("last log line = %+v", last)
	}
}

func TestTicketsDraftContext_NoLSPSkipsPyrefly(t *testing.T) {
	d, manifest := pyContextFixture(t, true)
	cwd, _ := d.Getwd()
	log := fakePyrefly(t, cwd, "ok", "app/cli.py:5")
	out, err := runContext(t, d, manifest, "alpha:\n  py/app/store.py:make_store\n", "--no-lsp")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if !strings.Contains(out, "usages: rg result, not verified: ") || strings.Contains(out, "note:") {
		t.Errorf("--no-lsp:\n%s", out)
	}
	if _, err := os.Stat(log); err == nil {
		t.Errorf("pyrefly started under --no-lsp")
	}
}

func TestFindPyreflyAndProjectDir(t *testing.T) {
	root := t.TempDir()
	file := "svc/src/pkg/mod.py"
	t.Setenv("PATH", t.TempDir())
	if bin := findPyrefly(root, file); bin != "" {
		t.Errorf("found %s with no venv and nothing on PATH", bin)
	}
	onPath := t.TempDir()
	fakeServer(t, filepath.Join(onPath, "pyrefly"), "ok", "")
	t.Setenv("PATH", onPath)
	if bin := findPyrefly(root, file); bin != filepath.Join(onPath, "pyrefly") {
		t.Errorf("PATH: %s", bin)
	}
	// A venv above the file beats PATH, and the nearest venv wins.
	fakeServer(t, filepath.Join(root, "venv", "bin", "pyrefly"), "ok", "")
	if bin := findPyrefly(root, file); bin != filepath.Join(root, "venv", "bin", "pyrefly") {
		t.Errorf("venv: %s", bin)
	}
	fakeServer(t, filepath.Join(root, "svc", ".venv", "bin", "pyrefly"), "ok", "")
	if bin := findPyrefly(root, file); bin != filepath.Join(root, "svc", ".venv", "bin", "pyrefly") {
		t.Errorf(".venv: %s", bin)
	}

	if dir := pyProjectDir(root, file); dir != "" {
		t.Errorf("project dir %s with no config", dir)
	}
	if err := os.MkdirAll(filepath.Join(root, "svc", "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"pyproject.toml", "svc/src/pyrefly.toml"} {
		if err := os.WriteFile(filepath.Join(root, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if dir := pyProjectDir(root, file); dir != filepath.Join(root, "svc", "src") {
		t.Errorf("project dir = %s", dir)
	}
}

// TestPyrefly_RealServer runs the pyrefly on PATH, if any, on a small project.
func TestPyrefly_RealServer(t *testing.T) {
	if _, err := exec.LookPath("pyrefly"); err != nil {
		t.Skip("pyrefly is not on PATH")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"pyproject.toml":    "[project]\nname = \"demo\"\n",
		"app/__init__.py":   "",
		"app/store.py":      pyFixture,
		"app/test_store.py": pyTest,
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := cmdtest.EnvFor(t)
	s := newLSPServers(pyLang, newCallerFinder(root, "abc", env, false), false)
	defer s.Close()
	got, ok := s.usages("app/store.py", []byte(pyFixture), 35, 5)
	if !ok || !strings.Contains(got, "app/test_store.py:1") || !strings.Contains(got, "app/test_store.py:5") {
		t.Errorf("usages = %q, %v; note %q", got, ok, s.note())
	}
}
