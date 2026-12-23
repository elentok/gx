# TypeScript 7.1 upgrade and one page's structure (gx:better-mocks2/17)

Read and run at gx commit `aabcc7574`, on 2026-12-23, with Node 24.22.2 and pnpm 12.8.1. All paths are
repo-relative.

## Short answer

- **The upgrade is safe and small.** Change `typescript` from `^7.0.2` to `^7.1.2` in
  `webui/package.json` and update `webui/pnpm-lock.yaml`. No other change is needed.
- Type check, web build and web tests all pass after it. There were no failures.
- 7.1 is a stable release, not a preview. The registry's `latest` tag is `7.1.2`.
- Printing the parts of one page takes about **0.2 to 0.3 s** for gx, and about 0.15 s for
  `telegram-downloader`.
- The same script reads the `<Route>` tag pages of `telegram-downloader`. That project is still on
  7.0.2, so it must take the same upgrade before a command using its own TypeScript can read it.

## Which versions exist

From `pnpm view typescript dist-tags time`:

| Version | Published | Tag |
| --- | --- | --- |
| 7.0.2 | 2026-07-08 | (gx today) |
| 7.1.0-beta | 2026-10-20 | `beta` |
| 7.1.1-rc | 2026-12-04 | `rc` |
| 7.1.2 | 2026-12-17 | `latest` |
| 7.2.0-dev.20261217.1 | 2026-12-17 | `next` |

The [7.1 announcement](https://devblogs.microsoft.com/typescript/announcing-typescript-7-1/) calls
the release "officially stable". It adds `typescript/sync` and `typescript/async`. It does not mark
them experimental (only `typescript/wasm`), and it says the API documentation is still out for
review. It names two behaviour changes: new DOM types in `lib.d.ts`, and stricter checks of
distributive type parameters. Neither causes an error in gx.

## Upgrade results

Same worktree, before and after `pnpm add -D typescript@^7.1.2`.

| Step | Command | 7.0.2 | 7.1.2 |
| --- | --- | --- | --- |
| Type check (`src`, `e2e`, `vite.config.ts`) | `gx brief -C webui tsc` | pass, 2.6 s | pass, 2.2 s |
| Web build | `pnpm run build` | pass | pass |
| Web tests | `gx brief -C webui vitest --maxWorkers=2` | pass, 6716 tests, 3m23s | pass, 6716 tests, 3m18s |
| Guard triggered by `webui/package.json` | `gx brief go-test ./playwrightguard` | not run | pass, 30 tests |

- The diff is one line in `package.json` and the TypeScript entries in the lockfile.
- The build printed the same warnings both times. The chunk file names I compared are the same,
  as expected: Vite does not compile with `tsc`.
- No code in the repo imports the TypeScript API, so no script breaks.
- Not run: the Playwright flows (`make web-e2e`) and a full `gx check`. CI runs both.

## Page structure script

A throwaway script (full text under [Probe commands](#probe-commands)) does what
`gx ui page <route>` would do:

1. Loads the TypeScript of the web folder it is given, and stops with a clear message when
   `typescript/sync` is missing.
2. Opens `tsconfig.json` with `api.createSnapshot`.
3. Finds routes written as route objects and as `<Route>` tags, joining nested paths.
4. Follows the JSX tags of the page's element, through `lazy(() => import(...))`, into local
   components. Package components are listed by package.

### Time for one page

Five runs each, whole `node` process, warm file cache, load average about 3 to 4.

| Page | Components | Output | Wall time |
| --- | --- | --- | --- |
| gx `/backlog` | 22 | 26 lines, 1.1 KB | 0.21 to 0.28 s |
| gx `/d/*` (largest) | 183 | 270 lines, 15 KB | 0.25 to 0.26 s |
| `telegram-downloader` `/me` | 10 | 18 lines, 0.6 KB | 0.12 to 0.15 s |

Most of the time is opening the project (80 to 190 ms). Finding routes and building the tree each
take under 60 ms. I did not measure a run with a cold disk cache.

### Coverage

- gx: all 41 app routes are found. All give a tree except `/settings/agents`, which is only a
  redirect (`<Navigate>`).
- gx: it also finds 2 routes that are not app pages (`/` in `agents/agentChatTestKit.tsx`, `/*` in
  `gallery/registry.tsx`), so it lists 43.
- `telegram-downloader`: all 7 `<Route>` tags in `webui/src/App.tsx` are found, and all give a tree.

Sample output, gx `/backlog` (shortened):

```text
# /backlog (object route in routes.tsx), 22 local components
BacklogPage (backlog/BacklogPage.tsx)
  DetailPage (page/DetailPage.tsx)
    PageContainer (ui/PageContainer.tsx)
  PageHeader (page/PageHeader.tsx)
    ...
  StartDialog (backlog/BacklogPage.tsx)
    BottomSheet (ui/modal/BottomSheet.tsx)
      ...
    Button (ui/button/Button.tsx) ^
from @chakra-ui/react: Box, Heading, Image, Spinner, Text, VisuallyHidden
```

### `telegram-downloader`

- With its own TypeScript (7.0.2) the script stops: `typescript/sync` is not exported there.
- With TypeScript 7.1.2 taken from the gx worktree (`TS_DIR`), it reads the project in place. Its
  React Router and Chakra come from its own `node_modules`.
- `tsc --noEmit` 7.1.2 on its `webui/tsconfig.json` passes. Its working tree had uncommitted work, so
  this is a hint, not a result for its `main`. Its build and tests were not run.
- Nothing was written there. `git status --porcelain` was the same before and after.

## What the real command must still handle

Seen or expected gaps in the probe. None blocks the upgrade.

- **Extra routes** (seen): skip test kits and dev-only pages. The correct fix is to look only at files
  reachable from the app's entry (`index.html`), not to skip files by name. Not tried.
- **Project references** (expected, not tested): a Vite template with `"files": []` and
  `references` in `tsconfig.json` would load no source files. The command must follow the references.
- **The API did change between 7.0 and 7.1**: the script of `gx:better-mocks2/12` used
  `updateSnapshot`, which is private in 7.1. A test that runs the command on real source should guard
  it, and a failure should say which TypeScript version it found.
- **Layout wrappers** are not part of a page's tree (gx `AppShell`, the `TabBar` of
  `telegram-downloader`). Decide if the command prints them.
- **What static reading cannot see** stays as `gx:better-mocks2/12` says: components passed as
  values, JSX built by hooks, and which state or device shows a part.

## Recommendation

1. **Upgrade gx's web app to `typescript` `^7.1.2` in its own small ticket**, before the ticket that
   builds the page command. It is one line plus the lockfile.
2. Build the command on `typescript/sync`, as `gx:better-mocks2/13` decided. Speed is no concern:
   run it on demand and keep no cache or server.
3. Require 7.1 or newer from the project. For an older one, print the clear message and let the Agent
   read the code. Upgrade `telegram-downloader` when the Person wants the command there.

No workaround is needed: no version pin, no second TypeScript install, no preview release.

## Claims

All gx claims read at `aabcc7574`. `telegram-downloader` read at `02809bf` plus its uncommitted work.

| # | Claim | Proof |
| --- | --- | --- |
| 1 | gx's web app is on TypeScript `^7.0.2`, locked at 7.0.2 | `webui/package.json`, `webui/pnpm-lock.yaml` |
| 2 | 7.1.2 is the stable `latest` release | `pnpm view typescript dist-tags time`; the 7.1 announcement |
| 3 | Type check, build and tests pass on 7.1.2 with no code change | Probe commands, steps 1 and 2 |
| 4 | The type check covers `src`, `e2e` and `vite.config.ts` | `webui/tsconfig.json` |
| 5 | No repo code imports the TypeScript API | `rg` for `typescript/(unstable\|sync\|async)`, `from "typescript"`, `node_modules/typescript`: no match |
| 6 | 7.1 exports `typescript/sync` and `typescript/ast`; `updateSnapshot` is private | installed `typescript/package.json` `exports`; `dist/api/sync/api.d.ts` |
| 7 | 7.0.2 does not export `typescript/sync` | probe run on `telegram-downloader` (`ERR_PACKAGE_PATH_NOT_EXPORTED`) |
| 8 | gx writes its pages as route objects in `webui/src/routes.tsx` | the file, `pageRoutes`; probe `--list` |
| 9 | `telegram-downloader` writes its pages as `<Route>` tags and is on TypeScript `^7.0.2` | its `webui/src/App.tsx`, `webui/package.json` |
| 10 | One page prints in 0.12 to 0.28 s | Probe commands, step 4 |

## Probe commands

`$WT` is a gx checkout at `aabcc7574` (a throwaway worktree). `$PROBE` is an empty folder. `$TD` is
the `telegram-downloader` checkout. The package change is throwaway: it was not committed.

```sh
# 1. Baseline on 7.0.2
cd "$WT/webui"
pnpm view typescript dist-tags time --json
pnpm install --frozen-lockfile
cd "$WT" && gx brief -C webui tsc
cd "$WT/webui" && pnpm run build
cd "$WT" && gx brief -C webui vitest --maxWorkers=2

# 2. Upgrade and repeat
cd "$WT/webui" && pnpm add -D typescript@^7.1.2
cd "$WT" && gx brief -C webui tsc
cd "$WT/webui" && pnpm run build
cd "$WT" && gx brief -C webui vitest --maxWorkers=2
gx brief go-test ./playwrightguard

# 3. Page script (save the code below as $PROBE/page.mjs)
node "$PROBE/page.mjs" "$WT/webui" --list
node "$PROBE/page.mjs" "$WT/webui" --all
node "$PROBE/page.mjs" "$WT/webui" /backlog
node "$PROBE/page.mjs" "$TD/webui" /me                      # fails: 7.0.2
TS_DIR="$WT/webui" node "$PROBE/page.mjs" "$TD/webui" --list
TS_DIR="$WT/webui" node "$PROBE/page.mjs" "$TD/webui" --all
TS_DIR="$WT/webui" node "$PROBE/page.mjs" "$TD/webui" /me
node "$WT/webui/node_modules/typescript/bin/tsc" -p "$TD/webui/tsconfig.json" --noEmit

# 4. Timing (zsh or bash)
cd "$PROBE"
for r in /backlog '/d/*'; do for i in 1 2 3 4 5; do /usr/bin/time -p node page.mjs "$WT/webui" "$r" >/dev/null; done; done
for i in 1 2 3 4 5; do TS_DIR="$WT/webui" /usr/bin/time -p node page.mjs "$TD/webui" /me >/dev/null; done
```

`page.mjs`:

```js
// Throwaway probe: node page.mjs <web dir> <route pattern | --list | --all>
// TS_DIR=<dir with node_modules/typescript> overrides the project's own TypeScript.
import { createRequire } from "node:module"
import { readFileSync, realpathSync } from "node:fs"
import { join, relative } from "node:path"
import { pathToFileURL } from "node:url"

const t0 = performance.now()
const root = realpathSync(process.argv[2])
const wanted = process.argv[3]
const req = createRequire(join(process.env.TS_DIR ?? root, "package.json"))
const version = req("typescript/package.json").version
let sync, ast
try {
  sync = await import(pathToFileURL(req.resolve("typescript/sync")).href)
  ast = await import(pathToFileURL(req.resolve("typescript/ast")).href)
} catch (e) {
  console.error(`cannot read this project: TypeScript ${version} has no typescript/sync (need 7.1+): ${e.code}`)
  process.exit(2)
}
const { API, SymbolFlags } = sync
const { SyntaxKind: K } = ast
const marks = [["import", performance.now()]]

const api = new API({ cwd: root })
const config = join(root, "tsconfig.json")
const project = api.createSnapshot({ openProjects: [config] }).getConfiguredProject(config)
const { program, checker } = project
const names = program.getSourceFileNames()
marks.push(["open project", performance.now()])

const walk = (node, fn) => {
  fn(node)
  node.forEachChild((c) => {
    walk(c, fn)
  })
}
const isJsxTag = (n) => n.kind === K.JsxOpeningElement || n.kind === K.JsxSelfClosingElement
const rel = (f) => relative(join(root, "src"), f)
const lower = root.toLowerCase()

// Symbol of a node, following import aliases, to its first declaration.
const declOf = (sym) => {
  if (!sym) return {}
  if (sym.flags & SymbolFlags.Alias) sym = checker.getAliasedSymbol(sym)
  const h = sym.declarations[0]
  if (!h) return {}
  const path = String(h.path)
  const pkg = path.match(/.*\/node_modules\/((?:@[^/]+\/)?[^/]+)/)?.[1]
  if (pkg) return { pkg }
  return { decl: h.resolve(project), path }
}
const nameNode = (tag) => (tag.kind === K.PropertyAccessExpression ? tag.name : tag)

// Find the routes, in both React Router styles.
const routes = []
const join2 = (base, p) => (p.startsWith("/") ? p : `${base.replace(/\/$/, "")}/${p}`)
const attr = (el, name) => el.attributes.properties.find((a) => a.name?.getText() === name)
const routeFiles = names.filter(
  (f) =>
    f.toLowerCase().startsWith(lower + "/") &&
    !f.includes("/node_modules/") &&
    !/\.(test|testutil|d)\.tsx?$/.test(f) &&
    readFileSync(f, "utf8").includes("react-router"),
)
const isRouterImport = (tag) => {
  const sym = checker.getSymbolAtLocation(tag)
  const spec = sym?.declarations[0]?.resolve(project)
  for (let x = spec; x; x = x.parent)
    if (x.kind === K.ImportDeclaration)
      return /^react-router(-dom)?$/.test(x.moduleSpecifier.text) && (spec.propertyName ?? spec.name).text === "Route"
  return false
}
for (const file of routeFiles) {
  const sf = program.getSourceFile(file)
  const visit = (n, base) => {
    let next = base
    if (n.kind === K.ObjectLiteralExpression) {
      const prop = (name) => n.properties.find((p) => p.name?.getText() === name)
      const path = prop("path")?.initializer
      const element = prop("element")?.initializer
      if (path?.kind === K.StringLiteral) next = join2(base, path.text)
      if (element && (path || prop("index"))) routes.push({ path: next || "/", element, file, style: "object" })
    }
    const opening = n.kind === K.JsxElement ? n.openingElement : n.kind === K.JsxSelfClosingElement ? n : undefined
    if (opening && attr(opening, "element") && isRouterImport(opening.tagName)) {
      const path = attr(opening, "path")?.initializer
      if (path?.kind === K.StringLiteral) next = join2(base, path.text)
      const element = attr(opening, "element").initializer?.expression
      if (element) routes.push({ path: next || "/", element, file, style: "tag" })
    } else if (opening && attr(opening, "path") && isRouterImport(opening.tagName)) {
      const path = attr(opening, "path").initializer
      if (path?.kind === K.StringLiteral) next = join2(base, path.text)
    }
    n.forEachChild((c) => {
      visit(c, next)
    })
  }
  visit(sf, "")
}
marks.push(["find routes", performance.now()])

// lazy(() => import("x").then(({ N }) => ({ default: N }))) -> the declaration of N in x.
const lazyDecl = (decl) => {
  const init = decl.initializer
  if (init?.kind !== K.CallExpression || !/(^|\.)lazy$/.test(init.expression.getText())) return decl
  let spec, name
  const look = (node, depth) =>
    walk(node, (x) => {
      if (x.kind === K.CallExpression && x.expression.kind === K.ImportKeyword) spec = x.arguments[0]
      else if (x.kind === K.PropertyAssignment && x.name.getText() === "default") name = x.initializer.getText()
      else if (!spec && depth < 3 && x.kind === K.CallExpression && x.expression.kind === K.Identifier) {
        const d = declOf(checker.getSymbolAtLocation(x.expression)).decl
        if (d?.initializer) look(d.initializer, depth + 1)
      }
    })
  look(init, 0)
  const target = spec && checker.getSymbolAtLocation(spec)
  if (!target) return decl
  const exp = checker.getExportsOfModule(target).find((s) => s.name === (name ?? "default"))
  return declOf(exp).decl ?? decl
}

const external = new Map()
const cache = new Map()
// The local parts a JSX subtree (or a component declaration) renders, in source order.
const parts = (node) => {
  const tags = []
  walk(node, (n) => {
    if (!isJsxTag(n)) return
    const tag = n.tagName
    if (tag.kind === K.Identifier && /^[a-z]/.test(tag.getText())) return
    tags.push(tag)
  })
  if (!tags.length) return []
  const symbols = checker.getSymbolAtLocation(tags.map(nameNode))
  const out = new Map()
  tags.forEach((tag, i) => {
    const text = tag.getText()
    let { decl, path, pkg } = declOf(symbols[i])
    if (pkg) {
      if (!external.has(pkg)) external.set(pkg, new Set())
      external.get(pkg).add(text)
      return
    }
    if (!decl) return out.set(text, { label: `<${text}> (not resolved)` })
    if (decl.kind === K.Parameter || decl.kind === K.BindingElement)
      return out.set(text, { label: `<${text}> (passed in at run time)` })
    const real = lazyDecl(decl)
    if (real !== decl) path = real.getSourceFile().fileName
    const file = rel(real.getSourceFile().fileName)
    const label = `${real.name?.getText() ?? text} (${file})`
    out.set(label, { label, decl: real })
  })
  return [...out.values()]
}

const printTree = (roots) => {
  const lines = []
  const seen = new Set()
  const go = (part, depth) => {
    const again = part.decl && seen.has(part.label)
    lines.push(`${"  ".repeat(depth)}${part.label}${again ? " ^" : ""}`)
    if (!part.decl || again) return
    seen.add(part.label)
    if (!cache.has(part.label)) cache.set(part.label, parts(part.decl))
    for (const c of cache.get(part.label)) go(c, depth + 1)
  }
  for (const r of roots) go(r, 0)
  return { lines, count: seen.size }
}

let status = 0
if (wanted === "--list") {
  for (const r of routes) console.log(`${r.path}\t${r.style}\t${rel(r.file)}`)
  console.log(`${routes.length} routes`)
} else if (wanted === "--all") {
  let empty = 0
  for (const r of routes) {
    let el = r.element
    if (el.kind === K.Identifier) el = declOf(checker.getSymbolAtLocation(el)).decl?.initializer ?? el
    const { lines, count } = printTree(parts(el))
    if (!count) empty++
    console.log(`${r.path}\tcomponents=${count}\tlines=${lines.length}\tbytes=${lines.join("\n").length}`)
  }
  console.log(`${routes.length} routes, ${empty} with no local component`)
} else {
  const found = routes.filter((r) => r.path === wanted)
  if (!found.length) {
    console.error(`no route ${wanted}`)
    status = 1
  }
  for (const r of found) {
    let el = r.element
    if (el.kind === K.Identifier) el = declOf(checker.getSymbolAtLocation(el)).decl?.initializer ?? el
    const { lines, count } = printTree(parts(el))
    console.log(`# ${r.path} (${r.style} route in ${rel(r.file)}), ${count} local components`)
    console.log(lines.join("\n"))
  }
  for (const [pkg, tags] of external) console.log(`from ${pkg}: ${[...tags].sort().join(", ")}`)
}
marks.push(["print", performance.now()])
api.close()
let last = t0
const phases = marks.map(([name, at]) => {
  const s = `${name} ${Math.round(at - last)}ms`
  last = at
  return s
})
console.error(`typescript ${version}; ${names.length} files, ${routeFiles.length} scanned for routes; ${phases.join(", ")}; total ${Math.round(performance.now() - t0)}ms`)
process.exitCode = status
```
