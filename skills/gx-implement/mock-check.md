# Mock check

If the ticket has a `## Mock check` section, run it before you report finished. Find it by that
heading. It lists the mock file, the states with their widths, the parts and the fixture scenario.
A ticket without that heading does not read `MOCK-CHECK.md`, even if it cites mock styling or says a
later ticket runs the look check.

- Read the mock HTML styling for the parts you build before you write any code: colours, casing,
  placement and token names. Code against those facts, so styling gaps do not show up after the
  build.
- While building, put `data-mock-part="<p>"` (the mock's own name) on each listed part, in source
  code. The check finds the built part by it. Never inject it at check time.
- Run the mock check before the final `gx check`, not after it. Fixes from the mock check then
  go in before the one `gx check` run.
- A change to a web test file (`.test.`, `.testutil.`, `*TestKit`, `test-setup.ts`) does not bind a
  result. Do not run the mock check again for it.

- The map's mock directory is `$(gx tickets root)/<map-slug>/mocks/`. `<map-slug>` is the map's bare
  epic slug, with no `project:` part: the output of `gx tickets epic design <ticket's epic address>`.
  The stored mocks are the files directly in `mocks`, never `picks`.
- Follow [gx-ui-check/MOCK-CHECK.md](../gx-ui-check/MOCK-CHECK.md). Do not copy its steps here.
- **Web mock:** run `gx tickets mock check <addr>`. It records the results itself. Its "Web mocks"
  section covers a state that does not open (`gx tickets mock clicks`), a part the mock cannot show,
  a state the mock does not have and `gx tickets mock repair`.
- **Terminal mock:** run the [steps](../gx-ui-check/MOCK-TERMINAL.md) for each listed state and width, part by part. Record each result
  with `gx tickets mock add <addr> --terminal --mock <file> --state <s> --width <w> --part <p> --verdict pass|fail|unchecked`.
  Record the returned lines as soon as the check returns, before you start fixes.
  A `pass` takes `--png` twice (the mock shot, then the built shot). A `fail` takes `--note` with one
  `<part> <property>` line per difference. An `unchecked` takes `--note` with the reason.
  For a part the mock cannot show, add `--unshowable`
  ([steps](../gx-ui-check/MOCK-TERMINAL.md#a-part-the-mock-cannot-show)).
- gx refuses `finished` while a state is unsettled, which means unchecked or stale. A fail does not block
  on a web mock, and neither does a part the mock cannot show. A terminal fail blocks until every difference is approved: fix the difference, or
  ask about the ones to keep with `gx tickets ask` (a `difference:` key each). Settle a state by one
  of: check it; `gx tickets mock hand-over <addr> mock-review --note "<text>"` when a fork would be
  the second follow-on in a row that checked none of the states it inherited; fork (see below);
  `gx tickets mock hand-over <from> <to> --mock <file> --state <s>` to a later open implement ticket
  blocked by this one; or have the Person remove the unit.
- A `pass` needs a PNG read that returned an image. After the first empty read, record `unchecked`
  for that state and stop checking it; computed styles are never a substitute.
- Skipping the check is never a question to ask a person: "OK to finish without it?" has one
  answer, run it. Only a tool failure you cannot get past (after the check's setup steps)
  justifies ["When only a person can answer"](stuck.md), and then you ask about that failure.
  - Run the mock check yourself (a fresh subagent is fine). Never ask a person whether to skip it,
    and never skip it for budget or time. An unchecked state blocks `finished`, unless a mock check
    rule says otherwise.
  - Do not write "not run" or "no browser session" under `## Spec deviations` before you tried the
    setup steps (`gxfixture start`, `gx mock shot`).
- Fix the build errors first. On a web mock, never ask about a single difference. Differences you can still fix but
  not here go to one follow-on per chain (`gx tickets add --parent <id> --open-differences`); any
  other open difference stays for the mock review.
- **A state you cannot check in this ticket is a fork, not a question.** This covers a fixture too
  thin to reach the state (for example one model and no effort levels, so the parts that need more
  never render). Commit what is green. If the child would be the second follow-on in a row that
  checked none of the states it inherited, first run
  `gx tickets mock hand-over <addr> mock-review --note "<text>"`. Then
  [fork](forking.md) and finish without asking. gx copies the
  unsettled states into the child. The child's body lists the fixture change first (it makes the
  unreachable states reachable), then the re-run of the check. A partial check on a thin fixture is
  not a pass.
- Not the gx repo (no `testutil/gxfixture`)? The fixture-based check cannot run, and that is not a
  question for a person. Follow "Projects without the gx fixture" in MOCK-CHECK.md (drive the
  project's dev server), report each state `skipped: no gx fixture` plus what you saw, and finish.
- A named mock file that is missing or has no content is a check that cannot run. Follow [When only a person can
  answer](stuck.md): commit what is green, run `gx tickets ask` naming the missing file, end your turn. Never
  report a check that did not run.
