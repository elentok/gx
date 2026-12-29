# Terminal mock check

The subagent and the steps for checking a terminal mock. Read [MOCK-CHECK.md](MOCK-CHECK.md) first: its
shell rules, its no-gx-fixture check, "What wins", phone states and fixture-unrenderable states apply
here too.

## Run the check in a subagent

- Run the steps in a fresh general-purpose subagent (start a subagent, see the
  [tool names table](../gx-local-tracker.md#tool-names)), never a fork of your own session. A fork
  carries your whole context into a check that needs little of it. Use the model from
  `gx agent model worker` ([Skill conventions](../gx-local-tracker.md#skill-conventions)).
- The brief holds only what the check needs: the worktree path, the mock file path, each state with
  its width (and its `data-mock-height` when the section has one), the parts and their selectors, the
  fixture scenario, the page line of each state, where to write PNGs, the instruction to follow this file and
  [MOCK-CHECK.md](MOCK-CHECK.md), and the shell rules short block below.
- If you are that subagent, run the steps yourself and delegate no further. With no subagent tool,
  run the steps inline.
- The subagent returns the result lines of the "Write the result lines" step, with the PNG paths and
  selectors. Record its result lines as returned: never turn an `unchecked` or `fail` into a `pass`
  you did not see.
- You stay responsible for fixing differences and for stopping any fixture the subagent left running,
  with `gxfixture stop` ([Stop the fixture](FIXTURE.md#stop-the-fixture)).
- Do not edit UI files (webui sources, CSS, markup) while a mock check runs. The implement agent waits
  for the subagent to return. Never run the check in the background while you keep editing.
- Style the built page from the mock's CSS before the first check, so the first run does not fail every
  part on an unstyled page.
- Re-run the check after the last UI edit. A result from before a later edit is stale and never counts
  as checked.

The shell rules short block, copied from [gx-shell-rules.md](../gx-shell-rules.md); paste it into the
brief as is:

```text
Shell rules (the guard hook refuses these calls):
- Never pipe `gx brief` or `gx check` into `tail`, `head` or `cut`, and never add `2>&1 |`. Run it alone: it already prints the result and the log path. For more, read the log path or use `gx brief log --grep`.
- Never write a file through the shell: no `cat > f <<EOF`, `cat >> f <<EOF`, `sed -i`, `python3 - <<EOF`. Use Edit or Write; write a scratch file or ticket body first, then use it.
- Always give `rg` an explicit path (`rg PATTERN .`), also after a pipe. A bare `rg` reads stdin and hangs.
- Run `gx config show` to see the gx config; never read the config file.
```

## Steps

1. Resolve the mock directory first: `mocks=$(gx tickets root)/<map-slug>/mocks`. `<map-slug>` is
   the map's bare epic slug, with no `project:` part: the output of `gx tickets epic design <ticket's epic address>`. Do it
   before any `cd`; outside a git repo `gx tickets root` fails with "not inside a git repo".
   The stored mocks are the files directly in `mocks`, never `picks`.
   Then, before the fixture starts (`start` can build the web UI), list the mock's names with
   `rg -o 'data-mock-(part|state)="[^"]+"' <mock> | sort -u` and compare them with the parts and
   states in your brief. Do not run the rest of the check for anything that is not there.
   - A part missing from the mock: record that line as
     `<state>: unchecked part <name> is not in the mock (mock has: <names>)` and ask no question. It
     is a part the mock cannot show ([below](#a-part-the-mock-cannot-show)).
   - A state missing from the mock: do not record it and do not mark it. Ask with `gx tickets ask`
     and a `unit: "<state>"` key, as "A whole screen is not in the mock" in
     [MOCK-CHECK.md](MOCK-CHECK.md) says. A subagent does not ask: it returns the missing state, and
     the session that records the results asks.
2. Start the fixture scenario as [FIXTURE.md](FIXTURE.md) says, with `gxfixture start`. Every run of
   these steps starts it with `--stable-root`: `go run ./testutil/gxfixture start --stable-root <scenario>`.
   - Take no shots from a fixture running without the flag (for example one a verify ticket started
     for CLI checks). Stop it if nothing else needs it, and start one with the flag.
   - Only one such fixture runs per machine. A second one waits and says so on stderr, with nothing
     on stdout until then. A wait is not a failure, so do not start another.
   - [Stop the fixture](FIXTURE.md#stop-the-fixture) as soon as the shots and the look run are done,
     before you fix differences. Also stop it before `gx tickets mock check`, `gx tickets mock repair`
     ([Web mocks](MOCK-CHECK.md#web-mocks)) or `gx mock save`: each starts its own stable-root fixture
     and would wait for yours until its time limit ends.

   A New Design mock with several drafts (several-drafts, naming, switcher-open) uses the `drafts`
   scenario, which seeds three drafts: do not script the UI to create them. Sign in once with
   `go run ./testutil/gxfixture open <scenario|pid>` ([SKILL.md](SKILL.md) section 2). Do it before
   the first `gx mock shot`. The error "is not open, please run open first" means run that command,
   not start another fixture.
   Any edit under the webui sources after `start` needs a stop and a new `start`, which rebuilds the
   stale UI, and a fresh shot of the built page before you write the result line: `mockcheck` refuses
   a `pass` when the build is older than the sources.
   Do not open the mock in the browser yourself: `gx mock shot` reads the file (step 6) and needs no server.
   `playwright-cli` blocks `file:` URLs, and the block is not to be lifted: never set
   `allowUnrestrictedFileAccess` or pass a `--config` for it. Never start `python3 -m http.server`
   yourself.
3. Run every `playwright-cli` call from inside the repo worktree. Outside a git repo it fails with
   "not inside a git repo". Never `cd $TMPDIR &&` before a call. Give `--filename` an absolute path in
   your scratchpad directory, and file-read (Read) the PNG from that same path. Run a script file with
   `--raw` before `run-code`. Pass the fixture's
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
6. Shoot the mock:
   `gx mock shot <mock> --out <dir> -s <browser_session> --state <s>`, plus `--part <p>` for a part
   check. It writes `<state>-mock.png` and `<state>-<part>-mock.png`, one image pixel per CSS pixel.
   Then, on the built page, resize the viewport to the state's width, and to its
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
   rest. The file keeps the rows of states that earlier runs into `<dir>` compared. Running a state
   again replaces its rows; with `--part` it replaces only those parts' rows and marks the state as
   filtered. Add `--rows` to print them all. A row `<path> <property>` names the child (for example
   `p[5] color`). A `missing` row, or a `diff` row with `absent` and `present`, means a child
   exists on one page only. Every row outside tolerance in `look.tsv` is a `fail` difference,
   printed or not, unless the mock is stale (see [What wins](MOCK-CHECK.md#what-wins)). A PNG `pass`
   is refused while a `look.tsv` beside its PNGs holds a non-ok row for that state. It reads no hover
   or focus look, no clipped text and no picture content: keep the by-eye read below for those.
7. File-read (Read) both PNGs and compare them side by side by eye. List each difference. A read that returns
   an empty result means the state is unchecked: do not infer the look from computed styles.
   A blank image (all one colour, or no picture came back) counts as an empty read: the state is
   `unchecked` with that reason, never `pass`.
   After the first empty read of a state, stop: record `unchecked` for that state, with no retry,
   no other crop and no recheck. Never write `pass` for a state whose PNGs you did not see.

   Broken mock: `gx mock shot` reports a part as missing, hidden or duplicated, or a mock-side image
   has no content. This replaces the blank-image reason above for the mock side. The state's line is
   `<state>: unchecked mock is broken: <part and what was seen>`. Do not retry, do not write browser
   scripts to work around it, do not edit the stored mock, and never mark it `fail` or `pass`. It is
   a part the mock cannot show ([below](#a-part-the-mock-cannot-show)). A Read that returns nothing
   still follows the empty-read rule above.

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
   each reported line (a state you did not see becomes `unchecked`) before you report. Its last line
   is `mockcheck: N pass, N fail, N unchecked`. A `fail` line makes `mockcheck` exit 1, which is not a
   broken check: report the line, or fix the difference and check again.

## A part the mock cannot show

The mock lacks the part, or shows it broken. Ask nothing. The session that records the results:

- Records each such part with
  `gx tickets mock add <addr> --terminal --unshowable --verdict unchecked --note "<reason>"` plus
  `--mock`, `--state`, `--width` and `--part`. The mark lets `finished` pass until the result goes
  stale.
- Files one follow-up through the [`gx-follow-up`](../gx-follow-up/SKILL.md) skill, naming the mock file, state and part.

[Stop the fixture](FIXTURE.md#stop-the-fixture) when you are done, even when the check failed.
