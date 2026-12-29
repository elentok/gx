# gx web UI

React and Chakra app embedded in the gx binary. `make web-dev` serves it with a canned snapshot.
`make web-test` runs the tests.

## Adding a component

1. Create a folder `src/ui/<name>/` with `<Name>.tsx` and `<Name>.test.tsx`.
2. Style with theme tokens only. Raw colors and font names belong in `src/ui/theme.ts`;
   `src/ui/raw-style.test.ts` fails the build otherwise.
3. Take a `tone` prop (see `src/ui/tone.ts`) for color. Do not import snapshot types. Pass plain props.
4. Add an entry to `src/gallery/registry.tsx` with one case per tone and per state.
   Open it at `/gallery.html` in `make web-dev`. The gallery is not part of the production build.
   A helper component file shown through another component gets no entry: add it to the
   `primitiveFiles` filter in `src/gallery/registry.test.tsx` with a comment naming that component.
5. Write a render test with `renderThemed` from `src/ui/render.tsx`. Cover each tone and each state.
6. Add a row to `sharedParts` in `src/gallery/catalog.ts` for each component you export from
   `src/ui` or `src/page`, and name its gallery entry there. A gallery entry for a part outside
   these folders goes in `featureParts`. `src/gallery/catalog.test.tsx` fails otherwise.

## Adding a page

A page that shows server data must repaint from the last copy after a reload. iOS Safari drops a
tab that sat in the background, and without a cache the reload shows a blank page or spinner
until the fetch lands.

1. Read the first state with `readPageCache(key, id)` from `src/pageCache.ts` and save every fresh
   result with `writePageCache(key, value, id)`. `id` is the address a detail page shows; it keeps
   one entry per key, so storage stays small.
2. For a detail page, call `useDetail` with a `cacheKey`. The list pages use `useEpicList` as the example.
3. Keep fetching on mount. The cached copy is only the first paint, so the page never trusts it.
4. `src/test-setup.ts` clears `sessionStorage` after each test.
5. While a page has no data yet, show `Spinner` from `src/ui/spinner/Spinner.tsx` with a label such
   as "Loading epics". It centers itself both ways. Do not draw skeleton placeholders.

## Adding a web route

Register a new route in every place below, then run the guarding tests before `gx check`:

1. The route itself, in `pageRoutes` in `src/routes.tsx`.
2. Its pattern and name in `ROUTE_NAMES` in `src/routeNames.ts`. The test
   `every page route pattern has a known route name` (`src/routes.test.tsx`) fails otherwise.
3. For a new name only, the expected name list in that same test.
4. A readiness case in `READY_WIRING` in `src/useFetched.test.ts`. The test
   `every normalized route has a readiness case` fails otherwise.
5. A row in `rows` in `src/pageHeaders.test.tsx`. The test `every page route pattern has a row`
   fails otherwise.
6. For a new name only, `webPerfRoutes` in `server/web/webperf.go`. The test
   `the server accepts every route name` (`src/routes.test.tsx`) fails otherwise, and the server
   drops the page's performance samples.

```sh
gx brief -C webui vitest src/routes.test.tsx src/useFetched.test.ts src/pageHeaders.test.tsx
```

No test forces these, but a page usually needs them: an href constant (`src/hrefs.ts`), a title kind
(`PageTitle` in `src/page/title.ts`) and a sidebar entry (`src/shell/SidebarFooter.tsx`).

A new server route behind the page has its own list: "Adding a server route" in `.ai/index.md`.

## Testing a Chakra menu

Chakra v3 menus run on zag-js. Don't read zag sources in `node_modules`; the recipe is short.

- Open the menu with `fireEvent.click` on its trigger, then `await findByRole("menuitem...")`.
- A menu item's click handler runs on a later tick. Assert the callback inside `waitFor`, never
  right after `fireEvent.click`. A direct `expect(spy).toHaveBeenCalled()` fails with 0 calls.
- `src/test-setup.ts` already stubs `ResizeObserver` (jsdom has none; the popper needs it). Don't
  add another stub.
- Example: `src/ui/top-bar/TopBar.test.tsx` (the AFK menu item).
