package ui

import (
	"strings"
	"testing"
)

const tsconfigJSON = `{"compilerOptions":{"jsx":"preserve","module":"esnext","moduleResolution":"bundler","noEmit":true},"include":["src"]}`

// pageFiles is a project of one-line components named after their files.
func pageFiles(main string, components ...string) map[string]string {
	files := map[string]string{
		"package.json":  packageJSON,
		"tsconfig.json": tsconfigJSON,
		"index.html":    indexHTML,
		"src/main.tsx":  main,
	}
	for _, name := range components {
		files["src/"+name+".tsx"] = "export const " + name + " = () => <div />\n"
	}
	return files
}

func checkPage(t *testing.T, dir, route, want string) {
	t.Helper()
	got, err := runPage(t, dir, route)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
}

const tagImports = `import { Layout } from "./Layout"
import { Home } from "./Home"
import { Item } from "./Item"
import { About } from "./About"
`

const tagRoutes = `<Route path="/" element={<Layout />}>
  <Route index element={<Home />} />
  <Route path="items">
    <Route path=":id" Component={Item} />
  </Route>
</Route>
<Route path="about" element={<About />} />
`

func TestPageReadsRouteTags(t *testing.T) {
	mains := map[string]string{
		"Routes": `import { BrowserRouter, Routes, Route } from "react-router"
` + tagImports + `export const app = <BrowserRouter><Routes>` + tagRoutes + `</Routes></BrowserRouter>
`,
		"createRoutesFromElements": `import { createBrowserRouter, createRoutesFromElements, Route } from "react-router"
` + tagImports + `export const router = createBrowserRouter(createRoutesFromElements(<>` + tagRoutes + `</>))
`,
	}
	const frame = "frame:\n  layout Layout  src/Layout.tsx\n  parts: none\n"
	for name, main := range mains {
		t.Run(name, func(t *testing.T) {
			dir := newProjectWith(t, pageFiles(main, "Layout", "Home", "Item", "About"))
			checkPage(t, dir, "/", "route /\npage Home  src/Home.tsx\nparts: none\n"+frame)
			checkPage(t, dir, "/items/:id", "route /items/:id\npage Item  src/Item.tsx\nparts: none\n"+frame)
			checkPage(t, dir, "/about", "route /about\npage About  src/About.tsx\nparts: none\nframe: none\n")
		})
	}
}

// A memory router counts only when no other router gave a route.
func TestPageReadsMemoryRouterOnlyWithoutARealOne(t *testing.T) {
	const memory = `export const test = createMemoryRouter([{ path: "/extra", element: <Home /> }])
`
	const page = "route /extra\npage Home  src/Home.tsx\nparts: none\nframe: none\n"

	t.Run("only router", func(t *testing.T) {
		dir := newProjectWith(t, pageFiles(`import { createMemoryRouter } from "react-router"
import { Home } from "./Home"
`+memory, "Home"))
		checkPage(t, dir, "/extra", page)
	})
	t.Run("beside a hash router", func(t *testing.T) {
		dir := newProjectWith(t, pageFiles(`import { createHashRouter, createMemoryRouter } from "react-router"
import { Home } from "./Home"
export const router = createHashRouter([{ path: "/", element: <Home /> }])
`+memory, "Home"))
		out, err := runPage(t, dir, "/extra")
		if err == nil || !strings.Contains(err.Error(), `unknown route "/extra"`) {
			t.Fatalf("want /extra to be unknown, got error %v, output:\n%s", err, out)
		}
	})
}

func TestPageFollowsReferencesAndPathAliases(t *testing.T) {
	files := pageFiles(`import { createHashRouter } from "react-router"
import { Home } from "@/Home"
export const router = createHashRouter([{ path: "/", element: <Home /> }])
`, "Card")
	files["tsconfig.json"] = `{"files":[],"references":[{"path":"./tsconfig.node.json"},{"path":"./app"}]}`
	files["tsconfig.node.json"] = `{"compilerOptions":{"noEmit":true},"files":["vite.config.ts"]}`
	files["vite.config.ts"] = `export default {}`
	files["app/tsconfig.json"] = `{"compilerOptions":{"jsx":"preserve","module":"esnext","moduleResolution":"bundler","noEmit":true,"paths":{"@/*":["../src/*"]}},"include":["../src"]}`
	files["src/Home.tsx"] = "import { Card } from \"@/Card\"\nexport const Home = () => <Card />\n"

	checkPage(t, newProjectWith(t, files), "/", "route /\npage Home  src/Home.tsx\nparts:\n  Card  src/Card.tsx\nframe: none\n")
}

func TestPageSkipsFilesTheEntryDoesNotReach(t *testing.T) {
	files := pageFiles(`import { createHashRouter } from "react-router"
import { Home } from "./Home"
import type { Ghost } from "./dead"
export const router = createHashRouter([{ path: "/", element: <Home /> }])
export type G = Ghost
`, "Home", "Other")
	files["src/dead.tsx"] = `import { createHashRouter } from "react-router"
import { Other } from "./Other"
export type Ghost = string
export const dead = createHashRouter([
  { element: <Other />, children: [{ path: "/", element: <Other /> }] },
  { path: "/dead", element: <Other /> },
])
`
	dir := newProjectWith(t, files)
	checkPage(t, dir, "/", "route /\npage Home  src/Home.tsx\nparts: none\nframe: none\n")
	_, err := runPage(t, dir, "/dead")
	if err == nil {
		t.Fatal("want /dead to be unknown")
	}
}
