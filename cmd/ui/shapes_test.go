package ui

import (
	"maps"
	"strings"
	"testing"
)

// refused asks for a route of a project and checks the refusal.
func refused(t *testing.T, dir, route string, want ...string) {
	t.Helper()
	out, err := runPage(t, dir, route)
	if err == nil {
		t.Fatalf("want an error, got:\n%s", out)
	}
	for _, part := range append(want, "Read the code instead") {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q lacks %q", err, part)
		}
	}
}

const cardPage = `import { Card } from "./Card"
export const Home = () => <Card />
export default Home
`

func TestPageFollowsReactLazy(t *testing.T) {
	for name, imported := range map[string]string{
		"default import":   `import React from "react"`,
		"namespace import": `import * as React from "react"`,
	} {
		t.Run(name, func(t *testing.T) {
			files := pageFiles(imported+`
import { createHashRouter } from "react-router"
const Context = React.createContext(null)
const Home = React.lazy(() => import("./Home"))
export const router = createHashRouter([{ path: "/", element: <Context><Home /></Context> }])
`, "Card")
			files["src/Home.tsx"] = cardPage
			checkPage(t, newProjectWith(t, files), "/",
				"route /\npage Home  src/Home.tsx\nparts:\n  Card  src/Card.tsx\nframe: none\n")
		})
	}
}

// lazyModules export Component in the ways a route's lazy property loads it.
var lazyModules = map[string]string{
	"src/Layout.tsx": "export function Component() {\n  return <div />\n}\n",
	"src/Home.tsx": `import { Card } from "./Card"
export function Component() {
  return <Card />
}
`,
	"src/Item.tsx":  "export function Item() {\n  return <div />\n}\n",
	"src/About.tsx": "export function About() {\n  return <div />\n}\n",
}

const lazyRoutes = `[
  { path: "/", lazy: () => import("./Layout"), children: [
    { index: true, lazy: () => import("./Home") },
    { path: "then", lazy: () => import("./Item").then((m) => ({ Component: m.Item })) },
    { path: "await", lazy: async () => {
      const { About: Component } = await import("./About")
      return { Component }
    } },
    { path: "method", async lazy() {
      return { Component: (await import("./Item")).Item }
    } },
  ] },
]`

func TestPageFollowsRouteLazy(t *testing.T) {
	mains := map[string]string{
		"objects": `import { createHashRouter } from "react-router"
export const router = createHashRouter(` + lazyRoutes + `)
`,
		"tags": `import { HashRouter, Routes, Route } from "react-router"
const about = async () => {
  const { About: Component } = await import("./About")
  return { Component }
}
export const app = <HashRouter><Routes>
  <Route path="/" lazy={() => import("./Layout")}>
    <Route index lazy={() => import("./Home")} />
    <Route path="then" lazy={() => import("./Item").then((m) => ({ Component: m.Item }))} />
    <Route path="await" lazy={about} />
    <Route path="method" lazy={async () => ({ Component: (await import("./Item")).Item })} />
  </Route>
</Routes></HashRouter>
`,
	}
	const frame = "frame:\n  layout Component  src/Layout.tsx\n  parts: none\n"
	for name, main := range mains {
		t.Run(name, func(t *testing.T) {
			files := pageFiles(main, "Card")
			maps.Copy(files, lazyModules)
			dir := newProjectWith(t, files)
			checkPage(t, dir, "/", "route /\npage Component  src/Home.tsx\nparts:\n  Card  src/Card.tsx\n"+frame)
			checkPage(t, dir, "/then", "route /then\npage Item  src/Item.tsx\nparts: none\n"+frame)
			checkPage(t, dir, "/await", "route /await\npage About  src/About.tsx\nparts: none\n"+frame)
			checkPage(t, dir, "/method", "route /method\npage Item  src/Item.tsx\nparts: none\n"+frame)
		})
	}
}

func TestPageRefusesLazyItCannotFollow(t *testing.T) {
	files := pageFiles(`import { createHashRouter } from "react-router"
import { Home } from "./Home"
export const router = createHashRouter([
  { path: "/", element: <Home /> },
  { path: "/object", lazy: { Component: async () => (await import("./Home")).Home } },
  { path: "/wrapped", lazy: () => import("./Other").then((m) => ({ Component: wrap(m.Other) })) },
  { path: "/layout", lazy: () => import("./Home"), children: [{ path: "in", element: <Home /> }] },
])
`, "Home", "Other")
	files["src/Other.tsx"] += "export const Component = () => <div />\n"
	dir := newProjectWith(t, files)
	refused(t, dir, "/object", `lazy route "/object"`)
	refused(t, dir, "/wrapped", `lazy route "/wrapped"`)
	refused(t, dir, "/layout/in", `lazy route "/layout"`)
}

func TestPageRefusesPathItCannotEvaluate(t *testing.T) {
	for name, expr := range map[string]string{
		"property access": `PATHS.home`,
		"template":        "`/x/${PATHS.home}`",
		"concatenation":   `"/x" + PATHS.home`,
	} {
		t.Run(name, func(t *testing.T) {
			files := pageFiles(`import { createHashRouter } from "react-router"
import { Home } from "./Home"
const PATHS = { home: "home" }
export const router = createHashRouter([
  { path: "/", element: <Home /> },
  { path: `+expr+`, children: [{ path: "child", element: <Home /> }] },
])
`, "Home")
			refused(t, newProjectWith(t, files), "/", expr, "src/main.tsx")
		})
	}
}

func TestPageRefusesMissingDir(t *testing.T) {
	_, err := runPage(t, t.TempDir(), "/", "--dir", "nowhere")
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{"nowhere does not exist", "Read the code instead"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}
