# Can gx list its UI components and pages (gx:better-mocks2/12)

Read at commit `eb867451f`. All paths are repo-relative.

## Short answer

- Yes. A small script can build the component list and each page's tree from the source in about
  2 seconds. A throwaway probe did it.
- The full output is too big to read in every session. A filtered list and one page's tree are small.
- Today nothing gives an Agent such a list. The gallery only guards the folders in `webui/src/ui/`.
- Recommendation: generate on demand, do not commit the output (option A below).

## What exists

| Thing | What it is | What enforces it |
| --- | --- | --- |
| `webui/src/ui/` | Shared primitives, one folder per group | `webui/README.md` "Adding a component" asks for folder, test and gallery entry |
| `webui/src/gallery/registry.tsx` | Visual gallery (`/gallery.html`, dev only): names with one case per state | `webui/src/gallery/registry.test.tsx` |
| `webui/src/design/` | Components of the Design and chat pages. It is a feature folder, not a design system | Nothing about listing |
| `webui/src/routes.tsx` | All page routes, with the exported `pageRoutePatterns()` | `pageHeaders.test.tsx` fails when a pattern has no row |
| `skills/gx-prototype/gx/README.md` | Pointers for mock writers: `webui/src/ui/<name>/`, the gallery, theme, icons | `skills/skilltext/mock_guidance_test.go` (the strings must stay) |
| `.ai/design-system.md` | Covers the Go TUI `ui/` package, not the web app | None |

**What the gallery test checks.** Every `webui/src/ui/*/[A-Z]*.tsx` file (36 after its exclusions)
must have a gallery entry with the file's name, and most need one case per tone. It does not check:

- files directly in `ui/` (`PageContainer.tsx`, `Star.tsx`);
- any component outside `ui/`;
- a second component exported from the same file.

**No index.** I searched `.ai/`, `docs/specs/`, `skills/` and `webui/README.md` for component,
gallery and `src/ui`. I found no list of web components or pages.

**Lint rules.** They force some reuse, but list nothing: the Biome plugin
`webui/biome-plugins/raw-text-box.grit` (use `TextBox`), `webui/src/ui/raw-style.test.ts` (theme
tokens only), and `webui/src/ui/lint-ignores.test.ts`.

**The important gap.** Several of the most used components are outside `ui/`: `page/DetailPage`
(37 uses), `page/PageHeader` (31), `page/StateHeader` (31), `page/PageIcon` (25). The mock guide
names only `ui/<name>/` as "Real components". 66 components outside `ui/` are used 4 or more times.

## Can a command generate it

Yes.

- `webui/package.json` already has `typescript` 7.0.2. TypeScript 7.0 has **no stable programmatic
  API**. The package exports it only as `typescript/unstable/*`. Microsoft
  [says](https://devblogs.microsoft.com/typescript/announcing-typescript-7-0/) 7.1 is expected to
  ship a new API.
- The probe used `typescript/unstable/sync` (program, checker, symbol resolution) on
  `webui/tsconfig.json`. It worked. A TypeScript upgrade may break such a script.
- I did not test other parsers. `typescript` is the only parser listed as a direct dependency.
- Pages come from `routes.tsx`: each route object has a `path` and an `element`.

### What static analysis cannot see

- **Components passed as values.** `<Icon>`, `<Control>`, `<Row>`, `<Editor>`, `<Btn>` are variables.
  The probe counted 7 such tags. It also saw 41 context `Provider` tags that it did not map.
- **Lazy routes.** `lazy(() => import(...))` needs a special rule. The probe matched 33 by name, and
  this breaks if two components share a name.
- **Elements built by hooks and helpers.** Following only JSX tags reaches 738 of 799 components from
  the pages and the shell. Following other references too reaches 756.
- **Roots outside the router.** The sign-in and setup pages (`auth/`) are not reached, because they
  render outside `pageRoutes`. Command menu rows and settings controls are also missed.
- **State and device.** The tree is the union of all branches: loading, not found, phone and desktop.
  It does not say when a part shows.
- **Look and order.** It does not show layout, visible text, or plain Chakra markup. A block built
  only from `Box` and `Text` inside a page has no name in the tree.
- **Purpose.** Names and paths only. 418 of 799 components have a comment above them, which a
  generator could print. I did not measure the output size with those comments.

## Probe numbers

Source files without tests: 692 (349 `.tsx`). The count includes a few test kits.

| Measure | Value |
| --- | --- |
| Components (PascalCase with JSX), without gallery | 799 |
| of them in `ui/` | 73 |
| of them in `design/` | 119 |
| Exported | 441 |
| Used in 2 or more places | 340 |
| Page route patterns | 41 (33 distinct root components) |
| Run time | about 2 s |

JSX tags by target (5,231 tags):

| Target | Tags | Share |
| --- | --- | --- |
| Chakra | 2,518 | 48% |
| Local, outside `ui/` | 1,502 | 29% |
| Local `ui/` | 742 | 14% |
| HTML elements | 326 | 6% |
| Icons, other packages, unresolved | 143 | 3% |

So 43% of JSX tags are local components.

Output an Agent would read (tokens are a rough estimate at 4 bytes each):

| Output | Lines | Bytes | About tokens |
| --- | --- | --- | --- |
| Names in `ui/` | 73 | 2.6 KB | 700 |
| `ui/` plus used twice or more | 356 | 12 KB | 3,000 |
| All components | 799 | 28 KB | 7,000 |
| All page trees, 2 levels | 589 | 22 KB | 5,500 |
| All page trees, full | 2,526 | 115 KB | 29,000 |
| One page tree, median (`/initiatives/*`) | 32 | 1.4 KB | 350 |
| One page tree, largest (`/d/*`) | 268 | 15 KB | 3,700 |

## Keeping it fresh

**Churn.** In the month before this commit, `webui/src` had 671 commits. 97 commits added, removed or
renamed a non-test `.tsx` file.

**A hand-written file** needs an edit for every new, moved or removed component, and for trees also
for most JSX changes. A check can prove that each listed path exists and that each file in a chosen
folder is listed. It cannot prove that a description or a hand-drawn tree is still true.

**A committed generated file** can fail a check when stale. The repo has this pattern already:
`scripts/webtypes-check.sh` regenerates and compares, and runs in the `guards` kind of `gx check`
(`.gx/config.json`). The cost: parallel ticket branches would often change the same file and
conflict. This is my expectation; I did not measure it.

**The gates.** `gx check` is the gate. Its `guards` list in `.gx/config.json` is the place for a
check that must run on every web change. `registry.test.tsx` is a vitest test, so it runs in
`make web-test`, which `gx check --full` (`scripts/test.sh`) and CI use. A changed-file run selects
vitest tests with `vitest related`; I did not test whether that picks the gallery test when a new
`ui/` file appears.

## Gx only or other projects

This Design is gx only.

- The generator would depend on gx's `routes.tsx` shape and TypeScript version. A general tool would
  need one reader per router and framework.
- So make it a `webui` pnpm script, not a `gx` command.
- `skills/gx-prototype/MOCK.md` already says to find the project's own components before drawing.
  That generic line serves other projects. `mock_guidance_test.go` forbids gx paths outside its
  "In gx" section.

## Which skills would read it

Bundled skills live in `skills/<name>/` and are embedded by `skills/bundle.go`.

| Skill file | Use |
| --- | --- |
| `skills/gx-prototype/gx/README.md` | Main place for the pointer. `MOCK.md` "In gx" links to it |
| `skills/gx-prototype/UI.md` | Variants use "the project's component library" (step 2) |
| `skills/gx-design/SKILL.md` | Every UI mock follows `MOCK.md`, so it gets the pointer through it |
| `skills/gx-to-tickets/writer.md`, `mock-parts.md` | Could name the component each mock part reuses |
| `skills/gx-implement`, `skills/gx-verify-epic` | Only if they should check that a build reused the named component |

A line in `.ai/index.md` (loaded through `CLAUDE.md`) would also reach Agents that run no skill.

## Recommendation and options

**Recommended: A, plus the pointer.**

| Option | What | Good | Bad |
| --- | --- | --- | --- |
| A. Generate on demand | `pnpm` script: shared list (`ui/` plus used 2+ times, with the first comment line) and `--page <route>` tree. Nothing committed | Never stale, no conflicts, small output | Depends on the unstable TypeScript API; an Agent must run it |
| B. Committed generated file | Same output in the repo, stale check in `guards` | Readable without running anything | Frequent conflicts and diff noise |
| C. Hand-written catalogue | Short "use this for that" list of shared components, plus an existence check | Says purpose, which code cannot | Descriptions go stale silently; no page trees |
| D. Pointer only | Add `page/` and the other shared folders to `gx/README.md` | Almost free | Agents still search by hand |

For A:

- Add a small test that runs the script on the real source, so a TypeScript upgrade that breaks it
  fails in `gx check --full` and CI.
- Add the pointer to `gx/README.md`, and say there that `ui/` is not the only shared folder.
- Treat the tree as a list of candidates, not as the truth about the screen. The gallery and a
  fixture run show the look.
- Do D first if the Person wants to see whether a list is needed at all.

## Claims

All read at `eb867451f`.

| # | Claim | Proof |
| --- | --- | --- |
| 1 | The gallery test guards only `ui/*/[A-Z]*.tsx` | `webui/src/gallery/registry.test.tsx` lines 24-51 |
| 2 | Adding a component means `ui/<name>/`, a test and a gallery entry | `webui/README.md` "Adding a component" |
| 3 | Page patterns are exported and a test needs a row for each | `webui/src/routes.tsx` (`pageRoutePatterns`), `webui/src/pageHeaders.test.tsx` line 774 |
| 4 | No web component index in `.ai/`, specs, skills or the web README | `rg` for gallery, component, `src/ui` |
| 5 | `.ai/design-system.md` is about the Go TUI | The file, "Current Shape" |
| 6 | The mock guide names only `ui/<name>/` as real components | `skills/gx-prototype/gx/README.md` |
| 7 | TypeScript 7.0.2 offers only an unstable API | `typescript/package.json` `exports`; Microsoft's 7.0 announcement |
| 8 | Component, page, JSX share, size and timing numbers | Probe below |
| 9 | Unreached and unresolved examples | Probe files `unreached.txt`, `unresolved.txt` |
| 10 | Most used components include four in `page/` | Probe file `top-used.txt` |
| 11 | 97 of 671 `webui/src` commits changed the set of component files | `git log` commands below |
| 12 | A regenerate-and-compare check already runs in guards | `scripts/webtypes-check.sh`, `.gx/config.json` |
| 13 | `gx check --full` and CI run the web tests | `scripts/test.sh` (`run_step web`), `.ai/index.md` "Testing" |
| 14 | A changed-file run uses `vitest related` | `check/defaults.go` lines 278-353 |
| 15 | Mock guidance outside "In gx" may not name gx paths | `skills/skilltext/mock_guidance_test.go` `TestMockGuideGenericOutsideGx` |

## Probe commands

Set up. `$REPO` is a checkout at `eb867451f`. `$MODULES` is the `node_modules` of a gx `webui` folder
where `pnpm install` has run (TypeScript 7.0.2). `$PROBE` is an empty folder.

```sh
ln -s "$MODULES" "$REPO/webui/node_modules"
```

Save the script below as `$PROBE/probe.mjs`, then run:

```sh
WEBUI="$REPO/webui" TS="$MODULES/typescript" node "$PROBE/probe.mjs" "$PROBE/out"
```

`WEBUI` must be an absolute real path. Remove the link afterwards: `rm "$REPO/webui/node_modules"`.

Churn, from `$REPO`:

```sh
git rev-list --count --since=2026-11-22 HEAD -- webui/src
git log --since=2026-11-22 --diff-filter=ADR --format=%h -- "webui/src/**/*.tsx" ":(exclude)webui/src/**/*.test.tsx" ":(exclude)webui/src/**/*.testutil.tsx" | wc -l
```

`probe.mjs`:

```js
// Throwaway: WEBUI=<webui dir> TS=<installed typescript package dir> node probe.mjs <out dir>
import { writeFileSync, mkdirSync } from "node:fs"
import { relative } from "node:path"

const WEBUI = process.env.WEBUI
const TS = process.env.TS
const out = process.argv[2]
mkdirSync(out, { recursive: true })
const { API, SymbolFlags } = await import(`${TS}/dist/api/sync/api.js`)
const { SyntaxKind: K } = await import(`${TS}/dist/ast/index.js`)

const t0 = Date.now()
const api = new API({ cwd: WEBUI })
const config = `${WEBUI}/tsconfig.json`
const snapshot = api.updateSnapshot({ openProjects: [config] })
const project = snapshot.getProject(config) ?? snapshot.getProjects()[0]
const { program, checker } = project

const isTest = (f) => /\.(test|testutil)\.tsx?$|\/test-utils\/|\/test-setup\.|\.fixture\./.test(f)
const files = program
  .getSourceFileNames()
  .filter((f) => f.startsWith(`${WEBUI}/src/`) && !isTest(f) && !f.endsWith(".d.ts"))
const rel = (f) => relative(`${WEBUI}/src`, f)

const walk = (node, fn) => {
  fn(node)
  node.forEachChild((c) => {
    walk(c, fn)
  })
}

// Every top-level function or const of the app, keyed by "file#name".
const decls = new Map()
const keyOfNode = new Map() // lower-cased path + pos -> key
for (const file of files) {
  const sf = program.getSourceFile(file)
  sf.forEachChild((st) => {
    const add = (name, node) => {
      const key = `${rel(file)}#${name}`
      decls.set(key, { key, name, file: rel(file), node, jsx: false, exported: false, doc: false })
      keyOfNode.set(`${file.toLowerCase()}:${node.pos}`, key)
      const head = st.getText(sf).slice(0, 200)
      decls.get(key).exported = /^export\b/.test(head)
      decls.get(key).doc = sf.text.slice(st.pos, st.getStart(sf)).includes("/")
    }
    if (st.kind === K.FunctionDeclaration && st.name) add(st.name.text, st)
    if (st.kind === K.VariableStatement)
      for (const d of st.declarationList.declarations) if (d.name.kind === K.Identifier) add(d.name.text, d)
  })
}
for (const d of decls.values())
  walk(d.node, (n) => {
    if (n.kind === K.JsxOpeningElement || n.kind === K.JsxSelfClosingElement || n.kind === K.JsxFragment) d.jsx = true
  })
const isComponent = (d) => /^[A-Z][a-z0-9]/.test(d.name) && (d.jsx || /\blazy\(/.test(d.node.getText()))

const resolve = (node) => {
  let sym = checker.getSymbolAtLocation(node)
  if (!sym) return {}
  if (sym.flags & SymbolFlags.Alias) sym = checker.getAliasedSymbol(sym)
  const h = sym.declarations[0]
  if (!h) return { sym }
  const path = String(h.path).toLowerCase()
  const decl = h.resolve(project)
  return { sym, path, decl, key: decl && keyOfNode.get(`${path}:${decl.pos}`) }
}

const isLazy = (d) => d.node.kind === K.VariableDeclaration && d.node.initializer?.getText().startsWith("lazy(")
const lazyTarget = new Map()
for (const d of decls.values())
  if (isLazy(d)) {
    const hit = [...decls.values()].filter((x) => x.name === d.name && !isLazy(x))
    if (hit.length === 1) lazyTarget.set(d.key, hit[0].key)
  }

const usage = {}
const unresolved = []
const bump = (k) => (usage[k] = (usage[k] ?? 0) + 1)
const srcPrefix = `${WEBUI}/src/`.toLowerCase()
const usedBy = new Map()
let createElementCalls = 0
for (const d of decls.values()) {
  d.renders = new Set()
  d.refs = new Set()
  walk(d.node, (n) => {
    if (n.kind === K.CallExpression && /(^|\.)createElement$/.test(n.expression.getText())) createElementCalls++
    if (n.kind === K.Identifier && n.parent !== d.node) {
      const p = n.parent
      if (p.kind !== K.PropertyAccessExpression || p.expression === n) {
        const r = resolve(n)
        if (r.key && r.key !== d.key) d.refs.add(lazyTarget.get(r.key) ?? r.key)
      }
    }
    if (n.kind !== K.JsxOpeningElement && n.kind !== K.JsxSelfClosingElement) return
    const tag = n.tagName
    const text = tag.getText()
    if (tag.kind === K.Identifier && /^[a-z]/.test(text)) return bump("html")
    const root = tag.kind === K.PropertyAccessExpression ? tag.expression : tag
    // Where the root name was imported from decides package vs local.
    let sym = checker.getSymbolAtLocation(root)
    const first = sym?.declarations[0]?.resolve(project)
    let spec
    for (let x = first; x; x = x.parent) if (x.kind === K.ImportDeclaration) spec = x.moduleSpecifier.text
    if (spec && !spec.startsWith(".")) {
      if (spec === "@chakra-ui/react") return bump("chakra")
      if (spec.startsWith("react-icons")) return bump("icons")
      return bump("otherPackage")
    }
    const r = resolve(tag)
    if (r.key) {
      const key = lazyTarget.get(r.key) ?? r.key
      d.renders.add(key)
      usedBy.set(key, (usedBy.get(key) ?? 0) + 1)
      const f = decls.get(key).file
      return bump(f.startsWith("ui/") ? "localUi" : "localOther")
    }
    unresolved.push(`${d.file}: <${text}>`)
    bump(r.path?.startsWith(srcPrefix) ? "dynamicInApp" : "unresolved")
  })
}

const comps = [...decls.values()].filter((d) => isComponent(d) && !isLazy(d))

// Page roots: every route object with a path in routes.tsx.
const routes = []
const routesSf = program.getSourceFile(`${WEBUI}/src/routes.tsx`)
walk(routesSf, (n) => {
  if (n.kind !== K.ObjectLiteralExpression) return
  const prop = (name) => n.properties.find((p) => p.name?.getText() === name)
  const path = prop("path")
  const element = prop("element")
  if (!path || !element) return
  const roots = new Set()
  const visit = (node) =>
    walk(node, (x) => {
      if (x.kind === K.JsxOpeningElement || x.kind === K.JsxSelfClosingElement) {
        const r = resolve(x.tagName)
        if (r.key) roots.add(lazyTarget.get(r.key) ?? r.key)
      }
      if (x.kind === K.Identifier && x.parent === element) {
        const r = resolve(x)
        if (r.decl?.initializer) visit(r.decl.initializer)
      }
    })
  visit(element.initializer)
  routes.push({ path: path.initializer.text, roots: [...roots] })
})

const childrenJsx = (key) => [...decls.get(key).renders]
const childrenAll = (key) => {
  const d = decls.get(key)
  const set = new Set(d.renders)
  for (const r of d.refs) if (decls.get(r).jsx) set.add(r)
  return [...set]
}
const reach = (roots, kids) => {
  const seen = new Set()
  const stack = [...roots]
  while (stack.length) {
    const k = stack.pop()
    if (seen.has(k)) continue
    seen.add(k)
    stack.push(...kids(k))
  }
  return seen
}

const label = (k) => `${decls.get(k).name} (${decls.get(k).file})`
const tree = (maxDepth, stopAtUi) => {
  const lines = []
  for (const route of routes) {
    lines.push(`## ${route.path}`)
    const seen = new Set()
    const go = (k, depth) => {
      const again = seen.has(k)
      lines.push(`${"  ".repeat(depth)}${label(k)}${again ? " ^" : ""}`)
      if (again || depth >= maxDepth) return
      seen.add(k)
      if (stopAtUi && decls.get(k).file.startsWith("ui/")) return
      for (const c of childrenJsx(k)) go(c, depth + 1)
    }
    for (const r of route.roots) go(r, 0)
  }
  return lines.join("\n") + "\n"
}

const shellRoots = comps.filter((c) => ["AppShell", "App"].includes(c.name)).map((c) => c.key)
const allRoots = [...routes.flatMap((r) => r.roots), ...shellRoots]
const reachedJsx = reach(allRoots, childrenJsx)
const reachedAll = reach(allRoots, childrenAll)
const notGallery = comps.filter((c) => !c.file.startsWith("gallery/"))

const emit = (name, text) => {
  writeFileSync(`${out}/${name}`, text)
  return { bytes: Buffer.byteLength(text), lines: text.split("\n").length - 1 }
}
const flat = (list) => list.map((c) => `${c.name} ${c.file}`).sort().join("\n") + "\n"
const sizes = {
  listAll: emit("list-all.txt", flat(notGallery)),
  listUi: emit("list-ui.txt", flat(comps.filter((c) => c.file.startsWith("ui/")))),
  listShared: emit("list-shared.txt", flat(notGallery.filter((c) => c.file.startsWith("ui/") || (usedBy.get(c.key) ?? 0) >= 2))),
  treeFull: emit("tree-full.txt", tree(99, false)),
  treeStopAtUi: emit("tree-stop-ui.txt", tree(99, true)),
  treeDepth2: emit("tree-depth2.txt", tree(2, false)),
}
const full = tree(99, false)
const perRoute = full
  .split(/^## /m)
  .filter(Boolean)
  .map((block) => ({ path: block.split("\n")[0], lines: block.trim().split("\n").length - 1, bytes: Buffer.byteLength(block) }))
  .sort((a, b) => a.bytes - b.bytes)
emit(
  "top-used.txt",
  notGallery
    .map((c) => [usedBy.get(c.key) ?? 0, label(c.key)])
    .sort((a, b) => b[0] - a[0])
    .slice(0, 30)
    .map((x) => x.join(" "))
    .join("\n") + "\n",
)
const summary = {
  perRoute: { smallest: perRoute[0], median: perRoute[perRoute.length >> 1], largest: perRoute.at(-1) },
  topUsedOutsideUi: notGallery.filter((c) => !c.file.startsWith("ui/") && (usedBy.get(c.key) ?? 0) >= 4).length,
  seconds: (Date.now() - t0) / 1000,
  files: files.length,
  tsxFiles: files.filter((f) => f.endsWith(".tsx")).length,
  components: comps.length,
  componentsNoGallery: notGallery.length,
  componentsUi: comps.filter((c) => c.file.startsWith("ui/")).length,
  componentsDesign: comps.filter((c) => c.file.startsWith("design/")).length,
  exportedNoGallery: notGallery.filter((c) => c.exported).length,
  withDocComment: notGallery.filter((c) => c.doc).length,
  usedInTwoPlaces: notGallery.filter((c) => (usedBy.get(c.key) ?? 0) >= 2).length,
  routes: routes.length,
  distinctRouteRoots: new Set(routes.flatMap((r) => r.roots)).size,
  reachedByJsx: notGallery.filter((c) => reachedJsx.has(c.key)).length,
  reachedByJsxAndRefs: notGallery.filter((c) => reachedAll.has(c.key)).length,
  lazyMapped: lazyTarget.size,
  createElementCalls,
  usage,
  sizes,
}
emit("summary.json", JSON.stringify(summary, null, 2) + "\n")
emit("unreached.txt", flat(notGallery.filter((c) => !reachedJsx.has(c.key))))
emit("unresolved.txt", unresolved.sort().join("\n") + "\n")
console.log(JSON.stringify(summary, null, 2))
api.close()
```
