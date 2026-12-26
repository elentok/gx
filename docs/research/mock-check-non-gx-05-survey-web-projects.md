# Survey of web projects in the gx store (mock-check-non-gx/05)

Read-only survey. No server was started, nothing installed, no repo edited. Registered projects come from `/Users/david/.local/share/gx/tickets/*/project.json` (`repo` field).

## Scope

- Skipped by the brief: `gx`, `scratch`, `scratchpad`.
- No web front end: `blf` (Go CLI), `dfl` (Go CLI), `coloring` (Python, PSD/PNG tool), `dotfiles` (only `core/nvim/snippets/package.json`).
- `calendar` (`/Users/david/dev/calendar/package.json`): an Obsidian plugin. Svelte 5 built by esbuild (`esbuild.config.mjs`, `manifest.json`). `dev` = `node esbuild.config.mjs dev`, `build` = `tsc --noEmit && node esbuild.config.mjs build`. It has no URL and no page, so a mock check does not apply.
- `newsletter` (`/Users/david/dev/newsletter`): no front end build. `src/server.ts` is a plain Node static file server (`serve` script, `tsx src/server.ts`, port 8484 hard-coded, `0.0.0.0`) that serves rendered HTML issues from a data dir (`src/server.ts:7,63`). `mocks/*.html` are hand-written HTML. No bundler, no build output folder.
- The `orchestrator-daemon-*` folders have no `project.json` at the top level; ignored.

Two projects have a real bundled web page: `gx-website` and `telegram-downloader`. Both use Vite 7.

## gx-website

- Repo: `/Users/david/dev/gx-website`. Preact + `@preact/preset-vite`, Vite 7, TypeScript, pnpm (`package.json`, `vite.config.ts`).
- Scripts (`package.json`):
  - `dev` = `vite`. Port is not set in config, so the Vite default 5173 applies (source: Vite docs, `server.port`, below). Config sets `server.allowedHosts: ['mini.elentok.com']`.
  - `build` = `tsc && vite build`. Output is the Vite default `dist` (no `build.outDir` in config; `.gitignore` lists `dist`). Preact prerender is on (`prerender: { enabled: true, renderTarget: '#app' }`), so the build also writes static HTML.
  - `preview` = `vite preview`. Vite default port 4173, serves `dist`.
  - `shots` = `node scripts/shots.mjs`, `deploy` = `pnpm build && wrangler pages deploy dist --project-name=gx`.
- Source: `index.html`, `src/` (`index.tsx` imports about 14 CSS files from `src/styles/`), `public/` for static assets.
- Needs: no backend, login or seed data. The page is a static landing site. The README says no gx checkout is needed to develop or build. The `shots` script is the only part that starts a gx fixture, and it is not part of build or deploy.
- Ports printed: not read from a run (no server started). Defaults from Vite docs.

## telegram-downloader (minitube)

- Repo: `/Users/david/dev/telegram-downloader`. The web app lives in the `webui/` subfolder: React 19 + Chakra UI 3 + React Router, Vite 7, `@vitejs/plugin-react`, pnpm (`webui/package.json`, `webui/vite.config.ts`).
- Scripts (`webui/package.json`):
  - `dev` = `vite`, port 5173 default, host forced to `127.0.0.1`. The dev server proxies `/api` to `https://localhost:7843` with `secure: false` (`vite.config.ts` lines 16 to 20).
  - `build` = `tsc --noEmit && vite build`. Output `webui/dist` (default `dist` under `webui/`). Rollup inputs: `index.html` and `src/offline/sw.ts`; the service worker is written as `sw.js` at the output root.
  - There is no `preview` script. `pnpm exec vite preview` would serve `dist` (default port 4173). The config sets the `/api` proxy only under `server.proxy`; whether preview reuses it was not verified (see Preview note).
  - `e2e` = `playwright test -c e2e/playwright.config.ts`. `e2e/global-setup.ts` runs `pnpm run build` in `webui`, then builds a Go fixture binary (`go build -o <bin> ./cmd/fixture`) that embeds `webui/dist`; every flow starts its own fixture server.
- Production serve: the Go binary embeds `webui/dist` (`webui/webui.go`, `//go:embed all:dist`). If `dist/index.html` is missing it serves `placeholder/` instead. The top-level `Makefile` target `web-build` runs `cd webui && pnpm install --frozen-lockfile && pnpm run build` and then `touch webui/dist/.gitkeep`. The server listens on `:7843` over HTTPS by default (README).
- Source: `webui/index.html`, `webui/src/` (screens, ui, offline). Output: `webui/dist` (ignored in `.gitignore` except `.gitkeep`).
- Needs: yes, a backend and a login. The app calls `/api/...` (docs/api.md) and has a sign-in screen (`src/screens/SignIn.tsx`, e2e `signin.e2e.ts`). The dev server only proxies to a running Go server on 7843; without it the pages show errors or the sign-in screen. States need seed data (videos, accounts, submissions), which the Go fixture provides for e2e (`webui/e2e/fixture.ts`, `cmd/fixture`). A mock check for this project would have to run the Go fixture, not only a static serve of `dist`.
- Preview note: `vite preview` serves only `dist`. Whether it proxies `/api` was not checked in a primary source (unconfirmed). Without a proxy, a preview page cannot reach the backend on 7843 except through the Go binary itself, which serves the embedded `dist` and the API on one origin.

## Shapes seen (for the settings design)

| | gx-website | telegram-downloader |
|---|---|---|
| Web root | repo root | `webui/` subfolder |
| Dev script / port | `pnpm dev` / 5173 | `pnpm run dev` (in `webui`) / 5173 |
| Build script | `pnpm build` | `pnpm run build` (in `webui`) |
| Preview script | `pnpm preview` / 4173 | none |
| Source folders | `src`, `public`, `index.html` | `webui/src`, `webui/index.html` |
| Output | `dist` | `webui/dist` |
| Backend needed | no | yes (Go server, login, seed data) |

Takeaways for the settings shape:

- The web root is not always the repo root, so a `cwd` or `webRoot` field is needed.
- Preview script is not guaranteed; a way to serve a folder directly (static server of `outDir`) or a custom start command is needed.
- Ports are not in the package scripts; they come from Vite defaults, so settings need a declared URL or port, or a way to read the printed URL.
- A project with a backend needs a start command for that backend plus seed data. Projects can opt out of static serving.

## Dev output vs built output

Yes, they can differ in ways a screenshot shows.

- Dev (Vite): CSS imports are injected at runtime through `<style>` tags. Source: Vite docs, Features, CSS: "Importing `.css` files will inject its content to the page via a `<style>` tag with HMR support." (https://vite.dev/guide/features.html)
- Build (Vite): CSS used by async chunks is extracted into separate files and loaded by `<link>` tags; "you can disable CSS code splitting by setting `build.cssCodeSplit` to `false`." (same page)
- Dev serves source on demand over native ESM; build bundles with Rollup, "bundling is still necessary" for production. (https://vite.dev/guide/why.html)
- The docs fetched do not state anything about CSS order in either mode, so a CSS order difference is not confirmed by a Vite primary source here. The injected-vs-extracted difference is the documented one.
- Both projects have effects that make this real: `gx-website` imports about 14 global CSS files from `src/index.tsx` and prerenders at build (`prerender.enabled: true`), so its built HTML is static and the dev page is client rendered. `telegram-downloader` adds a service worker as a second Rollup input that exists only in the build output.
- Recommendation: the mock check should screenshot the built output (build, then serve the output folder or run preview), not the dev server.

Ports: Vite `server.port` default 5173 and `preview.port` default 4173 (https://vite.dev/config/server-options.html, https://vite.dev/config/preview-options.html). Build default `outDir` is `dist` (https://vite.dev/guide/cli.html).

## Probe commands

Read-only commands only.

```sh
rg -N '"repo"' /Users/david/.local/share/gx/tickets --glob project.json --max-depth 2
fd -H -d 3 -t f '^(package.json|vite.config.*|astro.config.*|next.config.*|svelte.config.*|index.html)$' <repo paths> -E node_modules -E .git
```

Then each `package.json`, `vite.config.ts`, `Makefile`, `webui.go`, `e2e/playwright.config.ts` and `e2e/global-setup.ts` was read with the Read tool. Vite docs pages were fetched from vite.dev (guide/features, guide/why, guide/cli, config/server-options, config/preview-options).

## Gaps

- No dev server was run, so the URL each prints is the Vite default, not observed. Vite may pick the next port if 5173 is taken (`server.port` docs).
- `preview.proxy` inheritance from `server.proxy` was not checked in a primary source.
- No `.gx/config.json` exists today in any surveyed repo; each has only `.gx/checks.json` (`gx-website`, `telegram-downloader`, `calendar`, `blf`, `dfl`, `coloring`, `newsletter`).
- No gx tool misbehaved; nothing filed.
