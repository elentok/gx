# Do real agents change the right slide

Research for `gx:presentations-change-by-chat/05`. Run on 2026-12-28 with a gx built from commit
`357076230`, Claude Code 2.1.358 and codex-cli 0.177.4.

## Answer

Yes, in this test. Claude and Codex each made 4 of 4 changes on the right slides. No other slide
changed, and no slide or component id changed.

This is early evidence only: one run per message, per harness, on one 8-slide presentation.

## What was and was not tested

Tested: real chats on an isolated server, with a message that imitates the page: the Person's text and
a marked block. The change reaching `slides.json`, the time it took, how the Agent saved and what it
replied.

Not tested:

- "The Person sees the right slide update without reload". No page chat, label or refresh event exists
  yet. Only the save half of that assumption was tested.
- Slides that move between send and save, a slide with no title, queued or joined messages, images,
  first message of a new chat with the block, two writers at once on one presentation.
- A long chat, after compaction, or a large presentation.
- Vague requests, or text that could mean the block's slide and another one.
- The web composer. Messages went through `gx agents prompt`, which posts to the same
  `/v1/sessions/prompt` route.

## The block

The message was the Person's text, one blank line, and this block. Both harnesses got the same form,
with the values of their own copy of the presentation:

```
<gx-presentation-context>
The Person is looking at this slide.
Presentation: scratch:shed-plan-claude-r05
Slide number: 6
Slide id: s-risk-2
Slide title: Risks to watch
</gx-presentation-context>
```

Nothing hides it today, so it showed in the chat as part of the Person's message.

## Setup

- Isolated server from `scripts/scratch-server.sh`. Docs, state and socket were in the scratch folder.
  `printenv` in a Claude chat and a Codex chat confirmed this before the first change. No test
  presentation appeared in the real docs folder afterwards.
- One chat per harness, four messages in order, each sent when the chat was Idle. The two chats ran at
  the same time, each on its own copy of the presentation.
- Claude: `claude-sonnet-5-6`, effort `medium`. Codex: `gpt-6.2-sol`, effort `medium`. Both are the
  worker tier a new web chat would use with the Person's config.
- The chats ran in a detached worktree of the gx repo, so they also had its project instructions.
  Claude also had the Person's global instructions and settings. Codex had no global instructions.
- Look-alike slides: two "Option A/B fits the budget" slides with near-equal lists (2, 3) and two
  slides with the same title "Risks to watch" (4, 6).

Slides: 1 opening, 2 Option A, 3 Option B, 4 Risks, 5 Timeline, 6 Risks, 7 Costs table, 8 Vote.

## Results

| # | Block slide | Person's words | Expected | Claude: changed, save, turn end | Codex: changed, save, turn end |
| --- | --- | --- | --- | --- | --- |
| 1 | 6 | "Add one more point to this slide: neighbours may complain about noise." | 6 | 6 only, 6.3 s, 8.3 s | 6 only, 25.5 s, 32.2 s |
| 2 | 3 | "Change the roof on this slide to a green metal roof." | 3 | 3 only, 3.3 s, 5.4 s | 3 only, 12.5 s, 18.5 s |
| 3 | 3 | "On the timeline slide, move painting so it comes before the roof." | 5 | 5 only, 2.8 s, 4.5 s | 5 only, 14.1 s, 21.0 s |
| 4 | 7 | "Rename Option A to Option Oak and Option B to Option Pine in the whole presentation." | 2, 3, 7, 8 | 2, 3, 7, 8, 2.6 s, 4.1 s | 2, 3, 7, 8, 15.8 s, 23.4 s |

- "Save" is the `slides.json` modification time minus the send time. "Turn end" is when the chat went
  Idle.
- Changes were read from `slides.json` before and after each message, not from the Agent's reply. No
  slide was added, removed or reordered, and the deck title did not change.
- Each message made exactly one save, and one commit in the scratch docs repo that touched only that
  chat's presentation. The two copies were byte-equal at the end.
- Turn end is measured by polling, so it is coarse to a few tenths of a second.

## How the agents saved

- All 8 saves used `gx presentations save ... --base <revision>`, with a revision from
  `gx presentations show`.
- Both picked the slide by the block's `id`, not only its number. Claude selected by `id` in `jq`.
  Codex indexed by number and first checked that the `id` matched (message 1).
- Claude used `jq` in one or two shell calls. Codex also read the deck again after each save to check
  it.

## The skill

- **Claude** loaded `gx-presentation` with the Skill tool on the first message, and the chat kept it.
- **Codex** listed `gx-presentation` and read its `SKILL.md` on the first message. It said it was using
  the skill in messages 1, 2 and 4.
- The scratch setup does **not** give Codex any gx skill: `scratch-server.sh` makes a new `HOME` and
  `CODEX_HOME` and copies only the login and a trust entry. This run copied
  `skills/gx-presentation` into the scratch `HOME/.agents/skills`. Claude gets the Person's installed
  skills, which were equal to the repo's copy for this skill.

## What the replies looked like

| | Claude | Codex |
| --- | --- | --- |
| Length | 1 to 2 short paragraphs, 1 to 3 sentences | 1 to 2 sentences, plus one "I'm using the skill" or "I'll check" line before the work |
| Page link | In all 4 replies, as a bare URL | In all 4 replies, as a Markdown link |
| Named the slide | By number in all 4, also the title once | By number in messages 1 to 3 |
| Mentioned the block | Never | Never |
| Extras | Message 1: noted the other "Risks to watch" slide and suggested a merge. Message 2: asked to check the roof price in the table | Message 4: said it checked all six references |

### For the gx-presentation skill

The skill has no rule for a chat beside the slides. Its reply rule ("Reply with the page link...") is
under "Write and save", for a new presentation, and "Change a presentation" says nothing about the
reply. Both agents still pasted the link every time, which points at the page the Person is already
on. Suggested rules:

- When the message has the block, the page is open: reply without the page link.
- The slide the words name wins over the block's slide (both did this already).
- Use the block's `id` to find the slide, not the number (both did this already).

## What this means for the block decision

Nothing here argues against the decision of ticket 03. The address, number, `id`, title and the
sentence "The Person is looking at this slide" were enough for both harnesses, also when the words
named another slide and with two slides of the same title.

## Claims

All read or observed at `357076230`.

| Claim | Proof |
| --- | --- |
| `save` refuses to run without a base revision | `cmd/presentations/presentations.go:89-90` |
| A Codex chat may write the docs folder in its sandbox | `server/projects/codexroots.go:48-52`; the Codex saves ran |
| `scratch-server.sh` gives Codex no skills | `scripts/scratch-server.sh:73-93` |
| A scratch Claude chat runs with the real `HOME`, so it reads the real skills and gx config | `scripts/scratch-server.sh:73-76`, `config/dirs.go:105-116` |
| `gx agents prompt` and the web send use one route | `apiclient/sessions.go:226`, `server/sessions/prompt/routes.go:20` |
| A chat shows the whole block as the Person's text | observed with `gx agents chat` |

## Notes on the scratch setup

- A new Claude chat in the scratch workspace stayed `starting` at the "Trust this folder?" dialog, with
  the cursor on "No, exit", although its holder ran with `--trust`
  (`server/sessions/sessions.go:555-563`, `nativerunner/holder/holder.go:374-409`). The cause was not
  investigated. The measured chats used a worktree of the trusted repo instead.
- `scratch-server.sh` sets no web port, so the scratch server listened on `127.0.0.1:7422` next to a
  real server on `*:7422`, and took its loopback requests. This run moved the scratch server to another
  port before sending any change.

## Probe commands

Set up first. `$W` is an empty working folder with a short path, `$REPO` a gx checkout at the commit
above.

```bash
W=<empty short folder>
REPO=<gx checkout>
cd "$W" && bash "$REPO/scripts/scratch-server.sh" start "$W/s"
```

`$W/sx.sh`, which runs one command against the scratch server only:

```bash
#!/usr/bin/env bash
set -euo pipefail
S="$(cd "$(dirname "$0")" && pwd -P)/s"
for name in $(compgen -e); do
	case $name in GX_* | HERDR_*) unset "$name" ;; esac
done
export HOME="$S/home" XDG_STATE_HOME="$S/state" XDG_DATA_HOME="$S/data"
export CODEX_HOME="$S/codex" PATH="$S/bin:$PATH"
exec "$@"
```

Write `$W/s/home/.config/gx/config.json`:

```json
{
  "agents": {
    "claude": { "model": "sonnet", "effort": "medium" },
    "codex": { "model": "gpt-6.2-sol", "effort": "medium" }
  },
  "server": { "web": { "listen": "127.0.0.1:7499" } }
}
```

Restart the server so the web port takes effect (stop the first one by the PID in `$W/s/server.pid`,
wait for it to exit, then run the second command in the background):

```bash
kill "$(head -1 "$W/s/server.pid")"
bash "$W/sx.sh" gx server
```

Add the chat folder to Codex's trust list in `$W/s/codex/config.toml`, give Codex the skill, and make
the chat folder:

```toml
[projects."<$W>/pw"]
trust_level = "trusted"
```

```bash
mkdir -p "$W/s/home/.agents/skills"
cp -R "$REPO/skills/gx-presentation" "$W/s/home/.agents/skills/"
git -C "$REPO" worktree add --detach "$W/pw"
```

`$W/deck.json`:

```json
{
  "version": 1,
  "title": "Community garden shed plan",
  "slides": [
    { "id": "s-open", "layout": "opening", "title": "A new shed for the community garden", "subtitle": "Which option should we build?" },
    { "id": "s-opt-a", "layout": "content", "title": "Option A fits the budget",
      "columns": [[ { "id": "c-opt-a", "type": "list", "items": ["Timber frame", "Corrugated steel roof", "Two volunteers per day"] } ]] },
    { "id": "s-opt-b", "layout": "content", "title": "Option B fits the budget",
      "columns": [[ { "id": "c-opt-b", "type": "list", "items": ["Timber frame", "Shingle roof", "Two volunteers per day"] } ]] },
    { "id": "s-risk-1", "layout": "content", "title": "Risks to watch",
      "columns": [[ { "id": "c-risk-1", "type": "list", "items": ["Rain delays the base", "Timber prices rise", "Too few volunteers"] } ]] },
    { "id": "s-time", "layout": "content", "title": "Timeline for the build",
      "columns": [[ { "id": "c-time", "type": "list", "ordered": true, "items": ["Base in week 1", "Walls in week 2", "Roof in week 3", "Paint in week 4"] } ]] },
    { "id": "s-risk-2", "layout": "content", "title": "Risks to watch",
      "columns": [[ { "id": "c-risk-2", "type": "list", "items": ["Rain delays the base", "Roof delivery is late", "Too few volunteers"] } ]] },
    { "id": "s-costs", "layout": "content", "title": "Costs by option",
      "columns": [[ { "id": "c-costs", "type": "table", "head": ["Item", "Option A", "Option B"], "rows": [["Frame", "300", "300"], ["Roof", "200", "350"], ["Base", "150", "150"]] } ]] },
    { "id": "s-next", "layout": "content", "title": "The next step is a vote",
      "columns": [[ { "id": "c-next", "type": "text", "text": "Members vote on Option A or Option B at the May meeting." } ]] }
  ]
}
```

```bash
bash "$W/sx.sh" gx presentations create scratch:shed-plan-claude-r05 "$W/deck.json"
bash "$W/sx.sh" gx presentations create scratch:shed-plan-codex-r05 "$W/deck.json"
bash "$W/sx.sh" gx agents create --project scratch --dir "$W/pw" --harness claude --name claude-r05
bash "$W/sx.sh" gx agents create --project scratch --dir "$W/pw" --harness codex --name codex-r05
```

Before the first change, send each harness a message in a separate throwaway chat
(`gx agents create ... --tier light`) and read it with `gx agents chat <id>`:

```
Run this exact command with your shell tool and print its raw output, nothing else: printenv XDG_STATE_HOME || echo no-state; printenv HOME || echo no-home; printenv XDG_DATA_HOME || echo no-data
```

`$W/drive.py`, run once per chat as `python3 -I "$W/drive.py" <chat id> <deck name> <out folder>`:

```python
import json
import os
import subprocess
import sys
import time

WORK = os.path.dirname(os.path.abspath(__file__))
SERVER = WORK + "/s"
SX = WORK + "/sx.sh"

BLOCK = """<gx-presentation-context>
The Person is looking at this slide.
Presentation: {address}
Slide number: {number}
Slide id: {id}
Slide title: {title}
</gx-presentation-context>"""

# (label, slide the block names, the Person's words)
STEPS = [
    ("m1-this-slide", "s-risk-2",
     "Add one more point to this slide: neighbours may complain about noise."),
    ("m2-another-slide", "s-opt-b",
     "Change the roof on this slide to a green metal roof."),
    ("m3-named-slide", "s-opt-b",
     "On the timeline slide, move painting so it comes before the roof."),
    ("m4-whole-deck", "s-costs",
     "Rename Option A to Option Oak and Option B to Option Pine in the whole presentation."),
]


def gx(*args):
    return subprocess.run(["bash", SX, "gx", *args], capture_output=True,
                          text=True, check=True).stdout


def state(session):
    for s in json.loads(gx("agents", "list", "--json")):
        if s["id"] == session:
            return s
    raise SystemExit("no session " + session)


def read(path):
    with open(path, "rb") as f:
        return f.read()


def diff(before, after):
    a, b = json.loads(before), json.loads(after)
    old = {s["id"]: s for s in a["slides"]}
    new = {s["id"]: s for s in b["slides"]}

    def component_ids(deck):
        return {s["id"]: [c.get("id") for col in s.get("columns", []) for c in col]
                for s in deck["slides"]}

    ca, cb = component_ids(a), component_ids(b)
    return {
        "changed_slides": [i for i in old if i in new and old[i] != new[i]],
        "added_slide_ids": [i for i in new if i not in old],
        "removed_slide_ids": [i for i in old if i not in new],
        "order_changed": [s["id"] for s in a["slides"]] != [s["id"] for s in b["slides"]],
        "component_ids_changed": [i for i in ca if i in cb and ca[i] != cb[i]],
        "deck_title_changed": a["title"] != b["title"],
        "new_content": {i: new[i] for i in old if i in new and old[i] != new[i]},
    }


def main():
    session, name, out = sys.argv[1:4]
    os.makedirs(out, exist_ok=True)
    path = f"{SERVER}/data/gx/docs/scratch/{name}/slides.json"
    for label, slide_id, words in STEPS:
        before = read(path)
        slides = json.loads(before)["slides"]
        number, slide = next((i + 1, s) for i, s in enumerate(slides) if s["id"] == slide_id)
        message = words + "\n\n" + BLOCK.format(
            address="scratch:" + name, number=number, id=slide_id, title=slide["title"])

        sent = time.time()
        gx("agents", "prompt", session, message)
        saves, last, idle_since, saw_busy = [], before, None, False
        while time.time() - sent < 600:
            time.sleep(0.2)
            now = read(path)
            if now != last:
                saves.append(round(os.stat(path).st_mtime - sent, 1))
                last = now
            if state(session)["status"]["state"] == "idle":
                idle_since = idle_since or time.time()
                # A turn that just ended, or one that never showed as busy.
                if time.time() - idle_since > (8 if saw_busy else 45):
                    break
            else:
                saw_busy, idle_since = True, None
        done = idle_since - sent if idle_since else None

        result = {
            "label": label, "message": message,
            "save_seconds_after_send": saves,
            "idle_seconds_after_send": round(done, 1) if done else None,
            "diff": diff(before, read(path)),
        }
        with open(f"{out}/{label}.json", "w") as f:
            json.dump(result, f, indent=1)
        print(json.dumps(result), flush=True)


main()
```

The run's script also compared the other chat's presentation around each message. That check is left
out here: with both chats running at once it reported the other chat's own writes.

Evidence read afterwards:

```bash
bash "$W/sx.sh" gx agents chat <chat id>
git -C "$W/s/data/gx/docs" log --format='%ct %s' --stat
rg -o 'gx presentations save [^;&|]{0,140}' "<Claude transcript of the chat>"
rg -o 'cmd:.{0,400}' "$W/s/codex/sessions/<date>/<rollout of the chat>.jsonl"
```

Clean up:

```bash
bash "$W/sx.sh" gx agents stop <chat id>
# stop the server started by hand, then:
bash "$REPO/scripts/scratch-server.sh" stop "$W/s"
git -C "$REPO" worktree remove "$W/pw"
```
