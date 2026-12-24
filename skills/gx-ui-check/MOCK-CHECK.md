# Mock check

Compare a built page with the stored mock it came from. gx-implement and gx-verify-epic follow these
steps. The browser commands come from [gx-playwright-cli](../gx-playwright-cli/SKILL.md).

Follow the [Shell rules](../gx-shell-rules.md). For section text, write a file and pipe it with `gx tickets section ... -`. A mock-check sub-agent prompt carries their short block.

Never pipe `gx brief` or `gx check` into `tail`, `head` or `cut`. Do not fall back to a raw package-runner or raw `go test` run: use the matching `gx brief` verb (`gx brief -C webui vitest <paths>`, `gx brief go-test`).

## Projects without the gx fixture

Do this check first: `[ -d testutil/gxfixture ]`. If it is missing, this is not the gx repo, and the
steps below cannot work. That is not a tool failure and not a question for a person.

- Do not run the gx steps below or `testutil/mockcheck`, and do not hand-build a screenshot script.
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

## Web mocks

In a project with the gx fixture, gx runs the screen check of a web mock. Run
`gx tickets mock check <addr>` with a shell time limit of 600000 ms. It builds the web app, opens each
listed state on a fresh fixture and records a pass or a fail per part, with the pictures of a state
that differs. Never write a web `pass` or `fail` by hand: gx refuses it. The subagent and the steps
below are for terminal mocks. On a web mock use them only to look closer at a difference, and record
nothing from them. `gx mock look` records nothing and, with the gx fixture, refuses a touch state.

A state is checked when each listed part has a fresh pass or a fresh fail. A fail does not block
`finished`. An unchecked or stale state blocks it, and so does a state that failed to open. After a
web edit, run the check again.

- **A state does not open.** Fix the build. When a click is out of date (for example a renamed
  button), correct that state with `gx tickets mock clicks <addr> --mock <file> --state <s> --clicks '<json list>'`
  and check again.
- **The mock is broken or missing** (a part or state is not in it, or it has no content). Do not edit
  the stored mock. Try the click fix first, then ask with `gx tickets ask`. Its `unit:` key lets the
  Person remove the unit.
- **Differences.** Fix the build errors first. When every difference on a state has a proof, and no
  part of the state belongs to a later open ticket, repair the state:
  `gx tickets mock repair <addr> --mock <file> --state <s> --proof '<state> | <part> | <property>=<proof>'`.
  A proof is a commit on main or a written decision (`--help` lists the forms). Every part of the
  state needs a pass or a fail on this ticket, or a Person's removal of it.
- **Open differences.** Ask no question about a single difference: gx refuses it. For differences an
  Agent can still fix, an implement ticket may open one follow-on with
  `gx tickets add --parent <id> --open-differences` (at most one per chain). Otherwise finish and
  leave them for the mock review.

## Run the check in a subagent

For terminal mocks.

- Run the steps in a fresh general-purpose subagent (start a subagent, see the
  [tool names table](../gx-local-tracker.md#tool-names)), never a fork of your own session. A fork
  carries your whole context into a check that needs little of it. Use the model from
  `gx agent model worker` ([Skill conventions](../gx-local-tracker.md#skill-conventions)).
- The brief holds only what the check needs: the worktree path, the mock file path, each state with
  its width (and its `data-mock-height` when the section has one), the parts and their selectors, the
  fixture scenario, where to write PNGs, and the instruction to follow this file.
- If you are that subagent, run the steps yourself and delegate no further. With no subagent tool,
  run the steps inline.
- The subagent returns the result lines of the "Write the result lines" step, with the PNG paths and
  selectors. Record its result lines as returned: never turn an `unchecked` or `fail` into a `pass`
  you did not see.
- You stay responsible for fixing differences and for stopping any fixture the subagent left running.

## Steps

For terminal mocks, and for a closer look at a web difference.

1. Resolve the mock directory first: `mocks=$(gx tickets root)/<map-slug>/mocks`. `<map-slug>` is
   the map's bare epic slug, with no `project:` part: the output of `gx tickets epic design <ticket's epic address>`. Do it
   before any `cd`; outside a git repo `gx tickets root` fails with "not inside a git repo".
   The stored mocks are the files directly in `mocks`, never `picks`.
   Then, before the fixture starts (so before any web build), list the mock's names with
   `rg -o 'data-mock-(part|state)="[^"]+"' <mock> | sort -u` and compare them with the parts and
   states in your brief. A part or state missing from the mock: record that line as
   `<state>: unchecked part <name> is not in the mock (mock has: <names>)`, ask no question, and do
   not run the rest of the check for it. It does not block `finished`, like a
   fixture-unrenderable state.
2. Start the fixture scenario as [FIXTURE.md](FIXTURE.md) says.
   A New Design mock with several drafts (several-drafts, naming, switcher-open) uses the `drafts`
   scenario, which seeds three drafts: do not script the UI to create them.
   That includes its build step: always run `gx brief web-build` before the fixture starts. Sign in
   once with `go run ./testutil/gxfixture open <scenario|pid>` (SKILL.md section 2). Do it before the
   first `gx mock shot`. The error "is not open, please run open first" means run that command, not
   rebuild the env or start another fixture. The env of a running fixture comes from
   `go run ./testutil/gxfixture env <pid>`, never from `--env` again.
   Any edit under the webui sources after the build needs `gx brief web-build` again and a fresh
   shot of the built page before you write the result line: `mockcheck` refuses a `pass` when the
   build is older than the sources.
   Do not open the mock in the browser yourself: `gx mock shot` reads the file (step 6) and needs no server.
   `playwright-cli` blocks `file:` URLs, and the block is not to be lifted: never set
   `allowUnrestrictedFileAccess` or pass a `--config` for it. Never start `python3 -m http.server`
   yourself.
3. Run every `playwright-cli` call from inside the repo worktree. Outside a git repo it fails with
   "not inside a git repo". Never `cd $TMPDIR &&` before a call. Give `--filename` an absolute path in
   your scratchpad directory, and file-read (Read) the PNG from that same path. Pass the fixture's
   `browser_session` as `-s=<browser_session>` on every call.
4. Pick the state and the part you compare. The mock marks them:
   - Part selector: `[data-mock-state=<s>] [data-mock-part=<p>]`
   - State selector: `[data-mock-state=<s>]`

   gx-implement compares by the part selector, gx-verify-epic by the state selector.

   A mock has one of two forms, and both are valid. In a hand-written mock the state's markup sits
   inside its section. In a mock saved by `gx mock save`, the section holds an iframe whose `srcdoc`
   is the state's document: its own page at the state's width and height, so media queries fire
   there. A CSS selector does not cross into the frame. For that form the selectors above are the
   labels you write in a result line, not something to run against the file.

   Mock files have single lines of inline CSS and markup up to about 40 KB, and some embed base64
   images. A plain `rg -n` or `cat` prints whole lines and floods the context. Search a mock with
   `rg -o '.{0,80}PATTERN.{0,80}' <mock>`, or pipe the output through `cut -c1-200`. Read library
   facts from the research docs, not from the mock.
5. Locate the same thing on the built page:
   - Part: by `[data-mock-part=<p>]`, the mock's own name. Built pages carry that hook in their
     source code. If it is missing, add it there (a verify ticket never edits code), or record the
     state `fail` or `unchecked`. Never inject attributes or styles into the built page during a
     check.
   - Whole-state check (gx-verify-epic, or a mock state with no parts, such as one that shows an
     element is absent): pick any real selector of the built page. A built page with no hooks at all
     can pass only a whole-state check.
6. Shoot the mock first, because the command moves the session to its own page:
   `gx mock shot <mock> --out <dir> -s <browser_session> --state <s>`, plus `--part <p>` for a part
   check. It writes `<state>-mock.png` and `<state>-<part>-mock.png`, one image pixel per CSS pixel.
   Then go to the built page again. Resize the viewport to the state's width, and to its
   `data-mock-height` when the section has one. Screenshot the built page at device scale factor 1,
   cropped to the selector. Never take a full page at retina scale. Save one crop per part and state,
   named `<state>-<part>-built.png`.
   Then run the look helper on the built page, still open in the session:
   `gx mock look <mock> --out <dir> -s <browser_session> --state <s> --part <p>`, with one `--part`
   for each part the ticket lists. It compares each hooked part and every visible child inside it
   (a nested hooked part counts once, as its own part), paired by tag and order, with a 1px
   tolerance and exact colours and text. On both pages it holds
   endless animations at their first frame and waits until the paint has been still for 300ms.
   Beside `data-mock-sample` content it compares only the part's own text. It
   writes every row to `<dir>/look.tsv` and prints each part's 8 worst rows (missing or extra
   first, then colour, font and text, then size and spacing, then position) and a count of the
   rest. Add `--rows` to print them all. A row `<path> <property>` names the child (for example
   `p[5] color`). A `missing` row, or a `diff` row with `absent` and `present`, means a child
   exists on one page only. Every row outside tolerance in `look.tsv` is a `fail` difference,
   printed or not, unless the mock is stale (see "What wins"). A PNG `pass` is refused while a
   `look.tsv` beside its PNGs holds a non-ok row for that state. It reads no hover or focus look, no
   clipped text and no picture content: keep the by-eye read below for those.
7. File-read (Read) both PNGs and compare them side by side by eye. List each difference. A read that returns
   an empty result means the state is unchecked: do not infer the look from computed styles.
   A blank image (all one colour, or no picture came back) counts as an empty read: the state is
   `unchecked` with that reason, never `pass`.
   After the first empty read of a state, stop: record `unchecked` for that state, with no retry,
   no other crop and no recheck. Never write `pass` for a state whose PNGs you did not see.

   Broken mock: `gx mock shot` reports a part as missing, hidden or duplicated, or a mock-side image
   has no content. This replaces the blank-image reason above for the mock side. The state's line is
   `<state>: unchecked mock is broken: <part and what was seen>`. Do not retry, do not write browser
   scripts to work around it, do not edit the stored mock, and never mark it `fail` or `pass`. File
   one follow-up through the [`gx-follow-up`](../gx-follow-up/SKILL.md) skill, naming the mock
   file, state and part. A Read that returns nothing still follows the empty-read rule above.

   Include the following checks when the mock shows these details.

   - Hover and keyboard focus. Hover the matching control on the built page for a hover state.
     Use Tab or Shift+Tab to reach it for a keyboard-focus state. Capture each active state and
     compare its visible treatment with the matching mock, including any outline, highlight or tooltip.
   - Text clipped by overflow. At the mock's viewport size, compare where the text ends and wraps.
     Look for cut-off letters, hidden lines and missing or misplaced ellipses.
   - Pictures. Check that the built picture shows the same subject and crop as the mock. Report a
     wrong picture, a broken-image icon or an empty image slot on the built side as a difference.
     If the mock picture fails to render, use the broken-mock rule above.
   - Terminal (TUI) mocks. Bring the running TUI to the mocked state at the same terminal width and
     height in character cells. Compare the rendered frame with the mock by eye, including alignment,
     wrapping, clipped text and the highlighted selection or cursor.
8. A terminal fail blocks until every difference is approved. Fix each difference, or ask the Person
   about the ones to keep with `gx tickets ask`: one question per difference, with the key
   `difference:`. Apply the answer with `gx tickets mock-approve <addr> --question N`.
   Give every listed state a result line: `pass`, `fail` (with the differences) or `unchecked`
   (with the reason). A part check has one line per part of the state. A whole-state check has one
   line per state.
9. Write the result lines to a file in your scratchpad directory:
   `<state>: pass <mock.png> <built.png> | <mock selector> | <built selector>`,
   `<state>: fail <differences>` or `<state>: unchecked <reason>`. A state whose helper run printed no row
   outside tolerance may cite it instead of PNGs: `<state>: pass helper <dir>/look.tsv | <mock
   selector> | <built selector>`. Otherwise a `pass` lists the PNG paths you
   viewed and the selector of each shot. For a part, both selectors name the same
   `data-mock-part`. For a whole-state check, the mock selector is the state selector
   and the built selector is the one you shot. Run
   `go run ./testutil/mockcheck/cmd <file>` from the worktree. It prints one line per image it
   validated, so no output for a `pass` is not a pass. It refuses a `pass` whose PNGs are missing,
   tiny or do not decode, whose part names differ, or whose mock selector names no part or state. Fix
   each reported line (a state you did not see becomes `unchecked`) before you report.

## Fixture-unrenderable states

A state named under "Fixture-unrenderable states" in `webui/e2e/CATALOG.md` cannot be rendered by
design. It is not a tool failure and not a question. In an implement ticket, record it `unchecked`
under `## Spec deviations` and finish without asking. It does not block `finished`.

## What wins

- The mock wins on layout, spacing, sizes, colours and type.
- A later decision wins on behaviour.
- A difference in wording inside a `data-mock-sample` element is not a failure. Compare its layout
  and style as usual.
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

[Stop the fixture](FIXTURE.md#stop-the-fixture) when you are done, even when the check failed.
