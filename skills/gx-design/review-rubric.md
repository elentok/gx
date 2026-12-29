# Design-review rubric

The design-review subagent of gx-design step 5 reviews the spec with this rubric.

Review the spec against the map it came from and its own template, not in the abstract:

- Read the map's `## Claim list` when it has one. Does the design rest on a claim that is missing
  from it or weak (not verified, or wrong with a fix the spec does not follow)? Each one is a
  finding. Do not check a verified claim again.
- Does a story or scope line rely on a measured number with no fresh source (name and date) and no
  re-measure? Each one is a finding. So is a named Person step or UI action with no claim in the
  Claim list naming its file and function, unless a story adds it as new work.
- Does every user story trace back to the map's Destination and Decisions so far?
- Is each user story testable?
- Does every user story have an entry in the spec's `## Verification` section? A story with no
  entry is a finding. An epic with no user-visible behavior may say so in one line instead.
- Does each state of each stored mock have a Mock states line in `## Verification`? A missing line
  is a finding, like a story with no entry. The stored mocks are in `<root>/<map-slug>/mocks/`:
  the files directly in `mocks`, never `picks`.
- Does a `## Verification` entry run something under load? One that does not state the measured
  durations of a run and of the load window, or whose runs cannot fit the window, is a finding.
- Does the spec add a verification helper (a gate, checker or lint that decides whether other work
  is right)? One with no real defect pair named before its gate stories is a finding, as is a pair
  with no runnable artifact format or no expected output for each side.
- Does a `## Verification` entry point elsewhere for its surfaces or lists (another story, "the pages
  above", another spec section)? Each one is a finding. A group block's own lines and a Mock states
  line named by its state are allowed. An entry that names a fixture that does not exist, and does
  not list it as new, is a finding too.
- When the spec adds a view or hides a part of a page, does it settle Escape, focus, shared counts
  (one existing rule such as `isAnswered`) and why a button is disabled? Each missing one is a finding.
- When the spec adds or replaces a control: if it replaces a control, is the old control's behaviour
  listed as kept, changed or dropped? Are these settled: where focus returns, the disabled reason,
  keys and what they clash with, empty, unknown and default states? Each missing one is a finding.
- Does each stored mock follow `MOCK.md` (real tokens and fonts, no invented values), and does the
  ticket's Resolution hold the comparison pairs (or the source-only note) and a clean helper result?
  A mock that does not is a finding. Check the Resolution and the helper result, not the design session.
- Does a stored mock show text that another program prints? Each of these is a finding: text with
  neither a source in the Resolution nor the sample mark; a sourced text that differs from its
  source; a sample with no line in `### Sample texts`; a spec that treats a sample as final or has
  code depend on it.
- Does anything creep past the map's `## Out of scope` or the Destination's boundary?
- The map's `## Forked out` lists topics now owned by other sessions. Each forked topic still in the
  spec (a user story, a decision or a Verification entry) is a finding.
- Is there a story that fails [the value test](asking.md#the-value-test)? Each one is a finding.
- What did the spec silently assume that the map never decided? What holes remain, or what question
  does the spec raise but not answer? Here a gap is a finding only when: a planned story does not
  work, data is lost, security breaks or accessibility is blocked; the spec leaves out or changes
  something the person asked for; a feature that runs through or depends on a harness leaves out a
  harness gx supports ([harness parity](asking.md#harness-parity)); or the spec silently makes a
  choice that the [asking list](asking.md#when-to-ask) says to ask. An extra or a harmless rare case
  that belongs on the [Left out list](asking.md#the-left-out-list) is not a finding: name it in your
  reply, one line each, outside the checklist.
- Does Further Notes hold an open design question? Each one is a finding: step 4 should have sent
  it back to the map.
- Does `## Self-decided design questions` hold a choice you disagree with, or one that changes user
  stories or scope? Each one is a finding. File none otherwise.
- Read the choice list, `<root>/<map-slug>/choices.md` (`<root>` from `gx tickets root`). A choice
  there that falls under the [asking list](asking.md#when-to-ask) and was never asked is a finding.
  One marked "normally asked" is allowed by the third-draft rule. A missing file is not a finding.
- Does the spec say the implementer confirms, checks or verifies something? Each one is a finding:
  a fact that needs a real run or a proof of concept belongs to a map ticket that runs before the spec.
- Does the spec pick a quick fix where a clean, correct fix exists, without a reason from the
  person? Each one is a finding (see "Prefer the correct fix" in [SKILL.md](SKILL.md#prefer-the-correct-fix)).
- Does the spec add a pause kind, or a new way into an existing one? Each one is a finding unless
  the spec says why gx cannot recover on its own and which web button ends the pause (see
  [ADR 0042](../../docs/adr/0042-few-pauses-all-recoverable-from-the-web.md)).
- Does the spec change the ticket or epic schema (a field, an enum value, a section name) without
  a new migration step? Each one is a finding.
- Only for a map with `initiative:`: does every open deferred item for this Milestone appear in the
  spec as in, later or out? A missing one is a finding.
