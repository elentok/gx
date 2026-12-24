package ui

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const packageJSON = `{"type":"module","dependencies":{"react-router":"^8.0.0"}}`

var appFiles = map[string]string{
	"package.json":                  packageJSON,
	"tsconfig.json":                 `{"compilerOptions":{"jsx":"preserve","module":"esnext","moduleResolution":"bundler","noEmit":true},"include":["src"]}`,
	"node_modules/lib/package.json": `{"name":"lib","types":"index.d.ts"}`,
	"node_modules/lib/index.d.ts":   `export declare function LibBox(props: any): any`,
	"index.html":                    indexHTML,
	"src/main.tsx": `import { createHashRouter } from "react-router"
import { appRoutes } from "./routes"
export const router = createHashRouter([...appRoutes()])
`,
	"src/routes.tsx": `import { lazy } from "react"
import { Shell } from "./Shell"
import { HomePage } from "./HomePage"
import { Panel } from "./Panel"

const settingsModule = () => import("./SettingsPage")
const SettingsPage = lazy(() => settingsModule().then(({ SettingsPage }) => ({ default: SettingsPage })))
const ItemsPage = lazy(() => import("./ItemsPage").then(({ ItemsPage }) => ({ default: ItemsPage })))

function ItemRoute() {
  return <ItemsPage />
}

export function appRoutes() {
  return [{ element: <Shell />, children: pageRoutes() }, { path: "/bare", element: <ItemsPage /> }]
}

function pageRoutes() {
  const settings = <SettingsPage />
  return [
    { path: "/", element: <HomePage /> },
    { element: <Panel />, children: [{ path: "/deep", element: <SettingsPage /> }] },
    { path: "/items/*", element: <ItemRoute /> },
    { path: "/settings", element: settings },
  ]
}
`,
	"src/Shell.tsx": `import { Sidebar } from "./Sidebar"
export function Shell() {
  return <Sidebar />
}
`,
	"src/Sidebar.tsx":    `export const Sidebar = () => <aside data-mock-part="sidebar" />`,
	"src/Panel.tsx":      "import { PanelTitle } from \"./PanelTitle\"\nexport function Panel() {\n  return <PanelTitle />\n}\n",
	"src/PanelTitle.tsx": `export const PanelTitle = () => <h1 />`,
	"src/HomePage.tsx": `import { LibBox } from "lib"
import { Card } from "./Card"
import { Empty } from "./Empty"

export function HomePage({ items }: { items: string[] }) {
  if (!items.length) return <Empty />
  return (
    <LibBox>
      <Card />
      <Card />
    </LibBox>
  )
}
`,
	"src/Card.tsx": `import { Badge } from "./Badge"
export const Card = () => <div><Badge /></div>
`,
	"src/Badge.tsx":        `export const Badge = () => <span>hello</span>`,
	"src/Empty.tsx":        `export const Empty = () => <div />`,
	"src/ItemsPage.tsx":    "import { Badge } from \"./Badge\"\nexport function ItemsPage() {\n  return <Badge />\n}\n",
	"src/SettingsPage.tsx": "export function SettingsPage() {\n  return <div />\n}\n",
}

const indexHTML = `<!doctype html>
<body><script type="module" src="/src/main.tsx"></script></body>
`

func newProject(t *testing.T) string {
	t.Helper()
	return newProjectWith(t, appFiles)
}

// newProjectWith writes files with the web app's own TypeScript linked in.
func newProjectWith(t *testing.T, files map[string]string) string {
	t.Helper()
	ts, err := filepath.Abs("../../webui/node_modules/typescript")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ts); err != nil {
		t.Skip("webui has no installed typescript package")
	}
	dir := t.TempDir()
	writeFiles(t, dir, files)
	if err := os.MkdirAll(filepath.Join(dir, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ts, filepath.Join(dir, "node_modules", "typescript")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runPage(t *testing.T, cwd string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	env := cmdbase.Env{Stdout: &out, Env: os.Environ(), Getwd: func() (string, error) { return cwd, nil }}
	err := cmdtest.Run(t, env, append([]string{"ui", "page"}, args...), New(Deps{Env: env}))
	return out.String(), err
}

const shellFrame = `frame:
  layout Shell  src/Shell.tsx
  parts:
    Sidebar  src/Sidebar.tsx
`

func TestPage(t *testing.T) {
	dir := newProject(t)
	tests := []struct {
		route string
		want  string
	}{
		{"/", `route /
page HomePage  src/HomePage.tsx
parts:
  Badge  src/Badge.tsx
  Card  src/Card.tsx
  Empty  src/Empty.tsx
` + shellFrame},
		{"/items/*", `route /items/*
page ItemsPage  src/ItemsPage.tsx
parts:
  Badge  src/Badge.tsx
  ItemRoute  src/routes.tsx
` + shellFrame},
		{"/settings", `route /settings
page SettingsPage  src/SettingsPage.tsx
parts: none
` + shellFrame},
		{"/deep", `route /deep
page SettingsPage  src/SettingsPage.tsx
parts: none
frame:
  layout Shell  src/Shell.tsx
  layout Panel  src/Panel.tsx
  parts:
    PanelTitle  src/PanelTitle.tsx
    Sidebar  src/Sidebar.tsx
`},
		{"/bare", `route /bare
page ItemsPage  src/ItemsPage.tsx
parts:
  Badge  src/Badge.tsx
frame: none
`},
	}
	for _, tt := range tests {
		t.Run(tt.route, func(t *testing.T) {
			got, err := runPage(t, filepath.Join(dir, "src"), tt.route)
			if err != nil {
				t.Fatal(err)
			}
			want := strings.ReplaceAll(tt.want, "src/", "")
			if got != want {
				t.Errorf("output:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestPageUnknownRouteListsPatterns(t *testing.T) {
	_, err := runPage(t, newProject(t), "/nope")
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{`unknown route "/nope"`, "\n  /\n", "\n  /items/*\n", "\n  /settings"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		files[path] = info.ModTime().String()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestPageWritesNothing(t *testing.T) {
	dir := newProject(t)
	before := snapshot(t, dir)
	out, err := runPage(t, dir, "/")
	if err != nil || out == "" {
		t.Fatalf("out %q, err %v", out, err)
	}
	if after := snapshot(t, dir); !maps.Equal(before, after) {
		t.Errorf("project changed: before %v, after %v", before, after)
	}
}

func TestPageRefusals(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name: "old TypeScript",
			files: map[string]string{
				"package.json":                         packageJSON,
				"node_modules/typescript/package.json": `{"name":"typescript","version":"7.0.2"}`,
			},
			want: []string{"7.0.2", "7.1 or newer", "Read the code instead"},
		},
		{
			name:  "no TypeScript",
			files: map[string]string{"package.json": packageJSON},
			want:  []string{"no TypeScript install", "Read the code instead"},
		},
		{
			name:  "no React project",
			files: map[string]string{"package.json": `{}`},
			want:  []string{"react-router", "--dir", "Read the code instead"},
		},
		{
			name: "several React projects",
			files: map[string]string{
				".git/HEAD":      "",
				"a/package.json": packageJSON,
				"b/package.json": packageJSON,
			},
			want: []string{"several", "--dir"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, tt.files)
			_, err := runPage(t, dir, "/")
			if err == nil {
				t.Fatal("want an error")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q lacks %q", err, want)
				}
			}
		})
	}
}

func TestPageFindsTheSubdirectoryProject(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{".git/HEAD": "", "web/package.json": packageJSON})
	_, err := runPage(t, dir, "/")
	if err == nil || !strings.Contains(err.Error(), "no TypeScript install found from "+resolved(t, filepath.Join(dir, "web"))) {
		t.Fatalf("err %v", err)
	}
}

func resolved(t *testing.T, path string) string {
	t.Helper()
	got, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
