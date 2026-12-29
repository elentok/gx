# What assumes one waiting Ready epic

Research for `gx:cheaper-follow-ups/02`. Code read at commit `06020f5a1`. "Waiting" means a Ready
epic with no `queued_at`. "Today" means current code, "two waiting" means a project with two or more
waiting Ready epics.

## Answer in short

- The biggest risk is not on screen. It is **which epic gets the next follow-up**.
  `findOrCreate` takes the first unqueued Ready epic in directory order
  (`tickets/readyepic/readyepic.go:68-72`). If an older waiting epic gets a ticket after a newer
  one already waits for it, the two epics need each other. The blocker write is refused and the
  Judge's submit fails. A probe confirmed this.
- Recommended rule: **only the newest Ready epic (by `created_at`) takes new tickets and joins, and
  only while it is unqueued. Otherwise, or when it is full, create the next one.** Every ticket of a
  newer epic is then newer than every ticket of an older one, so gx's blockers only point to older
  epics and cannot form a cycle.
- Cost of that rule: a slot freed in an older epic by Close or Move is not used again.

## Who publishes and who reads the mark

Publishers. There is one path:

- `server/judges/ready.go:88` calls `readyepic.Publish`, from the `ready` result in
  `server/judges/apply.go` (a submit, from the web answer flow or `gx server judges submit`).
- `tickets/readyepic/publish.go:94` calls `OpenEpic`, then `join` (line 101), then writes new tickets.
- The fixture writes Ready epics directly (`testutil/gxfixture/spec/judgeseed/rest.go:118-154`).
- `skills/gx-to-tickets/SKILL.md:89` says "the ready epic" for a manual epic made from follow-up
  bodies. It gets no mark (`ready_follow_ups` is server stamped, `tickets/epicwrite/epic_add.go:46`),
  so it is not affected.
- The Judge's prompt (`skills/judge_prompt.go`, "A ready result") only asks for "the older ready
  ticket with the same cause". It does not assume one epic.

Readers of `ready_follow_ups` (`Epic.ReadyFollowUps`):

| Place | Use |
| --- | --- |
| `tickets/loader.go:282,357`, `tickets/epic.go:164` | load |
| `tickets/epicwrite/epic_add.go:34` | write |
| `tickets/readyepic/readyepic.go:69` | pick the open epic |
| `tickets/readyepic/readyepic.go:102` | `MarkQueued` |
| `tickets/readyepic/waits.go:70` | `Olders` |
| `tickets/readyepic/waits.go:167` | `Recompute` |
| `tickets/readyepic/remove.go:64,119` | Close and Move |
| `server/queue/queue.go:514` | lock before a queue write |
| `server/recovery/followups.go:296` | lock before an evidence note |
| `server/epics/epicdetail.go:355` | show Close and Move |
| `server/epics/epicdetail.go:429` | follow-up lines per ticket |
| `server/followuplist/followuplist.go:348` | link a follow-up to its ready ticket |
| `server/followuplist/followuplist.go:368` | `readyCounts`, the button and the card count |
| `migrations/steps.go:157-160` | registers the field |

## Wrong or misleading with two waiting epics

### Which epic fills (wrong)

- `readyepic.go:68-72` returns the first unqueued epic. `tickets.Load` keeps directory order
  (`tickets/loader.go`, `LoadEpicsWith`), so `ready-follow-ups-10` sorts before
  `ready-follow-ups-2`.
- Name order is not age order in a second way: `Remove` deletes an empty epic with `os.RemoveAll`
  (`remove.go`, no archive), so `epicname.Next` can give the free base name to a newer epic (unless
  a branch or a trunk trailer holds it).
- There is no size check anywhere. The check must run under the epic's lock. A join adds no ticket,
  so try `join` first, then count.

### Epic Summary text (misleading)

- `OpenSummary` (`readyepic.go:23`): "join this epic until you queue it or one of its tickets". A
  full epic, or an older one, takes nothing more.
- `QueuedSummary` (`readyepic.go:24`): "New ready follow-ups now go into a new ready epic". Wrong
  when a newer waiting epic exists already.
- The epic page shows this section (`server/epics/epicdetail.go`, `buildLoopDetail`). Better: text
  that stays true ("It takes no new follow-ups."), and a rewrite of the older epic's Summary when
  the next one is created.

### "Ready epic" button (unclear)

- `webui/src/followups/ReadyEpicButton.tsx:30` opens a menu as soon as there are two entries, also
  for one project.
- Line 45: the label is `e.project` only, so two rows read the same. Only the follow-up count
  differs. `ReadyEpicCount.address` already holds the epic name.
- The count is follow-ups (`followuplist.go:365-385`), the limit is tickets. Nothing on screen says
  an epic is full.
- Rows come in directory order (`followuplist.go:112`).
- `webui/src/followups/FollowUpsReady.test.tsx:122` pins "a menu line per project".

### Close and Move across epics (partly wrong, new)

- `release` edits only the tickets of the same epic (`remove.go:274-300`). An `## Older fix` line in
  epic B that names a removed ticket of epic A stays. Today it cannot happen, because an older epic
  is queued and never changes.
- The stale line can later point to a reused ticket id or epic name. The fix is to run that cleanup
  over every unqueued Ready epic.

### Epic blockers (wrong in one case)

- `Recompute(add=true)` adds missing blockers to **every** unqueued Ready epic
  (`waits.go:166-176`), not only to the one that got a ticket. With two waiting epics, a blocker the
  Person removed from one comes back on any publish. The spec says it returns only when a ticket
  joins that needs it (`docs/specs/optimize-triage.md:249`). The fix is to add only for the epic
  that received the ticket.
- When a blocker write fails, `Publish` removes the ticket but does not run `Recompute` again
  (`publish.go:79-83`), so a blocker added earlier in the same pass stays.

### CLI help (small)

- `cmd/serverapi/judgeverbs/judges.go:40,71` say "the open Ready epic". The behaviour is fine.

### Fixtures, tests and docs

- `judgeseed.ReadyEpicIn` uses the constant name `ready-follow-ups` and `OpenSummary`. No scenario
  or control can make two waiting epics in one project. `add-ready-epic` writes into another project
  (`testutil/gxfixture/fixturectl/addseed.go:26-64`). A new knob is needed.
- `docs/specs/optimize-triage.md:192` (at most one open Ready epic, both Summary texts), lines 105
  and 230 (menu "one line per project"), and `GLOSSARY.md:760` ("a project's one waiting epic").

## What already works

- **Epic card count.** `followupscard.go:56` keys the counts by epic address, and
  `epiclist.go:195-199` sets "N follow-ups" on each card. A blocked epic also gets "Waiting on X"
  (`epicblockers.go:108-115`). How both lines look together needs a run.
- **Close and Move buttons.** Per epic: any never queued Ready epic has them
  (`epicdetail.go:355`). `holder` finds the epic that holds the follow-up (`remove.go:111-132`).
- **Removal of an empty epic.** Per epic. `Recompute` then drops gx's blocker on it from the other
  epics (`waits.go:178-184`, `server/epics/blocker.go:71-90`).
- **Queueing.** Lock, `queued_at` and `MarkQueued` are per target epic (`queue.go:502-540`, `676`,
  `requeue.go:99`). Only the text it writes is wrong (above).
- **Duplicate checks and the kept ticket picker.** `candidates.List` reads all live and archived
  epics (`tickets/candidates/candidates.go:62`). "Seen again" notes go to the ticket's own file.
- **Waiting between tickets.** `Olders` reads all Ready epics, queued or not (`waits.go:65-95`). A
  cause in an older epic gives no join (candidates come from the open epic only), but it does give
  the `## Older fix` line and the epic blocker.
- **Follow-up result link** (`followuplist.go:345-360`) and **evidence notes**
  (`server/recovery/followups.go:296`) work per epic.
- **Join rule.** `readybatch.Choose` sees only the open epic's tickets. That matches the spec if
  only the newest epic takes joins. A join into an older epic would skip the "not older than any
  other related ticket" test against newer epics, and a queued newer epic would get no blocker.

Not checked: how the sidebar and workspaces render two Ready epics. The search found no
Ready-epic-specific code there.

One older limit, not caused by this change: the publish check uses the fixed path
`ready-follow-ups` (`server/judges/apply.go:139`) for part paths and approved mock removals.

## Ordering

`Olders` uses ticket `created_at`, and related means same cause or same file (`waits.go:73-91`).
A whole newer epic is blocked by the whole older epic. No ticket waits for one ticket of another
epic.

**A new follow-up relates to a ticket in an older waiting epic.** It goes to the newer epic. Its
ticket gets an `## Older fix` line and the newer epic gets `blocked_by` the older one.

**The older epic is never queued.** Unrelated newer epics are not affected. A newer epic with even
one shared file or cause waits, as a whole, for as long as the older one is not queued and released
by the project's release rule. Nothing queues the older epic. Every later related follow-up makes
its epic wait too. The blocker entry marks the older epic as not moving
(`epicblockers.go:47-66`).

**The newer epic is queued first.** If nothing relates, it runs alone. The older epic is never made
to wait for it, because `Olders` only returns older tickets. The older tickets then build on changed
code, and only the implementer's check of later changes covers that. If something relates, the
queued newer epic keeps its blocker and waits. The Person must also queue the older one.

**Could two epics wait for each other?** gx refuses to store that
(`tickets/blockedby_cycles.go:410`), so no deadlock is stored. Instead the publish fails:

1. Epic A has a ticket on `a.go`. Epic B then gets a ticket on `a.go`, so B is blocked by A.
2. A later gets another ticket on `a.go`. It is newer than B's ticket, so A needs B.
3. The write is refused: `blocked_by "ready-follow-ups-2" closes a cycle`. The new ticket is
   removed. `ready.go:35-36` turns the refusal into a plain error, so the submit fails and the same
   follow-up would fail again.

Ways into step 2: a "first epic with room" rule after Close or Move frees a slot, a raised limit, or
(today's code) any second waiting epic. It can happen also when B is already queued and A is still
waiting. The "newest only" rule closes all of these. A blocker a person adds by hand can still close
a cycle, as it can today.

## The new setting

A number in the "Fix batches" group, default 40, at least 1, project overridable:

- `config/execution_queue.go`: default constant (line 24), `FixBatchConfig` field, `overlay`
  (lines 104-112, a third argument), `DefaultFixBatchConfig`.
- `config/rawconfig.go:31`, `config/ticket_store.go:90`: the two JSON blocks.
- `config/config.go:321`, `config/project_overrides.go:94`: the `overlay` calls.
- `server/projects/projects.go:332-335`: its own `cmp.Or` default. Without it the value is zero.
- `config/registry/entries_core.go:65-66`, `config/registry/labels.go:11-12`.
- `config/registry/registry_test.go:298`: pins the group's keys.
- `server/judges/ready.go:17-23`: pass it into `readyepic.Request`. It is not a batch limit, so
  `readybatch.Limits` need not change.
- `tickets/readyepic/publish.go` and `readyepic.go`: the count and the pick.
- Generated: `docs/config-schema.json`, `docs/project-schema.json`
  (`go test ./config/registry -run TestGeneratedSchemas -update`). Guard:
  `go test ./config -run TestSettingsGuard`.
- `docs/configuration.md:23-24`, `config/project_overrides_test.go:347-351`.
- `webui/e2e/settings-page.e2e.ts:141` compares the whole `fix-batch` object, so a new key breaks
  it.

The Settings page builds from the registry. Not checked by a run: whether any migration guard asks
for a step for a new config key. `migrations/` has no `fix-batch` entry.

The group is named "Fix batches", but this number limits an epic. The label must say so.

## Open questions for the Person

1. May a follow-up join a batch in a full epic? Recommended: only in the newest epic (a join adds no
   ticket). Never in an older one.
2. A follow-up split into several parts that does not fit: parts must stay in one epic, as
   `blocked_by` between parts is inside one epic. Recommended: put them all in a new epic.
3. Is it fine that a freed slot in an older epic stays empty? Recommended: yes.
4. Is it fine that one shared file makes a whole epic of 40 tickets wait for an older unqueued one?
   This is today's rule, but it will happen more often with several waiting epics.
5. Should the button and card show tickets against the limit, so a full epic is visible?

## Probe commands

One probe confirmed the refused publish. `$WT` is a worktree of the repo at `06020f5a1`.

Save this as `$WT/tickets/readyepic/zz_probe_test.go`:

```go
package readyepic_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/readyepic"
)

// Probe: what happens when an OLDER waiting epic gets a ticket after a newer one
// already waits for it. Always fails, so that the report prints.
func TestProbeTwoWaitingEpics(t *testing.T) {
	root := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	// The same steps as server/epics.EpicBlocker: check the cycle, then write.
	apply := func(epic, blocker string, remove bool) error {
		md := filepath.Join(root, epic, "ticket.md")
		cur := tickets.LoadEpicTicketMD(filepath.Join(root, epic))
		if remove {
			_, err := epicwrite.SetEpicBlockers(md, nil, nil, nil)
			return err
		}
		refs := append(append([]string{}, cur.BlockedBy...), blocker)
		if err := tickets.CheckEpicBlockerAdd(md, refs, blocker); err != nil {
			return err
		}
		_, err := epicwrite.SetEpicBlockers(md, refs, []string{blocker}, nil)
		return err
	}
	publish := func(n string) ([]string, error) {
		got, _, err := readyepic.Publish(readyepic.Request{
			ConversationsDir: t.TempDir(), ProjectDir: root, Project: "proj",
			From:        readyepic.FollowUp{Address: "proj:follow-ups/" + n, Evidence: "e"},
			Parts:       []readyepic.Part{{Title: "t" + n, Body: "## What to build\n\nx\n", Estimate: 1000, Files: []string{"a.go"}}},
			EpicBlocker: apply,
		})
		return got, err
	}
	state := func(step string) {
		for _, name := range []string{"ready-follow-ups", "ready-follow-ups-2"} {
			md := tickets.LoadEpicTicketMD(filepath.Join(root, name))
			var ids []string
			for _, tk := range tickets.LoadEpicAt(filepath.Join(root, name)).Tickets {
				ids = append(ids, tk.Identifier+":"+tk.Status)
			}
			t.Errorf("%s: %s blocked_by=%v tickets=%v", step, name, md.BlockedBy, ids)
		}
	}

	got, err := publish("01")
	t.Errorf("first: %v %v", got, err)
	aMD := filepath.Join(root, "ready-follow-ups", "ticket.md")
	open, err := os.ReadFile(aMD)
	if err != nil {
		t.Fatal(err)
	}
	queued := strings.Replace(string(open), "---\n", "---\nqueued_at: 2026-01-01T00:00:00Z\n", 1)
	if err := os.WriteFile(aMD, []byte(queued), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = publish("02")
	t.Errorf("second: %v %v", got, err)
	state("after second")

	// Make the older epic fillable again, as a "first epic with room" rule would.
	if err := os.WriteFile(aMD, open, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = publish("03")
	t.Errorf("third: %v %v", got, err)
	state("after third")
}
```

Run from `$WT`, then delete the file:

```sh
gx brief go-test ./tickets/readyepic -run TestProbeTwoWaitingEpics
gx brief failures <log path the run prints> github.com/elentok/gx/tickets/readyepic.TestProbeTwoWaitingEpics
rm tickets/readyepic/zz_probe_test.go
```

Result: the third publish returned no address and
`epic ready-follow-ups: blocked_by "ready-follow-ups-2" closes a cycle`. Epic A kept its two
tickets and no blocker. Epic B kept `blocked_by=[ready-follow-ups]`. The probe uses its own blocker
function, not the server's route.
