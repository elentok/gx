# Mock check

Compare a built page with the stored mock it came from. gx-implement and gx-verify-epic follow this
file. The browser commands come from [gx-playwright-cli](../gx-playwright-cli/SKILL.md).

Follow the [Shell rules](../gx-shell-rules.md). For section text, write a file and pipe it with `gx tickets section ... -`. A mock-check sub-agent prompt carries their short block.

Never pipe `gx brief` or `gx check` into `tail`, `head` or `cut`. Do not fall back to a raw package-runner or raw `go test` run: use the matching `gx brief` verb (`gx brief -C webui vitest <paths>`, `gx brief go-test`).

## Projects without the gx fixture

Do this check first: `[ -d testutil/gxfixture ]`. If it is missing, this is not the gx repo, and the
gx mock check steps cannot work. That is not a tool failure and not a question for a person.

- Do not run the gx mock check steps or `testutil/mockcheck`, and do not hand-build a screenshot script.
- If the project has a dev server in its `package.json` scripts, start it as a background shell
  call. Use `pnpm run <script>`, never `npx`. Drive it with `playwright-cli`, screenshot each listed
  part (viewport width of its state, device scale factor 1, cropped), and read the PNGs. There is no
  mock to compare against, because only the fixture serves mock files. Compare with the ticket's
  description instead. Stop the dev server when you are done.
- Never write `pass`: nothing was compared with a mock.
- An implement ticket reports each state `skipped: no gx fixture` plus what you saw. That does not
  block `finished`.
- A verify ticket records nothing for a Mock state. `gx tickets mock add` exits 1 with "no gx
  fixture", and gx skips the `Mock states:` units. Report each state as
  `skipped: no gx fixture` plus what you saw in your summary, then finish. `--mock-label` is no
  longer used.
- The project's own e2e suite is not a mock check. It stays in gx-verify.

## Run it yourself

- Run the mock check yourself (a fresh subagent is fine). Never ask a person whether to skip it,
  and never skip it for budget or time. An unchecked state blocks `finished`, unless a mock check
  rule says otherwise.
- Do not write "not run" or "no browser session" under `## Spec deviations` before you tried the
  setup steps (`gxfixture start`, `gx mock shot`).
- For a re-check after a fix, send a follow-up message to the same sub-agent when the harness can.
  A fresh one rebuilds everything.

## Open the built page

These hold whenever you open the built page yourself.

- Open the page the ticket names in its `page (<state>): <page name>` line, and do the click it names.
  With no page line, pick the page by name from the fixture's `pages` ([FIXTURE.md](FIXTURE.md)).
  Never loop over session ids.
- Before the first check, confirm that each listed part has its `data-mock-part` hook in the web
  sources. An implement ticket adds a missing one before the check starts; a verify ticket never
  edits code.
- After opening a page, wait for the part (or state) selector to be visible before any shot or look:
  `playwright-cli run-code "async page => await page.locator('<selector>').waitFor()"`.

## Web mocks

In a project with the gx fixture, gx runs the screen check of a web mock. Run
`gx tickets mock check <addr>` with a shell time limit of 600000 ms. It builds the web app, opens each
listed state on a fresh fixture and records a pass or a fail per part, with the pictures of a state
that differs. Never write a web `pass` or `fail` by hand: gx refuses it. `gx mock look` records
nothing and, with the gx fixture, refuses a touch state.

A state is checked when each listed part has a fresh pass, a fresh fail, or a fresh `unchecked`
because the mock cannot show it. A fail does not block `finished`. Any other unchecked result blocks
it, and so does a stale one or a state that failed to open. After a web edit, run the check again.

- **A state does not open.** Fix the build. When a click is out of date (for example a renamed
  button), correct that state with `gx tickets mock clicks <addr> --mock <file> --state <s> --clicks '<json list>'`
  and check again. Beside selectors and `hold:<text>`, the list takes `press:<key>`, `type:<text>` and
  `fail:<text>`.
- **Two rendered parts have one name** (`two rendered parts are named "<name>"`). This is a build
  error, also when the ticket does not list the name. Give each rendered part its own name in the
  source and run the check again. The first element keeps the plain name; the sidebar rows add `--2`,
  `--3` to later ones.
- **The mock cannot show a part** (the stored mock lacks it, hides it or shows it twice). Ask nothing
  about a part the mock cannot show: do not edit the stored mock, and finish. The check records the
  part `unchecked` and the mock review settles it.
- **A whole screen is not in the mock.** The mock has no such state at all; a missing part of a
  screen is not this case. Do not edit the stored mock. Ask with `gx tickets ask`. Its `unit:` key
  lets the Person remove the unit.
- **Differences.** Fix the build errors first. When every difference on a state has a proof, and no
  part of the state belongs to a later open ticket or unfinished epic, repair the state:
  `gx tickets mock repair <addr> --mock <file> --state <s> --proof '<state> | <part> | <property>=<proof>'`.
  A proof is a commit on main or a written decision (`--help` lists the forms). The repair compares
  the whole state, also the parts the ticket does not list. Run the repair with a shell time limit
  of 600000 ms. A refused run lists the differences that still need a proof, so give them in the
  next run. A proof that can never count is refused before the build, and that refusal lists no
  differences. The repair refuses:
  - a state the ticket does not check;
  - a state that cannot be run or does not open;
  - a state with no difference;
  - a part the mock hides or doubles, unless the Person removed it;
  - a part that a later open ticket or unfinished epic builds.
- **Open differences.** Ask no question about a single difference: gx refuses it. For differences an
  Agent can still fix, an implement ticket may open one follow-on with
  `gx tickets add --parent <id> --open-differences` (at most one per chain). Otherwise finish and
  leave them for the mock review.

## Terminal mocks

A terminal mock is checked by hand: follow [MOCK-TERMINAL.md](MOCK-TERMINAL.md).

## Fixture-unrenderable states

A state named under "Fixture-unrenderable states" in `webui/e2e/CATALOG.md` cannot be rendered by
design. It is not a tool failure and not a question. In an implement ticket, record it `unchecked`
under `## Spec deviations` and finish without asking. It does not block `finished`.

## What wins

- The mock wins on layout, spacing, sizes, colours and type.
- A later decision wins on behaviour.
- A difference in wording inside a `data-mock-sample` element is not a failure. Compare its layout
  and style as usual.
- A part inside a `data-mock-live` element (on either side) shows content that follows the clock.
  Check that it is there, and its outer position, size and style. Its text and what it holds are not
  compared.
- A time length, a clock time and a date are not compared.
- In a background image's address, the scheme, host, port and `session=` value are not compared.
- A relative age (`36s ago`, `2h 5m ago`) matches any other age, and an element that differs only by
  age keeps its height check but not its width. The words around it still compare.
- Measure, do not judge by eye. `gx mock look` records the mock's and the built page's box size,
  padding, gap, font size and colour for each part and each child inside it. A difference of more
  than 1px, or any different colour, label text style or icon, is a `fail`. Two runs must give the
  same verdict for the same numbers.
- A stale mock is the one exception. If a later commit deliberately changed the layout (name the
  commit and its message in the result line), the difference is `fail` with `stale mock: <commit>`,
  so the commit can serve as the proof of a repair. Never match the mock by undoing a deliberate
  change.

## Phone states

A saved phone state is its own page at the phone width, so media queries fire there. A hand-written
one is a fixed-width box, where they do not. Either way, compare it with the built page at that
viewport width, not at the desktop width.
