// Prints the parts of one page of a React Router project, using the project's
// own TypeScript. Run as: node --input-type=module - <projectDir> <cwd> <route>
import { existsSync, readFileSync, realpathSync } from "node:fs"
import { createRequire } from "node:module"
import { basename, join, relative } from "node:path"
import { pathToFileURL } from "node:url"

const [projectDir, cwd, route] = process.argv.slice(2)

class Refusal extends Error {}
const refuse = (message) => {
  throw new Refusal(message)
}
const readTheCode = " Read the code instead."

async function main() {
  const require = createRequire(join(projectDir, "package.json"))
  let found
  try {
    found = require("typescript/package.json").version
  } catch {
    refuse(`no TypeScript install found from ${projectDir}.` + readTheCode)
  }
  const [major, minor] = found.split(".").map(Number)
  if (major < 7 || (major === 7 && minor < 1)) {
    refuse(`TypeScript ${found} is too old: gx ui page needs 7.1 or newer.` + readTheCode)
  }
  const load = (name) => import(pathToFileURL(require.resolve(name)).href)
  const [sync, ast, is] = await Promise.all(
    ["typescript/sync", "typescript/ast", "typescript/ast/is"].map(load),
  )

  const tsconfig = join(projectDir, "tsconfig.json")
  if (!existsSync(tsconfig)) refuse(`${projectDir} has no tsconfig.json.` + readTheCode)
  const entries = entryFiles()
  const api = new sync.API({ cwd: projectDir })
  try {
    const configs = referencedConfigs(api, tsconfig)
    const snapshot = api.createSnapshot({ openProjects: configs })
    const project = configs
      .map((config) => snapshot.getConfiguredProject(config))
      .find((p) => p && entries.some((entry) => p.program.getSourceFile(entry)))
    if (!project) {
      refuse(`no TypeScript config of ${projectDir} includes ${entries.join(", ")}.` + readTheCode)
    }
    process.stdout.write(report(project, entries, sync, ast, is))
  } finally {
    api.close()
  }
}

// The module scripts of the app's index.html.
function entryFiles() {
  const page = join(projectDir, "index.html")
  if (!existsSync(page)) refuse(`${projectDir} has no index.html to start from.` + readTheCode)
  const html = readFileSync(page, "utf8").replace(/<!--[\s\S]*?-->/g, "")
  const entries = []
  for (const [tag] of html.matchAll(/<script\b[^>]*>/g)) {
    const src = /\bsrc=["']([^"']+)["']/.exec(tag)?.[1]
    if (src && /\btype=["']module["']/.test(tag)) entries.push(join(projectDir, src))
  }
  if (!entries.length) refuse(`${page} has no module script.` + readTheCode)
  return entries
}

// root and every config it references, directly or not.
function referencedConfigs(api, root) {
  const configs = new Set()
  const add = (config) => {
    if (configs.has(config) || !existsSync(config)) return
    configs.add(config)
    for (const { path } of api.parseConfigFile(config).projectReferences ?? []) {
      add(path.endsWith(".json") ? path : join(path, "tsconfig.json"))
    }
  }
  add(root)
  return [...configs]
}

function report(project, entries, sync, ast, is) {
  const resolver = createResolver(project, sync, ast, is)
  const routes = collectRoutes(resolver, entries)
  if (!routes.size) refuse(`no routes found in ${projectDir}.` + readTheCode)
  const matched = routes.get(route)
  if (!matched) {
    const known = [...routes.keys()].sort().join("\n  ")
    refuse(`unknown route "${route}". Known patterns:\n  ${known}`)
  }
  return renderPage(resolver, matched, route)
}

const isLibrary = (path) => path.includes("/node_modules/") || path.endsWith(".d.ts")

const walk = (node, visit) => {
  if (visit(node) === false) return
  node.forEachChild((child) => void walk(child, visit))
}

const fileOf = (node) => node.getSourceFile().fileName
const keyOf = (node) => `${fileOf(node)}:${node.pos}`
const partOf = (decl) => ({
  key: keyOf(decl),
  name: decl.name?.text ?? basename(fileOf(decl)).replace(/\.[^.]+$/, ""),
  file: relative(cwd, fileOf(decl)),
  decl,
})

// Answers what the names and elements of the project stand for.
function createResolver(project, { SymbolFlags }, { SyntaxKind: Kind }, is) {
  const { checker, program } = project

  const unwrap = (node) => {
    while (
      node &&
      [
        Kind.ParenthesizedExpression,
        Kind.AsExpression,
        Kind.SatisfiesExpression,
        Kind.NonNullExpression,
      ].includes(node.kind)
    ) {
      node = node.expression
    }
    return node
  }

  const symbolOf = (id) =>
    id.parent?.kind === Kind.ShorthandPropertyAssignment && id.parent.name.pos === id.pos
      ? checker.getShorthandAssignmentValueSymbol(id.parent)
      : checker.getSymbolAtLocation(id)

  // The project's own declaration of a symbol; undefined for a library one.
  const declOfSymbol = (symbol) => {
    if (!symbol) return
    if (symbol.flags & SymbolFlags.Alias) symbol = checker.getAliasedSymbol(symbol)
    const handle = symbol.valueDeclaration ?? symbol.declarations[0]
    if (!handle || isLibrary(handle.path)) return
    return handle.resolve(project)
  }
  const declOf = (id) => declOfSymbol(symbolOf(id))

  // The name a local identifier has in the module it is imported from.
  const importedName = (id, modules) => {
    const spec = checker.getSymbolAtLocation(id)?.declarations[0]?.resolve(project)
    if (spec?.kind !== Kind.ImportSpecifier) return
    let node = spec
    while (node && node.kind !== Kind.ImportDeclaration) node = node.parent
    if (modules.includes(node?.moduleSpecifier.text)) return (spec.propertyName ?? spec.name).text
  }

  // The name of the React export a callee refers to, as `lazy` or `React.lazy`.
  const reactName = (callee) => {
    if (is.isIdentifier(callee)) return importedName(callee, ["react"])
    if (callee.kind !== Kind.PropertyAccessExpression || !is.isIdentifier(callee.expression)) return
    let node = checker.getSymbolAtLocation(callee.expression)?.declarations[0]?.resolve(project)
    if (node?.kind !== Kind.ImportClause && node?.kind !== Kind.NamespaceImport) return
    while (node && node.kind !== Kind.ImportDeclaration) node = node.parent
    if (node?.moduleSpecifier.text === "react") return callee.name.text
  }

  const isFunction = (node) =>
    node?.kind === Kind.MethodDeclaration ||
    node?.kind === Kind.ArrowFunction ||
    node?.kind === Kind.FunctionExpression ||
    node?.kind === Kind.FunctionDeclaration

  // The declarations that render when decl is used as a component.
  const components = (decl, seen = new Set()) => {
    if (!decl || seen.has(decl)) return []
    seen.add(decl)
    if (
      decl.kind === Kind.FunctionDeclaration ||
      decl.kind === Kind.ClassDeclaration ||
      decl.kind === Kind.ExportAssignment
    ) {
      return [decl]
    }
    if (decl.kind !== Kind.VariableDeclaration) return []
    const from = (expr) => {
      const node = unwrap(expr)
      if (!node) return []
      if (isFunction(node) || node.kind === Kind.TaggedTemplateExpression) return [decl]
      if (is.isIdentifier(node)) return components(declOf(node), seen)
      if (node.kind === Kind.ConditionalExpression) {
        return [...from(node.whenTrue), ...from(node.whenFalse)]
      }
      if (node.kind !== Kind.CallExpression) return []
      const react = reactName(node.expression)
      if (react === "lazy") return lazyTargets(node.arguments[0], "default", seen)
      if (react === "createContext") return []
      const arg = node.arguments[0]
      return arg && is.isIdentifier(arg) ? components(declOf(arg), seen) : [decl]
    }
    return from(decl.initializer)
  }

  // What a loader such as () => import("./x").then(({ X }) => ({ default: X }))
  // gives as `key`, where the import may sit in a local function it calls.
  const lazyTargets = (loader, key, seen) => {
    let specifier
    let value
    const findImport = (root) =>
      walk(root, (node) => {
        if (node.kind !== Kind.CallExpression) return
        if (node.expression.kind === Kind.ImportKeyword) specifier ??= node.arguments[0]
      })
    findImport(loader)
    walk(loader, (node) => {
      if (node.kind === Kind.CallExpression && is.isIdentifier(node.expression) && !specifier) {
        const callee = declOf(node.expression)
        if (callee) findImport(callee)
      }
      if (node.kind === Kind.PropertyAssignment && node.name.text === key) value = node.initializer
      if (node.kind === Kind.ShorthandPropertyAssignment && node.name.text === key) {
        value = node.name
      }
    })
    let name = key
    value = unwrap(value)
    if (value) {
      if (value.kind === Kind.PropertyAccessExpression) name = value.name.text
      else if (is.isIdentifier(value)) {
        const binding = symbolOf(value)?.valueDeclaration?.resolve(project)
        if (binding?.kind !== Kind.BindingElement) return components(declOf(value), seen)
        name = (binding.propertyName ?? binding.name).text
      } else return []
    }
    const module = specifier && checker.getSymbolAtLocation(specifier)
    if (!module) return []
    const symbol = checker.getExportsOfModule(module).find((s) => s.name === name)
    return components(declOfSymbol(symbol), seen)
  }

  // The component a route's lazy property loads; none for the object form.
  const routeLazy = (expr) => {
    let node = unwrap(expr)
    if (node && is.isIdentifier(node)) {
      const decl = declOf(node)
      node = isFunction(decl) ? decl : unwrap(decl?.initializer)
    }
    return isFunction(node) ? lazyTargets(node, "Component", new Set()) : []
  }

  const jsxTag = (node) =>
    node.kind === Kind.JsxElement
      ? node.openingElement.tagName
      : node.kind === Kind.JsxSelfClosingElement || node.kind === Kind.JsxOpeningElement
        ? node.tagName
        : undefined
  // The identifier naming a tag's component; undefined for a DOM tag.
  const tagName = (tag) => {
    if (tag?.kind === Kind.PropertyAccessExpression) return tag.name
    if (tag && is.isIdentifier(tag) && /^[A-Z]/.test(tag.text)) return tag
  }

  const hasJsx = (root) => {
    let has = false
    walk(root, (node) => {
      if (jsxTag(node) || node.kind === Kind.JsxFragment) has = true
      return !has
    })
    return has
  }

  // Every part that root renders, directly or through other declarations.
  const reach = (roots) => {
    const parts = new Map()
    const seen = new Set()
    const queue = [...roots]
    while (queue.length) {
      const root = queue.pop()
      const ids = []
      const tags = new Set()
      walk(root, (node) => {
        if (is.isTypeNode(node)) return false
        if (
          node.kind === Kind.ImportDeclaration ||
          node.kind === Kind.InterfaceDeclaration ||
          node.kind === Kind.TypeAliasDeclaration
        ) {
          return false
        }
        const tag = tagName(jsxTag(node))
        if (tag) tags.add(tag.pos)
        if (is.isIdentifier(node) && node.parent?.name?.pos !== node.pos) ids.push(node)
        // A shorthand property and a tag such as <Table.Row> are names that refer.
        if (
          is.isIdentifier(node) &&
          node.parent?.name?.pos === node.pos &&
          (node.parent.kind === Kind.ShorthandPropertyAssignment ||
            node.parent.kind === Kind.PropertyAccessExpression)
        ) {
          ids.push(node)
        }
      })
      for (const id of ids) {
        const decl = declOf(id)
        if (
          !decl ||
          ![
            Kind.FunctionDeclaration,
            Kind.ClassDeclaration,
            Kind.VariableDeclaration,
            Kind.ExportAssignment,
          ].includes(decl.kind)
        ) {
          continue
        }
        const targets = components(decl)
        for (const target of targets) {
          const part = partOf(target)
          if (tags.has(id.pos) || (/^[A-Z][a-z0-9]/.test(part.name) && hasJsx(target))) {
            parts.set(part.key, part)
          }
        }
        // A lazy constant is followed to the component it loads.
        for (const next of targets.length ? targets : [decl]) {
          if (!seen.has(keyOf(next))) {
            seen.add(keyOf(next))
            queue.push(next)
          }
        }
      }
    }
    return parts
  }

  const tagComponents = (node) => {
    const id = tagName(jsxTag(node))
    return id ? components(declOf(id)) : []
  }

  const jsxChildren = (node) =>
    (node.children ?? []).flatMap((child) => {
      if (child.kind === Kind.JsxFragment) return jsxChildren(child)
      return jsxTag(child) ? [child] : []
    })

  // The page components of a route's element. A wrapper (an element around one
  // part, or a component of the router's own file) is looked through.
  const pagesOf = (expr, routerFile) => {
    const node = unwrap(expr)
    if (!node) return []
    if (is.isIdentifier(node)) return pagesOf(declOf(node)?.initializer, routerFile)
    if (node.kind === Kind.ConditionalExpression) {
      return [...pagesOf(node.whenTrue, routerFile), ...pagesOf(node.whenFalse, routerFile)]
    }
    if (!jsxTag(node) && node.kind !== Kind.JsxFragment) return []
    const own = tagComponents(node)
    const kids = jsxChildren(node)
    if (!own.length) return kids.flatMap((kid) => pagesOf(kid, routerFile))
    const projectKids = kids.filter((kid) => tagComponents(kid).length)
    if (projectKids.length === 1) return pagesOf(projectKids[0], routerFile)
    return own.flatMap((decl) => unwrapComponent(decl, routerFile, new Set()))
  }

  const unwrapComponent = (decl, routerFile, seen) => {
    seen.add(keyOf(decl))
    if (fileOf(decl) !== routerFile) return [decl]
    const inner = new Map()
    walk(decl, (node) => {
      for (const target of tagComponents(node)) {
        if (!seen.has(keyOf(target))) inner.set(keyOf(target), target)
      }
    })
    if (inner.size !== 1) return [decl]
    return unwrapComponent([...inner.values()][0], routerFile, seen)
  }

  return {
    program,
    Kind,
    is,
    unwrap,
    isFunction,
    jsxTag,
    declOf,
    importedName,
    components,
    routeLazy,
    reach,
    pagesOf,
  }
}

// A memory router is a test double wherever the app has a real one, so a later
// pass runs only when the ones before it found no route.
const routerPasses = [
  { factories: ["createBrowserRouter", "createHashRouter"], readsTags: true },
  { factories: ["createMemoryRouter", "createStaticRouter"], readsTags: false },
]

// The routes of the app, by pattern.
function collectRoutes(resolver, entries) {
  const { program, Kind, is, unwrap, isFunction, jsxTag, declOf, importedName } = resolver
  const routes = new Map()

  const returned = (fn) => {
    if (fn.body.kind !== Kind.Block) return [fn.body]
    const found = []
    walk(fn.body, (node) => {
      if (isFunction(node)) return false
      if (node.kind === Kind.ReturnStatement && node.expression) found.push(node.expression)
    })
    return found
  }

  const constant = (expr) => {
    const node = unwrap(expr)
    if (!node) return
    if (is.isIdentifier(node)) return constant(declOf(node)?.initializer)
    return node.text
  }

  const reactRouter = ["react-router", "react-router-dom"]
  // "Route" or "Routes" for a route tag of React Router.
  const routerTag = (node) => {
    const tag = jsxTag(node)
    if (tag && is.isIdentifier(tag)) return importedName(tag, reactRouter)
  }

  // layouts are the parent routes that render around the ones in expr.
  const collect = (expr, prefix, seen, layouts) => {
    const node = unwrap(expr)
    if (!node) return
    const into = (next) => collect(next, prefix, seen, layouts)
    if (node.kind === Kind.ArrayLiteralExpression) {
      node.elements.forEach(into)
    } else if (node.kind === Kind.SpreadElement || node.kind === Kind.JsxExpression) {
      into(node.expression)
    } else if (node.kind === Kind.ConditionalExpression) {
      into(node.whenTrue)
      into(node.whenFalse)
    } else if (node.kind === Kind.BinaryExpression) {
      into(node.right)
    } else if (node.kind === Kind.JsxFragment) {
      node.children.forEach(into)
    } else if (routerTag(node) === "Routes") {
      node.children?.forEach(into)
    } else if (routerTag(node) === "Route") {
      const props = new Map()
      for (const p of (node.openingElement ?? node).attributes.properties) {
        if (p.kind !== Kind.JsxAttribute) continue
        const value = p.initializer
        props.set(p.name.text, value?.kind === Kind.JsxExpression ? value.expression : (value ?? p))
      }
      addRoute(props, fileOf(node), prefix, layouts, (pattern, around) => {
        for (const child of node.children ?? []) collect(child, pattern, seen, around)
      })
    } else if (node.kind === Kind.ObjectLiteralExpression) {
      const props = new Map()
      for (const p of node.properties) {
        if (p.kind === Kind.PropertyAssignment) props.set(p.name.text, p.initializer)
        if (p.kind === Kind.MethodDeclaration) props.set(p.name.text, p)
        if (p.kind === Kind.ShorthandPropertyAssignment) props.set(p.name.text, p.name)
      }
      addRoute(props, fileOf(node), prefix, layouts, (pattern, around) =>
        collect(props.get("children"), pattern, seen, around),
      )
    } else if (is.isIdentifier(node) || node.kind === Kind.CallExpression) {
      const call = node.kind === Kind.CallExpression
      const id = call ? node.expression : node
      if (!is.isIdentifier(id)) return
      if (call && importedName(id, reactRouter) === "createRoutesFromElements") {
        return into(node.arguments[0])
      }
      const decl = declOf(id)
      if (!decl || seen.has(keyOf(decl))) return
      const inside = new Set(seen).add(keyOf(decl))
      if (!call) return collect(decl.initializer, prefix, inside, layouts)
      const fn = isFunction(decl) ? decl : unwrap(decl.initializer)
      if (isFunction(fn)) {
        for (const value of returned(fn)) collect(value, prefix, inside, layouts)
      }
    }
  }

  const addRoute = (props, file, prefix, layouts, children) => {
    const written = props.get("path")
    const path = constant(written)
    let pattern = prefix
    // A wrong list of patterns is worse than none, whatever route was asked for.
    if (written && path === undefined && written.getText() !== "undefined") {
      refuse(
        `cannot evaluate the route path ${written.getText()} in ${relative(cwd, file)}.` +
          readTheCode,
      )
    }
    if (path !== undefined) {
      pattern = path.startsWith("/") ? path : `${prefix.replace(/\/$/, "")}/${path}`
    }
    const element = props.get("element")
    const component = props.get("Component")
    // React Router takes a written element or Component over what lazy loads.
    const lazy = element || component ? undefined : props.get("lazy")
    const renders = element || component || lazy
    const own = { element, component, lazy, file, pattern: pattern || "/" }
    const before = routes.get(pattern || "/")?.length ?? 0
    children(pattern, renders ? [...layouts, own] : layouts)
    const found = routes.get(pattern || "/") ?? []
    // A child at the same pattern (an index route) is the page, and this is its layout.
    if (renders && (path !== undefined || props.has("index")) && found.length === before) {
      routes.set(pattern || "/", [...found, { ...own, layouts }])
    }
  }

  // Only what the entry imports is part of the app: tests, galleries and dead files are not.
  const reached = new Map()
  const queue = [...entries]
  while (queue.length) {
    const path = queue.pop()
    if (reached.has(path) || isLibrary(path)) continue
    const source = program.getSourceFile(path)
    if (!source) continue
    reached.set(path, source)
    walk(source, (node) => {
      let specifier
      if (node.kind === Kind.ImportDeclaration) {
        if (node.importClause?.phaseModifier !== Kind.TypeKeyword) specifier = node.moduleSpecifier
      } else if (node.kind === Kind.ExportDeclaration) {
        if (!node.isTypeOnly) specifier = node.moduleSpecifier
      } else if (node.kind === Kind.CallExpression) {
        if (node.expression.kind === Kind.ImportKeyword) specifier = node.arguments[0]
      }
      if (specifier?.kind !== Kind.StringLiteral) return
      const resolved = program.getResolvedModuleFromModuleSpecifier(specifier, path)
      if (resolved?.resolvedFileName) queue.push(resolved.resolvedFileName)
    })
  }

  const sources = [...reached.values()]
  for (const { factories, readsTags } of routerPasses) {
    // A file with only a <Routes> tag names no factory.
    const names = readsTags ? [...factories, "Routes"] : factories
    for (const source of sources) {
      if (!names.some((name) => source.text.includes(name))) continue
      walk(source, (node) => {
        if (readsTags && routerTag(node) === "Routes") {
          collect(node, "", new Set(), [])
          return false
        }
        if (node.kind !== Kind.CallExpression || !is.isIdentifier(node.expression)) return
        if (factories.includes(importedName(node.expression, reactRouter))) {
          collect(node.arguments[0], "", new Set(), [])
        }
      })
    }
    if (routes.size) break
  }
  return routes
}

// The components the routes render, and the parts inside them.
function rendered(resolver, list) {
  const { is, declOf, components, routeLazy, reach, pagesOf } = resolver
  const own = new Map()
  const roots = []
  for (const { element, component, lazy, file, pattern } of list) {
    let found = []
    if (lazy) {
      found = routeLazy(lazy)
      if (!found.length) {
        const where = relative(cwd, file)
        refuse(`cannot follow the lazy route "${pattern}" in ${where}.` + readTheCode)
      }
      roots.push(...found)
    } else if (element) {
      roots.push(element)
      found = pagesOf(element, file)
    } else if (is.isIdentifier(component)) {
      found = components(declOf(component))
      roots.push(component)
    }
    for (const decl of found) own.set(keyOf(decl), partOf(decl))
  }
  const parts = reach(roots)
  for (const key of own.keys()) parts.delete(key)
  const sorted = [...parts.values()].sort(
    (a, b) => a.name.localeCompare(b.name) || a.file.localeCompare(b.file),
  )
  return { own: [...own.values()], parts: sorted }
}

const partLines = (parts, indent) => [
  indent + (parts.length ? "parts:" : "parts: none"),
  ...parts.map((part) => `${indent}  ${part.name}  ${part.file}`),
]

// The text for a route: its page, then the layouts around it.
function renderPage(resolver, matched, route) {
  const page = rendered(resolver, matched)
  const lines = [`route ${route}`]
  for (const own of page.own) lines.push(`page ${own.name}  ${own.file}`)
  if (!page.own.length) lines.push("page: no component of this project")
  lines.push(...partLines(page.parts, ""))

  const layouts = matched.flatMap((match) => match.layouts)
  if (!layouts.length) return [...lines, "frame: none"].join("\n") + "\n"
  const frame = rendered(resolver, layouts)
  lines.push("frame:")
  for (const own of frame.own) lines.push(`  layout ${own.name}  ${own.file}`)
  if (!frame.own.length) lines.push("  layout: no component of this project")
  lines.push(...partLines(frame.parts, "  "))
  return lines.join("\n") + "\n"
}

main().catch((error) => {
  const message =
    error instanceof Refusal
      ? error.message
      : `cannot read the project at ${realpathSync(projectDir)}: ${error.stack ?? error}.` +
        readTheCode
  process.stderr.write(message + "\n")
  process.exitCode = 1
})
