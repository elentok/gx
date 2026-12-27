# Does the cleanup agent's ticket page lead to its chat

Ticket `gx:cleanup-ui/13`, claim C25 of the map. Read and run at commit `9b643f6b0`, with the
`cleanup` fixture scenario and the fake `claude`. Not run with a real Claude agent.

## Answer

The ticket page **does not show the chat**. While the agent is alive it has a **Goto agent** button
that opens the chat page. After the run ends the button is gone, and the chat page says "Agent not
found".

So "Open its chat" cannot point at the ticket page as it is. While the agent is alive it can point at
`#/agents/queue-<project>~one-offs~<NN>`. Once the run has ended, no web URL tried here shows the chat.

Recommendation: show "Open its chat" only while the agent has a live session row. Before and after
that, link to the ticket page (`#/t/<project>:one-offs/<NN>`) with a different label.

## What each moment showed

| Moment | Ticket page `#/t/demo:one-offs/01` | Chat page `#/agents/queue-demo~one-offs~01` |
| --- | --- | --- |
| Queued, not started (queue paused) | `Open`, `eligible`, description. No Goto agent. | "Agent not found" |
| Running (held) | `Claimed`, `Screen`, `Goto agent`, description, runs. No chat text. | The chat: the launch prompt and "Working" |
| Asking a question (live) | `Paused · Waiting for your answer`, `Screen`, `Goto agent`, the question, `Answer question` | The chat page |
| Ended (`Done`) | `Screen`, result, iteration summaries, runs. No Goto agent, no chat. | "Agent not found" |

- A chat page opened before the start changed to the chat by itself after the queue resumed, with
  no reload.
- After the end, `#/agents/<conversation id>` (the id in the iteration summary) also says "Agent not
  found", and `#/agents` says "No chats yet".
- After the end, `Screen` opens a terminal screen capture, not a chat. With the fake it held only the
  welcome screen and an empty input box.

Sources: the runs under [Probe commands](#probe-commands).

## Why

- The ticket page offers Goto agent only for a session row with this ticket that has not exited
  (`webui/src/ticket/TicketPage.tsx:73`, button near line 145). It never renders chat messages.
- A Queue agent's session id is built from the ticket address:
  `queue-<project>~<epic>~<NN>` (`AgentID`, `server/queue/queueagents.go:22`).
- The row lives only as long as the run's registry entry. A finish or a stop drops it, and a paused
  ticket's live agent keeps it (comment on `AgentRows`, `server/queue/queueagents.go:38`).
- The chat read finds a Queue agent only among those live rows (`ReadableSession`,
  `server/sessions/sessioninfo.go:79`).

## How the page would know the URL

- `POST /v1/cleanup/agent` already answers with the ticket address:
  `{"address":"demo:one-offs/01","status":"queued"}`. The handler returns `wire.OneOffResult`
  (`server/cleanup/agent.go:15`).
- A second press while the ticket is live also answers with the address, with `"refused":true` and
  `"reason":"duplicate-live"`.
- The web client types this answer as `CleanupWriteResult`, which has no `address` field
  (`webui/src/cleanup/cleanup.ts`, `server/wire/ops/cleanup.go:96`). The page shows nothing on
  success today.
- The cleanup report (`GET /v1/cleanup`) has only `project`, `epics`, `worktrees` and `attic_refs`.
  So after a reload the page does not know that an agent is running.
- Suggested (not built): add the live agent's ticket address to the report. The server can find it
  by the Unique key `cleanup-agent:<project>` (`server/cleanup/agent.go:36`, `liveDuplicate` in
  `server/queue/oneoff.go`). The page then takes the snapshot session whose `ticket` equals that
  address and links to `#/agents/<session.id>`. This avoids building the id format in the web code.

## Limits

- Fake `claude` only. Whether a real agent stays alive while its question waits was not probed. The
  page follows the live session row either way.
- A server restart and a Codex agent were not probed.

## Probe commands

Variables:

```
WT=<a worktree of this repo at 9b643f6b0>
SCRATCH=<an empty scratch directory>
```

Temporary fixture change for run A only, **not committed**. In
`testutil/gxfixture/spec/standalone/cleanup.go`, so the fake holds and then finishes:

```
- Behaviour: map[string]string{project + ":one-offs/01": agentfake.BehaviourAsk},
+ Behaviour: map[string]string{project + ":one-offs/01": agentfake.BehaviourFinish},
```

Every `playwright-cli` call runs from `$WT` (the browser session is found from the directory). The
fixture's `env` entries come from its JSON line, and `FXENV` below stands for them:

```
jq -r '.env[], .gx, .web_url, .hold_file, .pid' $SCRATCH/fx.json
FXENV="HOME=... XDG_DATA_HOME=... XDG_STATE_HOME=... XDG_CONFIG_HOME=... GX_SERVER_ENV_FILE=..."
```

Run A (running and ended). Run the first line as a background call:

```
cd $WT && go run ./testutil/gxfixture --web-build --hold cleanup > $SCRATCH/fx.json
until [ -s $SCRATCH/fx.json ]; do sleep 2; done
go run ./testutil/gxfixture open cleanup
env $FXENV <gx> server queue pause
playwright-cli -s=<session> run-code "async page => { await page.goto('<web_url>/#/cleanup'); await page.getByRole('button', { name: 'Start cleanup agent' }).click(); await page.waitForTimeout(3000); return await page.locator('body').innerText() }"
env $FXENV <gx> server queue resume
playwright-cli -s=<session> run-code "async page => { await page.goto('<web_url>/#/t/demo:one-offs/01'); await page.getByRole('button', { name: 'Goto agent' }).click(); await page.waitForTimeout(2000); return { url: page.url(), text: await page.locator('body').innerText() } }"
env $FXENV <gx> server snapshot --json
rm <hold_file>
playwright-cli -s=<session> run-code "async page => { await page.goto('<web_url>/#/t/demo:one-offs/01'); await page.waitForTimeout(5000); return await page.locator('body').innerText() }"
playwright-cli -s=<session> run-code "async page => { await page.getByRole('button', { name: 'Screen' }).click(); await page.getByRole('dialog').waitFor(); await page.waitForTimeout(2000); return await page.getByRole('dialog').innerText() }"
playwright-cli -s=<session> run-code "async page => { const out = {}; for (const h of ['#/agents/queue-demo~one-offs~01', '#/agents/<conversation id>', '#/agents']) { await page.goto('<web_url>/' + h); await page.waitForTimeout(3000); out[h] = await page.locator('body').innerText() } return out }"
go run ./testutil/gxfixture stop <pid>
```

Run B (queued, asking, repeat press), with the fixture change undone. Start the fixture in the
background without `--web-build --hold`, `open` it, pause the queue as above, then run this script
with `playwright-cli -s=<session> run-code --filename=.playwright-cli/press.js`:

```js
async page => {
  const base = new URL(page.url()).origin
  await page.goto(base + '/#/cleanup')
  const button = page.getByRole('button', { name: 'Start cleanup agent' })
  await button.waitFor()
  const response = page.waitForResponse(r => r.url().includes('/v1/cleanup/agent'))
  await button.click()
  const body = await (await response).json()
  await page.goto(base + '/#/t/demo:one-offs/01')
  await page.getByText('Epic: one-offs').waitFor()
  await page.waitForTimeout(2000)
  const ticket = await page.locator('body').innerText()
  await page.goto(base + '/#/agents/queue-demo~one-offs~01')
  await page.waitForTimeout(3000)
  const agent = await page.locator('body').innerText()
  return { body, ticket, agent }
}
```

Then resume the queue (the page stays on the chat URL) and run:

```
playwright-cli -s=<session> run-code "async page => { await page.waitForTimeout(10000); const agent = await page.locator('body').innerText(); await page.goto(new URL(page.url()).origin + '/#/t/demo:one-offs/01'); await page.waitForTimeout(3000); const ticket = await page.locator('body').innerText(); const goto = await page.getByRole('button', { name: 'Goto agent' }).count(); return { agent, goto, ticket } }"
playwright-cli -s=<session> run-code "async page => { await page.goto(new URL(page.url()).origin + '/#/cleanup'); const b = page.getByRole('button', { name: 'Start cleanup agent' }); await b.waitFor(); const response = page.waitForResponse(r => r.url().includes('/v1/cleanup/agent')); await b.click(); const body = await (await response).json(); const report = await page.evaluate(async () => (await fetch('/v1/cleanup?project=demo')).json()); return { body, reportKeys: Object.keys(report) } }"
playwright-cli -s=<session> close
go run ./testutil/gxfixture stop <pid>
```
