## Code-review fix tickets

[gx-code-review](../gx-code-review/SKILL.md) files its approved findings with these rules. The input
is those findings, in the current epic: one ticket per independent finding, grouped when several
findings name the same fix. The review runs unattended, so there is no quiz: file the tickets
directly.

Merge every small fix (about 10 changed lines or fewer, whether code, docs, skill text or comments)
with its neighbours in the same area into one ticket. Each ticket pays the full start-up context of a
new session, which costs more than a few lines of change.

Each body comes from the consultant's file (a body file per approved finding, in the template below):
pipe it in unchanged and fix it, by editing the file, only where lint or validate names a defect. Do
not re-run greps or `sed -n` reads to check the consultant's verified facts again. Fix agents pay for
every wrong detail, so:

- **Check each "Where to look" path against the diff before filing.** Open the file and confirm the
  symbol lives there, and that the fix goes through it (a fix named in `install_plan.go` may really
  belong in `syncSourceDir` in `cmd/skills/skills.go`). Give `file:func` and the component or helper
  file, not only the e2e files.
- **File one call per ticket**, body on stdin, and read the printed address before the next call.
  The command is under "Size and filing".
- **Use real ticket ids, never batch numbers.** "Tickets 1 and 2 of this batch" means nothing to the
  agent. Write the printed ids (`14a`, `14b`) into later `--blocked-by` flags and bodies.
- **Chain tickets that touch the same file up front** with `--blocked-by <earlier-id>` (`14c` on
  `14b`, `14b` on `14a`; drop the flag when nothing blocks). Otherwise `add --body` refuses the file
  overlap; pass `--allow-file-overlap` only when it cannot conflict (separate rows of an index file).
- **Reject acceptance wording that contradicts an existing test.** Read each test the ticket must
  keep passing; "exit is clean" is wrong when an existing test requires an error exit. State which
  one wins.
- **Do not bundle unrelated fixes** into one ticket; split at the ticket size cap.
- **Keep Run lines off the live server.** A Run line or acceptance criterion never acts on the live
  server (restart, stop, start, queue or any other server write). Name a fixture server, or leave
  the step out: tests cover it.

### Body template

```markdown
# <title>

## What to build

The behaviour the fix makes work.

## Test seams

- Seam: the public interface and the behaviour it should demonstrate. A bug-fix seam "must fail on
  the old code".

(Or: `none — <reason>`. The section is never empty.)

## Where to look

- Entry points: `file:func` ...

Each entry is the repo-root path, a colon, then one symbol: no list of several symbols in one entry,
never a bare file name or a path cut at a subdirectory (`gx tickets add` refuses it). The
fix-ticket writer reads this guide before it writes the first body.

## Mock check

(Only for a look or layout finding.)

- States, one line each: `<mock file>, <state>, <width>, parts: <parts>`, each part with its styling
  facts. A part or state that holds a `data-mock-sample` element says its text is a sample, not final, and must not be matched or
  asserted as the program's wording.
- Fixture scenario: `<gxfixture scenario>`
- One line per state: `page (<state>): <page name>`, the name taken from the scenario's `pages`. When
  the state needs a click after the page opens, the line says which.

List a state only when this ticket makes it reachable. A fix ticket for an unreachable state lists
the state and holds the work that makes it reachable (fixture, seed or wiring), or is blocked by a
ticket that does.

## Acceptance criteria

- [ ] Acceptance criterion (name the test or flow)
```

### Mock ids and spec headings

Copy every part id and state id from the mock file itself, never from the finding's wording or from
memory: `rg -o 'data-mock-(state|part)="[^"]*"' <mock file> | sort -u`. The two are different
namespaces: a state id (`data-mock-state`) is never a part id (`data-mock-part`), and a state name
is not a part name. A name that appears only as a `data-mock-sample` marker is not a part.

Copy a spec heading verbatim from `rg -n '^#+ ' <spec file>` output. Cite no heading that the spec
lacks.

### Size and filing

Split a ticket that needs more than 60K tokens of work. gx adds the start-up prefix itself.

`gx tickets add <epic> --parent <id> --slug <slug> --type implement --blocked-by <ids> --expected-context-window <tokens> --body -`

Do not read its `--help`. After each add, run `gx tickets validate <addr>` on the printed address.

- Pass `--parent <this-ticket-id>` (the code-review ticket, `<id>` above) on every add. The
  ticket-address form, `gx tickets add <epic>/<id> --slug <slug> ...`, needs no `--parent`: it
  already means "child of that ticket".
- The child's `parent:` field is the only edge: the scheduler's scope resolution and the Queue tab's
  tree walk it, and nothing is recorded on the parent. Never set it in a later `gx tickets set`: a
  running epic's scheduler can claim the ticket between the two calls.
- Add no second code-review ticket: the epic already has the one that is running.
- `add --body` runs the claim lint on an `implement` or `research` body: a command, file or test it
  names that the checkout lacks refuses the add, prints each miss on stderr and creates nothing. A
  name that a blocker's body says it adds counts as planned. Fix the claim; pass
  `--allow-claim-misses` only for a false alarm you checked (the misses still print). Outside a git
  checkout of the epic's project the lint is skipped, with a one-line note.
