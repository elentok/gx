# UI Prototype

Generate **several radically different UI variations** on a single route, switchable from a floating bottom bar. The user flips between variants in the browser, picks one (or steals bits from each), then throws the rest away.

If the question is about logic/state rather than what something looks like, this is the wrong branch. Use [LOGIC.md](LOGIC.md).

[MOCK.md](MOCK.md) is the guide for how a UI mock must look.

## When this is the right shape

- "What should this page look like?"
- "I want to see a few options for this dashboard before committing."
- "Try a different layout for the settings screen."
- Any time the user would otherwise spend a day picking between three vague mockups in their head.

## Two sub-shapes: strongly prefer sub-shape A

A UI prototype is much easier to judge when it's **butting up against the rest of the app**: real header, real sidebar, real data, real density. A throwaway route on its own is a vacuum: every variant looks fine in isolation. Default to sub-shape A whenever there's a plausible existing page to host the variants. Only reach for sub-shape B if the prototype genuinely has no nearby home.

### Sub-shape A: adjustment to an existing page (preferred)

The route already exists. Variants are rendered **on the same route**, gated by a `?variant=` URL search param. The existing data fetching, params, and auth all stay. Only the rendering swaps. This is the default; pick it unless there's a specific reason not to.

If the prototype is for something that doesn't yet have a page but *would naturally live inside one* (a new section of the dashboard, a new card on the settings screen, a new step in an existing flow), it's still sub-shape A. Mount the variants inside the host page.

### Sub-shape B: a new page (last resort)

Only use this when the thing being prototyped genuinely has no existing page to live inside (e.g. an entirely new top-level surface, or a flow that can't be embedded anywhere sensible).

Create a **throwaway route** following whatever routing convention the project already uses. Don't invent a new top-level structure. Name it so it's obviously a prototype (e.g. include the word `prototype` in the path or filename). Same `?variant=` pattern.

Before committing to sub-shape B, sanity-check: is there really no existing page this could be embedded in? An empty route hides design problems that a populated one would expose.

In both sub-shapes the floating bottom bar is identical.

## Process

### 1. State the question and pick N

Default to **3 variants**. More than 5 stops being radically different and starts being noise, so cap there.

Write down the plan in one line, in the prototype's location or a top-of-file comment:

> "Three variants of the settings page, switchable via `?variant=`, on the existing `/settings` route."

This works whether the user is here to push back or not.

### 2. Generate radically different variants

Draft each variant. Hold each one to:

- The page's purpose and the data it has access to.
- The project's component library / styling system (TailwindCSS, shadcn, MUI, plain CSS, whatever).
- A clear exported component name, e.g. `VariantA`, `VariantB`, `VariantC`.

Variants must be **structurally different**: different layout, different information hierarchy, different primary affordance, not just different colours. Three slightly-tweaked card grids isn't a UI prototype, it's wallpaper. If two drafts come out too similar, redo one with explicit "do not use a card grid" guidance.

### 3. Wire them together

In gx, the route mounts the existing `PrototypeSwitcher`. Other projects create the switcher from `switcher-snippet.html`. In-app routes use `?variant=` in every project; `#v=` is only for a standalone file.

Create a single switcher component on the route:

```tsx
// pseudo-code, adapt to the project's framework
const variant = searchParams.get('variant') ?? 'A';
return (
  <>
    {variant === 'A' && <VariantA {...data} />}
    {variant === 'B' && <VariantB {...data} />}
    {variant === 'C' && <VariantC {...data} />}
    <PrototypeSwitcher variants={[
      { key: 'A', name: 'Dense list' },
      { key: 'B', name: 'Cards' },
      { key: 'C', name: 'Table' },
    ]} />
  </>
);
```

For sub-shape A (existing page): keep all the existing data fetching above the switcher; only the rendered subtree changes per variant.

For sub-shape B (new page): the throwaway route under `/prototype/<name>` mounts the same switcher.

### 4. Build the floating switcher

How the switcher looks and behaves is specified in [MOCK.md](MOCK.md); do not keep a second spec here. In short, it is a fixed bar at the bottom-centre with three pieces:

- **Left arrow**: cycles to the previous variant (wraps around).
- **Variant label**: shows the current variant key and, if the variant exports a name, that name too. e.g. `B of 3` over `Sidebar layout`.
- **Right arrow**: cycles forward (wraps around).

Behaviour:

- Clicking an arrow updates the URL search param so the variant is shareable and reload-stable. Replace the history entry, never push one, so one Back leaves the prototype. Use the framework's router, e.g. `router.replace` on Next or `navigate(url, { replace: true })` on React Router.
- Keyboard: `←` and `→` arrow keys also cycle. Don't intercept arrow keys when an `<input>`, `<textarea>`, or `[contenteditable]` is focused.
- Visually distinct from the page (e.g. high-contrast pill, subtle shadow) so it's obviously not part of the design being evaluated.
- Hidden in production builds: gate on `process.env.NODE_ENV !== 'production'` or an equivalent check, so a stray prototype merge can't ship the bar to users.

Put the switcher in a single shared component so both sub-shapes can reuse it. Locate it wherever shared UI lives in the project.

### 5. Hand it over

Surface the URL (and the `?variant=` keys). The user will flip through whenever they get to it. The interesting feedback is usually **"I want the header from B with the sidebar from C"**, which is the actual design they want. For a mock you saved as a file, give the person a `gx files url <path>` link; never start an HTTP server. When a map ticket has several versions, build the [pick file](#pick-file) before the card.

When the prototype resolves a map ticket (a `gx-design` run), end the turn with one approval card per mock, as a `gx-grilling` round: a `❓ **Q1**` card with a `gx-question` block, after the link, as the last thing in the turn. Plain prose ("Is B the right pick?") raises no card and the session is not marked Actionable.

- The card lists the small choices the Agent made. The mock shows the same choices.
- With one layout it is a `type: yes-no` card. With several layouts it is a `type: options` card with one option per layout: one answer picks the layout and approves the mock. `recommended` is the option `id`.
- An answer that approves and asks for a fix is an approval. Apply the fix, store the mock ([step 5a](#5a-store-the-approved-mock)) and go on, with no new card.
- An answer that does not approve gets a new card. Store nothing before an approval.
- When the Agent changed something the Person did not ask for, the card says what changed and why.

#### Named states and controls

Before the approval card of a UI mock (saved from a route or hand-written), list every state and
control named in:

- the prototype ticket's Question;
- the choices the card will list;
- the earlier map decisions about the same surface, including a control that one width has (a desktop
  panel) and another width of that surface (a phone sheet) needs.

Check each item against the mock itself, at each width, not from memory. Add a missing item to the
mock before the card. When the Agent leaves one out, the card says so and why. Leaving out something
the Person asked for stays a question ([asking rules](../gx-design/asking.md#when-to-ask)).

#### Pick file

One stored file with a version switcher, where the Person compares the versions. Its link still works after a computer restart.

- Store it at `<root>/<map-slug>/mocks/picks/<NN>-<slug>-<round>.html`, with `<root>`, `<map-slug>` and `<NN>-<slug>` as in [step 5a](#5a-store-the-approved-mock). `<round>` is a number from 1.
- A new round writes a new file. No pick file is overwritten or deleted while the map exists.
- From a route: follow the steps in [From a route](#from-a-route) and run `gx mock save <states.json> --out <pick file> --switcher`. Each state then also takes `variant` and `variant_label` (`gx mock save --help`).
- A standalone mock file with its own switcher takes the same folder and name.
- Before the card, open the pick file under the [hosted page limits](MOCK.md#check-a-page-under-the-hosted-limits) with a mobile device profile, and check that it loads and the switcher works.
- Give the Person a `gx files url <pick file>` link.

### 5a. Store the approved mock

Applies to a UI prototype that resolves a map ticket. The session that resolves the ticket runs this step after the approval, with any requested fix applied first, and just before it records the Resolution. LOGIC.md and TUI mocks have no such step.

- Store the mock at `<root>/<map-slug>/mocks/<NN>-<slug>.html`. `<root>` is `gx tickets root`; `<map-slug>` is the map's bare epic slug, with no `project:` part; `<NN>-<slug>` is the prototype ticket. Never store it in the repo or the `-impl` branch.
- Keep only the approved rows and states. The stored mock holds only the chosen version and no switcher: save it without `--switcher`.
- Before the Resolution is recorded, check that every state and control the draft Resolution names, "Decided by default" items included, is in the stored mock. For a missing one, remove the promise from the Resolution, or add the item to the mock and send a new approval card. Never store a changed look without approval.
- Before storing, confirm the mock follows [MOCK.md](MOCK.md). When `[ -d testutil/gxfixture ]`, also run `go run ./testutil/mocklint/cmd <file>...` on the stored files. In other projects the design rubric check is the only enforcement.
- Write the comparison pairs (or the source-only note) and the helper output into the ticket's Resolution. The one block the helper exempts is `<style data-mock-inlined>`.
#### From a standalone file

Copy the approved rows and states from the mock file into a new standalone file, unchanged in look.

#### From a route

Store the approved variant of the in-repo `?variant=` route with `gx mock save`, in every project. Do not write your own save script or frame handling.

Bring the prototype branch up to date with main before every save, and once more when the tickets are created. A look saved on an old branch shows what main already replaced.

1. Mark the parts in the route's own code (see below).
2. Open a playwright-cli session, and run this and every later command from the same directory. In a project without the gx fixture, open it on the running app and sign in if the app needs it. For the browser and config, see [Open parameters](../gx-playwright-cli/SKILL.md#open-parameters).
3. Write the state list to a JSON file, one entry per approved state (the fields are below).
4. Run `gx mock save <states.json> --out <mock.html> [--shots <dir>] [-s <session>]`.

The state list fields depend on the project. Each entry takes `name`, `width`, optionally `height` (default 800) and `clicks` (Playwright selectors, clicked in order), and:

- **With the gx fixture** (`testutil/gxfixture` on main): `scenario` (the fixture scenario) and `page` (a fixture page name or a route). `url` is refused. Optional: `build_clicks` (opens the state in the built app; default `clicks`), `highlight`, and `size_reason`, which is required for a size other than 390x844, 744x1133 or 1280x800.
- **Without it**: `url`, on the running app.

With the gx fixture, `clicks` and `build_clicks` also take `press:<key>` (a key or combination, named as Playwright names keys, such as `press:Meta+e`), `type:<text>` (typed into the focused element), `hold:<text>` (requests with that text in their URL are never answered) and `fail:<text>` (they fail). The `url` form takes selectors only. For a state that needs a hover or a scroll position, or typed text in the `url` form, make the prototype route render it from its URL, or write the state by hand.

**Scenarios.** The saved look uses fixture data only ([MOCK.md](MOCK.md#data)). Write a missing scenario on the prototype branch, and name the first build ticket that copies it. Tickets that check those screens are blocked by that ticket. When today's app cannot serve the scenario's data, throwaway server code on the prototype branch may serve it in the planned shape. The build copies the scenario only, never that code.

A variant route made for a design map never folds into main, so step 6's fold does not apply to it. It stays on the throwaway branch; the stored mock and that branch are the outputs.

#### Mark up the stored file

A mock state is one `<section>`: one name at one width. State names are unique within the file.

- `gx mock save` writes the sections itself, each holding the state's page in an iframe. Do not wrap or edit them.
- In a hand-written mock, wrap each approved state in a `<section>` with `data-mock-state="<name>"` and `data-mock-width="<px>"`, drawn inside a box of that width.
- Mark each part with `data-mock-part="<kebab-name>"` in the mock's source: the route's code, or the hand-written file. A part name is unique within its state, and the same part keeps the same name in every state.
- The Resolution links the stored file.
- The stored file is the approved mock until a map ticket approves a change.
- A ticket that replaces an earlier approved look says so in its Resolution and deletes the old file. The save at ticket creation is different: it keeps the old file ([gx-design](../gx-design/SKILL.md#keeping-the-mock-current)).

#### Render check

The render check runs in every web project. It is required before the Resolution.

- A saved mock: `gx mock save` takes the images itself and prints their paths.
- A hand-written mock: after you store and mark up the file, open a playwright-cli session and run `gx mock shot <mock.html> --out <dir> [-s <session>]`.
- View each PNG and state the result per state in the Resolution.
- A command failure or a blank image means the mock is not stored yet. Fix the route or the hand-written file (for example, give a collapsed container a real height) and run the command again.

### 6. Capture the answer and clean up

Once a variant has won, capture the answer (which variant and why), then capture the prototype the way the [SKILL](SKILL.md) describes. Fold the winner into the real code and move the rest onto the throwaway branch, not into main.
- **In gx** the switcher stays and only the variants are dropped, in both sub-shapes. `PrototypeSwitcher` is shared UI.
  - **Sub-shape A**: fold the winner into the existing page; drop the losing variants from main.
  - **Sub-shape B**: promote the winning variant to a real route; drop the throwaway route and the losing variants from main.
- **In other projects** the switcher is dropped too, unless the project keeps a permanent one.

The full set of variants is the primary source, so it goes on the throwaway branch, not the bin, since variant components and the switcher left in the main branch rot fast and confuse the next reader.

## Anti-patterns

- **Variants that differ only in colour or copy.** That's a tweak, not a prototype. Real variants disagree about structure.
- **Sharing too much code between variants.** A shared `<Header>` is fine; a shared `<Layout>` defeats the point. Each variant should be free to throw out the layout.
- **Wiring variants to real mutations.** Read-only prototypes are fine. If a variant needs to mutate, point it at a stub: the question is "what should this look like", not "does the backend work".
- **Promoting the prototype directly to production.** The variant code was written under prototype constraints (no tests, minimal error handling). Rewrite it properly when you fold it in.
