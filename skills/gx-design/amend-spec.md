# Amending the spec

Part of [gx-design](SKILL.md). Read it before you amend `docs/specs/<epic>.md`: in step 3
(a map ticket opened after the spec exists) and in steps 6 and 6b.

Every spec amendment follows this section before the finding is checked off. For a map ticket opened
after the spec exists, follow it before the run moves on.

Amend the spec with a file edit (Edit), never by regenerating it through a script. Tell every
subagent that amends it the same.

- Update the `## Verification` entry for each changed or added rule or story. A new story gets a new
  entry. Entries follow the format of the spec template in [gx-to-spec](../gx-to-spec/SKILL.md), its
  Mock states list included.
- Search the whole spec for other lines that state the old rule, and fix each one. Read the changed
  or added rule against every story, and rewrite each story it contradicts.
- Add no change-history note ("changed from ...", "now", "no longer", "was ..."). State the rule as it
  stands. After each edit, re-read for such notes and remove them. Tell every amending subagent the same.
- For each rewritten or added story, apply gx-to-spec's two fact checks: a measured number is
  re-measured now or cited from a fresh source (else "not measured"), and a named Person step or UI
  action exists in today's code as a claim (else the story adds it, or it is dropped).
- When the spec has a `Source:` line, update it so it covers every map ticket the spec now rests on.

When the ticket you resolved is a `prototype` ticket filed by step 6's mock rule, also update the
look's `## Verification` entries. Replace its Mock states lines with the new mock path, state names
and part names.
