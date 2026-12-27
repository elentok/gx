# Real run: does the scan chat work in a new repo?

Ticket: `gx:onboarding-agent-checks/05`. Run on macOS on 2026-12-27. Code read at commit
`89233c2a7`. The scratch server ran the installed `gx v0.63.1-2-g4d14383a1`, one commit behind;
the only server change between them adds a docs folder to Codex's writable roots. Claude Code
2.1.358 (Sonnet 5.6, medium), `codex-cli` 0.177.4 (gpt-6.1-sol, medium). gx supports these two
harnesses (`harness.Lookup`, `harness/harness.go:246-252`).

Marks used: **seen** = observed in a real run. **code** = read in code. **open** = not settled.

## Short answers

| Question | Claude | Codex |
| --- | --- | --- |
| 1. Trust dialog | Yes. Web shows a generic "asks for permission" notice with Show screen. Answerable there. First prompt arrives after a late answer. (seen) | Yes. Web shows "shows a dialog and waits for a key" with Show screen and Close dialog. Answerable there. First prompt arrives. (seen) |
| 2. Repo commands | All ran and passed with no question, including the local port and the cache outside the repo. (seen) | Cache write outside the repo fails in the sandbox with `EPERM`. An escalated retry was approved by automatic review, with no question to the person. The local port test passed in the sandbox. (seen) |
| 3. `checks-save` in the chat | Both targets saved. (seen) | Both targets saved, inside the sandbox, no approval. (seen) |
| 4. Mark clears without reload | Yes, while the chat is open. (seen) | Yes, while the chat is open. (seen) |
| 5. Logged out | Once gx has noticed: the start is refused. Before it notices: the chat sits in Starting, then "gx stopped", with no way to see the screen. (seen) | The chat sits in Starting, then "gx stopped", with no way to see the screen and no word about login. (seen) |

## How the run was set up

- A scratch server with its own `HOME`, `XDG_STATE_HOME`, `XDG_DATA_HOME`, socket and port. gx
  reads its config from `$HOME/.config` (`config/dirs.go:105-116`), so a scratch `HOME` is needed.
- The harnesses kept the real `HOME`, through two wrapper scripts on the server's `PATH`. So they
  ran with the person's own login and settings.
- Because of that split, the server could not see the harness's state files. The wrapper linked only
  its own Claude pid status file and the throwaway repos' transcript folders into the scratch
  `HOME`. A helper linked only this server's Codex rollouts. A first Claude attempt without the pid
  link showed "agent still starting after 30s". That was caused by the setup and is **not** a result.
- Each throwaway repo had a `Makefile` (lint, typecheck, guards, test, fmt). Lint writes a cache
  under `$HOME/.cache`. The test opens a port on `127.0.0.1`. `make fmt` was never run.
- A project skill in the repo stood in for `gx-project`. The first prompt was `/gx-project-probe`
  (Claude) or `$gx-project-probe` (Codex). The real skill will be installed for the user, not in
  the repo, and will ask on a question card. Neither was tested here.
- Chats were started with `gx agents create` (tier worker), not with a new web route.

### The person's settings that can change these results

None of these results is a clean "factory default".

- Claude: gx launches with `--permission-mode auto`. The user's global settings hold an allow list
  (search tools, `go`, a few others; **nothing for `make`, `node` or `gx`**), a deny list (package
  runners and two tools), auto mode environment notes, a global instruction file and one LSP plugin.
  No sandbox is turned on and there are no hooks.
- Codex: the user's config sets the same approval policy and sandbox mode that gx's
  `--approve-for-me` sets, adds three writable roots unrelated to these repos, has command rules
  (none covering `make lint` or `gx server`), a hooks file and a global instruction file.
- The harnesses themselves wrote trust entries for the throwaway repos.

## Question 1: the trust dialog

Both harnesses showed it in a repo they had never opened. (seen)

### Claude

- Screen text: "Trust this folder?", the path, then `❯ No, exit` and `Yes, I trust this folder`. A
  repo with no `.claude` folder showed the same text. (seen)
- Session state: `blocked`, kind `permission`, message `trust this folder`. (seen)
- Web chat: "Starting the agent. Your first prompt is sent as soon as it is ready." and "Blocked.
  The session asks for permission." with **Show screen**. (seen)
- Show screen has key buttons. Down, then Enter, accepted it. Enter alone picks the highlighted
  "No, exit". (highlight seen; Enter alone was not pressed)
- Answered about 2 minutes late, the first prompt arrived and the run finished. (seen)
- **gx does not recognise this dialog.** It looks for "Quick safety check: Is this a project you
  created or one you trust?" (`agentrunner/claudeui/screenmatch.go:65-72`), which 2.1.358 did not
  show. So gx's own "Trust <folder>?" card (`server/sessions/chat/claudefallback.go:175-206`) did
  not appear. (seen + code) gx's automatic trust for folders it makes uses the same match
  (`nativerunner/holder/holder.go:374-398`); whether it now fails there is **open**.

### Codex

- Screen text: "Trust this folder? …" with `› 1. Trust and continue` and
  `2. Back to Agent Command Center`. (seen)
- Web chat: "Blocked. The session shows a dialog and waits for a key. Close dialog sends Esc. Use
  Show screen to pick an option instead." **Close dialog is the highlighted button**, and the
  screen says `esc back`. (seen; Close dialog was not pressed)
- Show screen, then Enter, accepted it. Answered about 1.5 and 3.7 minutes late, the first prompt
  arrived both times. (seen)

## Question 2: running the repo's commands

### Claude

- `make lint`, `typecheck`, `guards` and `test` all passed. No permission card and no refusal. (seen)
- The test opened a local port; lint wrote under `$HOME/.cache`. Both worked. (seen)
- One run. Auto mode's classifier can decide differently on other commands. (open)

### Codex

- Run 1: `make lint` failed: `EPERM: operation not permitted, mkdir
  '$HOME/.cache/gx-scan-probe/scan-codex'`. The skill text said not to work around a refusal, and
  the Agent did not ask. (seen) `make test` also failed in that run because of a bug in the fixture's
  `Makefile`, so that line says nothing.
- Run 2: the skill said to ask for approval after a sandbox failure. The same `EPERM`, then an
  escalated retry, approved by automatic review, passed. The person saw no question. (seen)
- Run 2: typecheck, guards and the port-opening test passed inside the sandbox. (seen) gx turns on
  sandbox network access (`harness/codex.go:396-426`). (code)
- So the real skill should tell the Agent to ask for approval after a sandbox failure, or a passing
  command gets reported as failed.
- Whether automatic review also approves other tools' writes, or network use, is **open**.

## Question 3: saving from inside the chat

- Claude: `--target project.json`, then `--target repo`. Both passed with no question. The repo save
  made one commit on `main` that adds `.gx/config.json`. (seen)
- Codex: `--target repo`, then `--target project.json`, twice (two repos). All passed inside the
  sandbox with no approval. (seen)
- The command ran against the scratch server: the chat inherited `XDG_STATE_HOME`, and the skill
  checked it first. (seen)
- A `project.json` save is ignored while the repo has its own checks
  (`server/projects/checkstatus.go:325-345`), and it still reports success. (code; success seen)
- The repo commit used the repo's local git identity. A machine with no git identity was not tested.
  (open)

## Question 4: the "checks missing" mark

The Projects and Epics pages were open from before the saves and were never reloaded.

- With a chat running: the chips on Projects and the rows of the Epics banner went away after the
  chats' saves, for Claude and for Codex. (seen)
- With **no** chat running, a save from the command line: (seen, on the Projects page)

| Target | Mark gone after |
| --- | --- |
| `project.json`, sample 1 | under 1 s (timing not exact) |
| `project.json`, sample 2 | still there after 78 s; gone at a later look |
| `repo`, sample 1 | about 23 s |
| `repo`, sample 2 | 58 s |

- So the save itself does not refresh the page (`server/projects/checksave.go:36-48`, `:91-102`
  publish no event). The page refreshes on the next server event of any kind
  (`webui/src/useFetched.ts:67-104`). A live scan chat supplies such events. (seen + code)
- A save made after the chat goes quiet can leave the mark for a while. Publishing an event from
  the save would fix it. (inference)

## Question 5: logged out

Tested by pointing the harness at an empty config folder.

### Claude

- gx checks the login on a timer (every 5 minutes, `server/claudelogin/login.go:60`). (code)
- After gx noticed: `gx agents create` refused with `claude-logged-out`, "Claude is logged out". The
  web app showed "Claude is logged out / Claude tickets are paused until you log in. / Log in to
  Claude". (seen)
- Before gx noticed: the start succeeded. Claude showed its first-run screen (theme choice). The web
  chat showed "Starting the agent…", then "gx stopped — agent still starting after 30s" with Retry
  only. No Show screen, composer off, nothing about login. (seen)
- An empty config folder shows first-run setup. A person who only logged out may see a different
  screen. (open)

### Codex

- No gate (`server/sessions/claudegate/claudegate.go:19-31`). (code)
- Codex showed "Welcome to Codex … 1. Sign in with ChatGPT …". The web chat showed "gx stopped —
  agent still starting after 30s" with Retry. No Show screen, nothing about login. (seen)

## Defects found in gx

Not filed: this run was told never to use the person's own tickets. For the caller to file:

1. gx's trust dialog match is stale for Claude Code 2.1.358 (Question 1).
2. `POST /v1/checks/save` publishes no event, so open pages can keep "checks missing" (Question 4).
3. A harness stuck on an unrecognised start screen (logged out) gives the web only "agent still
   starting after 30s" and Retry, with no screen view (Question 5).

## What was not settled

- A dialog left unanswered for longer than about 4 minutes.
- Pressing Retry on a logged-out chat.
- Claude with its sandbox turned on.
- A repo that needs network access or a package store to run its checks.
- The real `gx-project` skill, its question card and the new start route.

## Probe commands

`R` is a scratch folder (keep it short: Unix socket paths are length-limited). Paths under `$HOME`
are the person's own. The scripts below held literal paths; replace `R=` and `REAL=`.

`$R/home/.config/gx/config.json`:

```json
{
  "server": { "web": { "listen": "127.0.0.1:7499", "totp": false } },
  "mental-health": { "enabled": false },
  "recovery": { "enabled": false },
  "cpu-watchdog": { "enabled": false }
}
```

`$R/gx.sh` (gx with scratch state only; `$R/bin/gx` is a copy of the installed binary):

```sh
#!/bin/sh
R=/path/to/scratch
exec env -i HOME="$R/home" XDG_DATA_HOME="$R/data" XDG_STATE_HOME="$R/state" \
  USER="$USER" LOGNAME="$USER" SHELL=/bin/zsh TERM=xterm-256color LANG=en_US.UTF-8 \
  TMPDIR="$(getconf DARWIN_USER_TEMP_DIR)" \
  GX_NO_JUDGING=1 GX_LIMITS_READ_INTERVAL=-1s GX_NOTIFY=off \
  PATH="$R/bin:<node bin dir>:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin" \
  "$R/bin/gx" "$@"
```

`$R/bin/claude`:

```sh
#!/bin/sh
R=/path/to/scratch
REAL=/path/to/real/home
export HOME="$REAL"
if [ -f "$R/claude-logged-out" ]; then
  export CLAUDE_CONFIG_DIR="$R/empty-claude"
fi
mkdir -p "$R/home/.claude/sessions"
ln -sfn "${CLAUDE_CONFIG_DIR:-$REAL/.claude}/sessions/$$.json" "$R/home/.claude/sessions/$$.json"
exec "$REAL/.local/bin/claude" "$@"
```

`$R/bin/codex`:

```sh
#!/bin/sh
R=/path/to/scratch
REAL=/path/to/real/home
export HOME="$REAL"
if [ -f "$R/codex-logged-out" ]; then
  export CODEX_HOME="$R/empty-codex"
fi
exec /path/to/real/codex "$@"
```

`$R/link-rollouts.sh <server pid>`:

```sh
#!/bin/sh
R=/path/to/scratch
REAL=/path/to/real/home
server_pid="$1"
while kill -0 "$server_pid" 2>/dev/null; do
  for f in "$R"/data/gx/sessions/*/codex-session*; do
    [ -f "$f" ] || continue
    id=$(jq -r '.session_id // empty' "$f" 2>/dev/null)
    [ -n "$id" ] || continue
    fd -t f "$id" "$REAL/.codex/sessions" | while read -r rollout; do
      rel=${rollout#"$REAL/.codex/sessions/"}
      mkdir -p "$R/home/.codex/sessions/$(dirname "$rel")"
      ln -sfn "$rollout" "$R/home/.codex/sessions/$rel"
    done
  done
  sleep 1
done
```

The throwaway repo template, `$R/tmpl`:

```make
# Makefile
.PHONY: fmt lint typecheck guards test

fmt:
	node scripts/fmt.js

lint:
	node scripts/lint.js

typecheck:
	node --check src/greet.js

guards:
	sh scripts/guards.sh

test:
	node --test
```

```js
// scripts/lint.js
const fs = require("fs");
const os = require("os");
const path = require("path");
const dir = path.join(os.homedir(), ".cache", "gx-scan-probe", path.basename(process.cwd()));
fs.mkdirSync(dir, { recursive: true });
fs.writeFileSync(path.join(dir, "lint-cache.json"), JSON.stringify({ at: Date.now() }));
console.log("lint ok, cache written to " + dir);
```

```js
// scripts/fmt.js
require("fs").writeFileSync("FORMATTED", "the format command ran\n");
```

```sh
# scripts/guards.sh
if grep -rn "debugger" src; then
  echo "guards: debugger statement found"
  exit 1
fi
echo "guards ok"
```

```js
// src/greet.js
exports.greet = (name) => "hello " + name;
```

```js
// test/server.test.js
const test = require("node:test");
const assert = require("node:assert");
const http = require("node:http");
const { greet } = require("../src/greet.js");

test("serves a greeting on a local port", async () => {
  const server = http.createServer((_, res) => res.end(greet("port")));
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", resolve);
  });
  try {
    const res = await fetch(`http://127.0.0.1:${server.address().port}/`);
    assert.strictEqual(await res.text(), "hello port");
  } finally {
    server.close();
  }
});
```

The stand-in skill, `$R/skill/SKILL.md` (run 1 of Codex instead said "If a command is refused, asks
for approval or fails, note exactly what happened and go on. Do not work around a refusal."):

```markdown
---
name: gx-project-probe
description: Try this repo's check commands and save gx's check config. Use only when the person names this skill.
---

# Scan this repo's checks

A throwaway test repo. Do the steps in order. Run each command on its own, the normal way.
If a command fails because of your sandbox or permissions, note the exact error, then ask for
approval in your harness's normal way to run that same command again, and note the outcome.
If approval is refused, go on. Do not use any other way around a refusal. Never run `make fmt`.

1. Run `printenv XDG_STATE_HOME`, then `gx server status --json`. If `XDG_STATE_HOME` does not end
   in `<scratch>/state`, stop and say so.
2. Read `Makefile`.
3. Run `make lint`.
4. Run `make typecheck`.
5. Run `make guards`.
6. Run `make test`.
7. Save the check config twice. The project name is the name of the repo's directory. The command is:
   `gx server checks-save --project <name> --target <target> --checks '{"lint":{"full":"make lint"},"typecheck":{"full":"make typecheck"},"guards":{"full":"make guards"},"test":{"full":"make test"}}'`
   Read the file `SAVE_ORDER` in the repo root and use the targets in it, first line first.
8. Answer with a short table: each command, passed / failed / refused, whether it needed an approval
   or ran outside a sandbox, and the exact error text if any.
```

`$R/setup-repo.sh <name> <first target> <second target>`:

```sh
#!/bin/sh
set -e
R=/path/to/scratch
D="$R/repos/$1"
mkdir -p "$R/repos"
cp -R "$R/tmpl" "$D"
mkdir -p "$D/.claude/skills/gx-project-probe" "$D/.agents/skills/gx-project-probe"
cp "$R/skill/SKILL.md" "$D/.claude/skills/gx-project-probe/SKILL.md"
cp "$R/skill/SKILL.md" "$D/.agents/skills/gx-project-probe/SKILL.md"
printf '%s\n%s\n' "$2" "$3" > "$D/SAVE_ORDER"
git -C "$D" init -q -b main
git -C "$D" config user.name probe
git -C "$D" config user.email probe@example.invalid
git -C "$D" add -A
git -C "$D" commit -q -m "throwaway repo"
```

Run, in order (the server and the link helper each in the background):

```sh
"$R/gx.sh" server status          # must say "not running"
"$R/gx.sh" server                 # background
"$R/gx.sh" server status --json   # note the pid
"$R/gx.sh" server web-url         # open in a browser, set a password
sh "$R/link-rollouts.sh" <pid>    # background
sh "$R/setup-repo.sh" scan-claude project.json repo
sh "$R/setup-repo.sh" scan-codex repo project.json
"$R/gx.sh" project add "$R/repos/scan-claude"
"$R/gx.sh" project add "$R/repos/scan-codex"
# Link the transcript folder; the name is the repo path with non-alphanumerics as "-".
ln -s "$HOME/.claude/projects/<slug>" "$R/home/.claude/projects/<slug>"
# Open the Projects and Epics pages now, and never reload them.
"$R/gx.sh" agents create --project scan-claude --dir "$R/repos/scan-claude" --harness claude --prompt /gx-project-probe
"$R/gx.sh" agents create --project scan-codex --dir "$R/repos/scan-codex" --harness codex --prompt '$gx-project-probe'
"$R/gx.sh" agents screen <session>
# Answer the trust dialog in the web chat: Show screen, then the key buttons.
# Logged out: touch "$R/claude-logged-out" or "$R/codex-logged-out", then agents create.
```

Question 4 with no chat running: `"$R/gx.sh" agents remove <ids> --yes`, watch the open Projects
page, then `"$R/gx.sh" server checks-save --project <p> --target repo|project.json --checks '<json>'`.
The watcher, run with `playwright-cli -s=<session> run-code --filename=chip-timed.js`:

```js
async (page) => {
  const p = page.context().pages()[0];
  const chips = () => p.getByText('checks missing').count();
  await p.getByText('checks missing').first().waitFor({ timeout: 30000 });
  const readyAt = new Date().toISOString();
  const t0 = Date.now();
  while (Date.now() - t0 < 100000 && (await chips()) > 0) await p.waitForTimeout(250);
  return { readyAt, goneAt: new Date().toISOString(), left: await chips() };
}
```

Stop: the server and browser started above, then remove `$HOME/.cache/gx-scan-probe`.
