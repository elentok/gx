import { readdir, readFile, rm, writeFile } from "node:fs/promises"
import { join } from "node:path"
import type { Locator, Page } from "@playwright/test"
import type { SessionInfo } from "../src/generated/server"
import { expect, nav, test, type Fixture } from "./fixture"
import {
  closeComposerMenu,
  go,
  moreActions,
  openComposerMenu,
  pickView,
  sessions,
} from "./agentsKit"

const LEADER = "ControlOrMeta+e"
const TOKEN_COST_WARNING =
  "Changing the model costs tokens. The whole chat is sent again at the new model's price."

/** The launch log of every session in a harness's fake dir, keyed by the log's file name: one argv per line. */
async function launches(dir: string) {
  const out: Record<string, string[]> = {}
  for (const name of await readdir(dir)) {
    if (name.endsWith(".launches")) {
      out[name.replace(/\.launches$/, "")] = (await readFile(join(dir, name), "utf8"))
        .split("\n")
        .filter(Boolean)
    }
  }
  return out
}

/** The parts of the fakes' config these flows edit. */
interface FakeConfig {
  models: { value: string; behaviour?: string }[]
  modelsFail?: boolean
}

/** Rewrites the fakes' config: `patch` edits the parsed JSON. */
async function editFakes(fixture: Fixture, patch: (cfg: FakeConfig) => void) {
  const path = fixture.modelFakes!.fake_config
  const cfg = JSON.parse(await readFile(path, "utf8"))
  patch(cfg)
  await writeFile(path, JSON.stringify(cfg))
}

/** Opens a chat and its picker with the Leader chord, and waits for the model list to arrive. */
async function openPicker(page: Page, session: SessionInfo, rows = 2) {
  await go(page, `#/agents/${session.id}`)
  await expect(page.getByRole("form", nav("Composer"))).toBeVisible()
  await expect(async () => {
    await page.keyboard.press(LEADER)
    await page.keyboard.press("m")
    await expect(page.getByRole("dialog", nav("Choose model"))).toBeVisible({ timeout: 1_000 })
  }).toPass({ timeout: 10_000 })
  const dialog = page.getByRole("dialog", nav("Choose model"))
  // The list shows a short set with a "More models" row, so `rows` is a minimum.
  await expect
    .poll(() => dialog.getByRole("radiogroup", nav("Model")).getByRole("radio").count(), {
      timeout: 15_000,
    })
    .toBeGreaterThanOrEqual(rows)
  return dialog
}

/** The server's SessionStateToken, as the page builds it. */
function stateToken(s: SessionInfo) {
  const nanos = (/\.(\d+)/.exec(s.status_changed_at)?.[1] ?? "").padEnd(9, "0").slice(0, 9)
  const seconds = Math.floor(Date.parse(s.status_changed_at.replace(/\.\d+/, "")) / 1000)
  return `${s.id}:${s.status.state}:${BigInt(seconds) * 1_000_000_000n + BigInt(nanos)}`
}

// The model picker over the `model-switch` scenario: an idle Codex chat on an outdated model and two idle Claude chats.
test("205. Model switch", async ({ page, start }) => {
  // The server matches a session's model against the global tiers only, so the lagging alias is set there too.
  const fixture = await start("model-switch", {
    autoAdvanceDelay: "1h",
    config: { "agents.claude.model": "fable", "agents.codex.model": "gpt-5.4-codex" },
  })
  const fakes = fixture.modelFakes!
  const chats = (await sessions(fixture)).filter((s) => !s.design)
  const codex = chats.find((s) => s.harness === "codex")!
  const [claude, claudeFresh] = chats.filter((s) => s.harness !== "codex")
  const claudeWorking = chats.find((s) => s.harness !== "codex" && s.status.state === "working")!
  await page.setViewportSize({ width: 1280, height: 800 })

  // The picker's rows, filter, keys and Esc are pinned in ModelPickerHost.test.tsx. Here: a pick only stages,
  // Switch is off until the pick differs, Cancel drops it, and Switch on a chat with history asks first.
  // The held launch keeps the chat busy for the next steps.
  await editFakes(fixture, (cfg) => {
    for (const m of cfg.models) if (m.value === "gpt-5.4-codex") m.behaviour = "hold"
  })
  const composerForm = page.getByRole("form", nav("Composer"))
  const composerBox = composerForm.getByRole("textbox")
  // The shared confirm: its title is "Switch to <model>?" and its button reads "Switch model" plus a key hint.
  const confirm = page.getByRole("alertdialog", { name: /^Switch to .*\?$/ })
  // The busy note sits in the picker's outer dialog, above "Choose model".
  const note = page.getByRole("dialog", nav("Choose model")).getByRole("status")
  const confirmSwitch = confirm.getByRole("button", { name: /^Switch model/ })
  // One click on the footer model button opens the picker while the message box has focus.
  await go(page, `#/agents/${codex.id}`)
  await composerBox.focus()
  await expect(composerBox).toBeFocused()
  await page.getByTestId("model-name-button").click()
  await expect(page.getByRole("dialog", nav("Choose model"))).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(page.getByRole("dialog", nav("Choose model"))).toHaveCount(0)
  // The same for the other band buttons. A lost click shows nothing: the box shrinks and moves the button.
  const bandClick = async (
    button: string,
    opened: Locator,
    close = () => page.keyboard.press("Escape"),
  ) => {
    await composerBox.focus()
    await expect(composerBox).toBeFocused()
    await page.getByRole("button", nav(button)).click()
    await expect(opened).toBeVisible()
    // The layer takes focus a frame after it shows; an earlier Escape is lost.
    await expect.poll(() => opened.evaluate((el) => el.contains(document.activeElement))).toBe(true)
    await close()
    await expect(opened).toHaveCount(0)
  }
  await bandClick("Context", page.getByRole("dialog", nav("Context usage")))
  await bandClick("Cost details", page.getByRole("dialog", nav("Cost details")))
  await bandClick("Composer menu", page.getByRole("menu"))
  // A composer's large editor closes on Done only.
  await bandClick(
    "Open the note in a large editor",
    page.getByRole("dialog").filter({ has: page.getByRole("textbox") }),
    () => page.getByRole("button", nav("Done")).click(),
  )
  let dialog = await openPicker(page, codex)
  const switchButton = dialog.getByRole("button", nav("Switch"))
  const disabledReason = dialog.getByText("Pick another model or effort")
  const higher = dialog.getByRole("button", nav("Higher effort"))
  await expect(switchButton).toBeDisabled()
  await expect(disabledReason).toBeVisible()
  const footerBefore = (await page.getByTestId("footer-line").textContent()) ?? ""
  await higher.click()
  await expect(switchButton).toBeEnabled()
  await expect(disabledReason).toHaveCount(0)
  await expect(page.getByTestId("footer-line")).toHaveText(footerBefore)
  await dialog.getByRole("button", nav("Lower effort")).click()
  await expect(switchButton).toBeDisabled()
  await expect(disabledReason).toBeVisible()
  // Cancel drops the pick.
  await higher.click()
  await dialog.getByRole("button", nav("Cancel")).click()
  await expect(dialog).toHaveCount(0)
  dialog = await openPicker(page, codex)
  await expect(switchButton).toBeDisabled()
  await higher.click()
  await switchButton.click()
  await expect(confirm.getByText(TOKEN_COST_WARNING)).toBeVisible()
  await confirmSwitch.click()
  await expect(dialog).toHaveCount(0)
  await expect(composerBox).toBeFocused()
  await expect(async () => {
    const logs = await launches(fakes.codex_dir)
    expect(Object.values(logs).map((l) => l.length)).toEqual([2])
    expect(Object.values(logs)[0][1]).toContain("gpt-5.4-codex")
    expect(Object.values(logs)[0][1]).toContain("high")
  }).toPass({ timeout: 15_000 })

  // Stories 15, 16: with the agent working the picker is disabled with the busy note, and the route refuses.
  dialog = await openPicker(page, codex)
  await expect(note).toHaveText("The agent is working. Wait until it is idle to switch.")
  await expect(dialog.getByRole("searchbox", nav("Filter models"))).toBeDisabled()
  await expect(dialog.getByRole("radio").first()).toBeDisabled()
  await expect(higher).toBeDisabled()
  await expect(switchButton).toBeDisabled()
  await expect(dialog.getByRole("button", nav("Close"))).toBeVisible()
  await expect(dialog.getByRole("button", nav("Cancel"))).toHaveCount(0)
  // While the switch runs the footer model name is plain text with the hint.
  await expect(page.getByTestId("switching-hint")).toBeVisible()
  await expect(page.getByTestId("model-name-button")).toHaveCount(0)
  const busy = (await sessions(fixture)).find((s) => s.id === codex.id)!
  expect(busy.status.state).not.toBe("idle")
  const refused = await page.request.post(new URL("/v1/sessions/switch", page.url()).href, {
    data: { id: busy.id, state: stateToken(busy), model: "gpt-5.5-codex", effort: "high" },
  })
  expect(refused.status()).toBeGreaterThanOrEqual(400)
  expect(refused.status()).toBeLessThan(500)
  await page.keyboard.press("Escape")
  await expect(dialog).toHaveCount(0)

  // After a stop the note asks for a resume, and Switch stays disabled.
  // The held launch is released first, so the stop ends a running agent and the session can resume later.
  const [codexKey] = Object.keys(await launches(fakes.codex_dir))
  await writeFile(join(fakes.codex_dir, `${codexKey}.release`), "")
  await expect(async () => {
    expect((await sessions(fixture)).find((s) => s.id === codex.id)!.status.state).toBe("idle")
  }).toPass({ timeout: 20_000 })
  await fixture.cli("agents", "stop", codex.id)
  dialog = await openPicker(page, codex)
  await expect(note).toHaveText("Resume the session to switch.")
  await expect(switchButton).toBeDisabled()
  await page.keyboard.press("Escape")
  await expect(dialog).toHaveCount(0)

  await editFakes(fixture, (cfg) => {
    for (const m of cfg.models) delete m.behaviour
  })

  // Stories 20, 21, 23: a held switch logs "Switching to", the footer shows the target with a hint and the box is
  // disabled. After the release the log reads "Switched to" and the footer keeps the chosen model and effort.
  const setBehaviour = (model: string, behaviour: string, errorCode?: string) =>
    editFakes(fixture, (cfg) => {
      for (const m of cfg.models) {
        if (m.value === model) Object.assign(m, { behaviour, errorCode })
      }
    })
  // `history` is whether the chat has turns: Switch then asks first, and the answer is "Switch model".
  const startSwitch = async (
    session: SessionInfo,
    _harness: "claude" | "codex",
    row: RegExp,
    explicitHistory?: boolean,
  ) => {
    // Chats gain history as the flow sends messages, so unless the call names it, ask the server.
    const history =
      explicitHistory ?? !!(await sessions(fixture)).find((s) => s.id === session.id)?.has_history
    const picker = await openPicker(page, session)
    // Older and fresher models sit behind "More models".
    const more = picker.getByRole("button", { name: /^More models/ })
    if (await more.count()) await more.click()
    await picker.getByRole("radio", { name: row }).click()
    await picker.getByRole("button", nav("Switch")).click()
    if (history) await confirmSwitch.click()
    else await expect(confirm).toHaveCount(0)
    await expect(picker).toHaveCount(0)
  }
  const switchLine = page.getByTestId("switch-line")
  const footer = page.getByTestId("footer-line")
  // The prompt box is the Send button: it is off while a switch runs, with text typed.
  const sendButton = composerForm.getByRole("button", { name: /^Send/ })
  const boxOff = async () => {
    await composerForm.getByRole("textbox").fill("hello")
    await expect(sendButton).toBeDisabled()
  }
  const boxOn = async () => {
    await composerForm.getByRole("textbox").fill("hello")
    await expect(sendButton).toBeEnabled()
  }
  const agentModel = async (s: SessionInfo) =>
    (await sessions(fixture)).find((x) => x.id === s.id)!.model
  // The fake logs by its conversation id, which the session list does not show: the chat's log is the one that grows.
  const lengths = async () =>
    Object.fromEntries(
      Object.entries(await launches(fakes.claude_dir)).map(([k, v]) => [k, v.length]),
    )
  let claudeKey = ""
  const claudeLog = async () => (await launches(fakes.claude_dir))[claudeKey] ?? []

  await setBehaviour("claude-fable-5-2", "hold")
  const seen = await lengths()
  await startSwitch(claude, "claude", /Fable 5\.2/)
  await expect(async () => {
    const grown = Object.entries(await lengths()).filter(([k, n]) => n > (seen[k] ?? 0))
    expect(grown).toHaveLength(1)
    claudeKey = grown[0][0]
  }).toPass({ timeout: 15_000 })
  await expect(switchLine).toHaveText("Switching to Claude Fable 5.2…")
  await expect(footer).toContainText("Fable")
  await expect(page.getByTestId("switching-hint")).toBeVisible()
  await boxOff()
  await writeFile(join(fakes.claude_dir, `${claudeKey}.release`), "")
  await expect(switchLine).toHaveText("Switched to Claude Fable 5.2.")
  await expect(page.getByTestId("switching-hint")).toHaveCount(0)
  await expect(footer).toContainText("Fable 5.2")
  await boxOn()
  const oldModel = await agentModel(claude)
  expect(oldModel).toContain("fable-5-2")

  // Story 22 (a): the new process exits at start. The old model stays in the footer and in the agents list, the
  // fake logs a relaunch with the old flags and the chat says so.
  await setBehaviour("opus", "exit-at-start")
  const before = (await claudeLog()).length
  await startSwitch(claude, "claude", /Opus 5\.5/)
  await expect(switchLine).toHaveText(
    "Switch to Claude Opus 5.5 failed. Still on Claude Fable 5.2.",
  )
  await expect(footer).toContainText("Fable")
  await expect(footer).not.toContainText("Opus")
  expect(await agentModel(claude)).toBe(oldModel)
  await expect(async () => {
    const log = await claudeLog()
    expect(log.length).toBe(before + 2)
    expect(log[log.length - 1]).toContain("claude-fable-5-2")
    expect(log[log.length - 2]).toContain("opus")
  }).toPass({ timeout: 15_000 })
  await boxOn()

  // Story 22 (b): the first message gets model_not_found. The same checks hold.
  // The old model's relaunch is held, so the box stays off while it runs.
  const release = join(fakes.claude_dir, `${claudeKey}.release`)
  const sendMessage = async (text: string) => {
    await composerForm.getByRole("textbox").fill(text)
    await sendButton.click()
  }
  await setBehaviour("opus", "model-not-found")
  await startSwitch(claude, "claude", /Opus 5\.5/)
  await expect(switchLine).toHaveText("Switched to Claude Opus 5.5.")
  await rm(release, { force: true })
  await setBehaviour("claude-fable-5-2", "hold")
  await setBehaviour("fable", "hold")
  await sendMessage("are you there?")
  await expect(switchLine).toHaveText("Switching back to Claude Fable…")
  await boxOff()
  await writeFile(release, "")
  await expect(switchLine).toHaveText("Switch to Claude Opus 5.5 failed. Still on Claude Fable.")
  await expect(footer).toContainText("Fable")
  await expect(footer).not.toContainText("Opus")
  expect(await agentModel(claude)).toContain("fable")
  await expect(async () => {
    expect((await claudeLog()).at(-1)).toContain("fable")
  }).toPass({ timeout: 15_000 })
  await boxOn()

  // A fake error of another kind leaves the switch in place: no rollback line.
  await setBehaviour("claude-fable-5-2", "")
  await setBehaviour("opus", "error", "overloaded")
  await startSwitch(claude, "claude", /Opus 5\.5/)
  await expect(switchLine).toHaveText("Switched to Claude Opus 5.5.")
  await sendMessage("still there?")
  await expect(footer).toContainText("Opus")
  await expect(switchLine).toHaveText("Switched to Claude Opus 5.5.")

  // Story 22 (b) on Codex: the rollout's error form. The chat shows no error failure and the menu no "switched by hand".
  await setBehaviour("gpt-5.4-codex", "")
  await fixture.cli("agents", "resume", codex.id)
  await setBehaviour("gpt-5.5-codex", "model-not-found")
  await expect(async () => {
    expect((await sessions(fixture)).find((s) => s.id === codex.id)!.status.state).toBe("idle")
  }).toPass({ timeout: 20_000 })
  await startSwitch(codex, "codex", /GPT-5\.5-Codex/)
  await expect(footer).toContainText("GPT-5.5-Codex")
  await sendMessage("are you there?")
  await expect(switchLine).toHaveText(
    "Switch to Codex GPT-5.5-Codex failed. Still on Codex GPT-5.4-Codex.",
  )
  await expect(footer).toContainText("GPT-5.4-Codex")
  await boxOn()
  await expect(page.getByText("Agent hit an error")).toHaveCount(0)
  expect(await agentModel(codex)).toContain("5.4")
  await moreActions(page).click()
  const sessionMenu = page.getByRole("menu", nav("More actions"))
  await expect(sessionMenu).toBeVisible()
  await expect(sessionMenu).not.toContainText("switched by hand")
  await page.keyboard.press("Escape")

  // Stories 36, 37: a chat with no history switches with no confirm, focus lands on the composer, and the footer
  // model button opens the picker.
  await setBehaviour("gpt-5.5-codex", "")
  await setBehaviour("opus", "")
  const modelButton = page.getByTestId("model-name-button")
  // The page re-renders while a switch settles, which can close the picker under the click: click again.
  const openFromFooter = () =>
    expect(async () => {
      if (!(await dialog.isVisible())) await modelButton.click()
      await expect(dialog).toBeVisible({ timeout: 1_000 })
    }).toPass({ timeout: 10_000 })
  await go(page, `#/agents/${claudeFresh.id}`)
  await expect(modelButton).toBeVisible({ timeout: 15_000 })
  await startSwitch(claudeFresh, "claude", /Fable 5\.2/, false)
  await expect(composerBox).toBeFocused()
  await expect(footer).toContainText("Fable")
  await startSwitch(claudeFresh, "claude", /mystery-model/, false)
  await expect(footer).toContainText("mystery-model")
  await expect(modelButton).toBeVisible()
  await openFromFooter()
  await page.keyboard.press("Escape")
  await expect(dialog).toHaveCount(0)

  // Story 33: while the agent works (the fixture's slow Claude chat) the picker is off with the wait note.
  await go(page, `#/agents/${claudeWorking.id}`)
  await openFromFooter()
  await expect(note).toHaveText("The agent is working. Wait until it is idle to switch.")
  await expect(switchButton).toBeDisabled()
  await page.keyboard.press("Escape")

  // Stories 28, 29, 41: the design session's picker names its tier and links to the Models settings; the switch
  // leaves Settings alone, and the Models section notes the lagging alias but not a Codex model.
  const design0 = (await sessions(fixture)).find((s) => s.design)!
  await go(page, `#/agents/${design0.id}`)
  // The design session has open questions, so its chat starts in Questions, with no composer.
  await pickView(page, "Chat")
  await openFromFooter()
  await expect(dialog.getByText(/Settings use .* for the .* tiers?/)).toBeVisible()
  // The picker re-mounts while the design session's state ticks, so a stability-checked click never lands.
  await dialog.getByRole("link", nav("Open Models settings")).dispatchEvent("click")
  await expect(page).toHaveURL(/#\/settings\/s\/models/)
  const notes = page.getByTestId("alias-note")
  await expect(notes.first()).toContainText("fable resolves to claude-fable-5-1")
  await expect(page.getByText("gpt-5.4-codex resolves")).toHaveCount(0)

  // Story 43: a switch on the design session stops the auto-advance countdown and the auto-queue one. The page's
  // notice is the "Switched to" line; the server's "Countdown stopped" text is an OS banner, not page text.
  // A refused switch (a stale state token) leaves the countdown running. After the switch the session runs on the
  // switched model.
  await setBehaviour("opus", "")
  const design = (await sessions(fixture)).find((s) => s.design)!
  await go(page, "#/d/demo:switch-design")
  const questions = page.getByRole("group", nav("Questions"))
  await questions.getByRole("button", { name: /SQLite/ }).click()
  await questions.getByRole("button", { name: /Yes/ }).click()
  await page.getByRole("button", nav("Send answers")).click()
  const advancing = page.getByText(/Continuing in/)
  await expect(advancing).toBeVisible({ timeout: 30_000 })
  // The route wants the page's Origin; a refusal is a 200 with `refused`.
  const postSwitch = async (data: Record<string, string>) => {
    const res = await page.request.post(new URL("/v1/sessions/switch", page.url()).href, {
      data,
      headers: { Origin: new URL(page.url()).origin },
    })
    const body = await res.text()
    expect(res.ok(), body).toBe(true)
    return JSON.parse(body) as { refused?: boolean }
  }
  const stale = await postSwitch({
    id: design.id,
    state: `${design.id}:idle:1`,
    model: "claude-fable-5-2",
    effort: "medium",
  })
  expect(stale.refused).toBe(true)
  await expect(advancing).toBeVisible()
  // The design chat's composer is off, so the chord has no focus to start from: the footer's model button opens the
  // picker; the confirm shows when the session has history.
  await go(page, `#/agents/${design.id}`)
  await openFromFooter()
  await dialog.getByRole("radio", { name: /Fable 5\.2/ }).click()
  await dialog.getByRole("button", nav("Switch")).click()
  if ((await sessions(fixture)).find((s) => s.id === design.id)?.has_history) {
    await confirmSwitch.click()
  }
  await expect(dialog).toHaveCount(0)
  // Only a page that was open while the switch ran shows this line, so read it here, not after navigating.
  await expect(page.getByTestId("switch-line")).toHaveText("Switched to Claude Fable 5.2.")
  await go(page, "#/d/demo:switch-design")
  await expect(page.getByRole("region", nav("Chat"))).toContainText("the scripted run is over")
  await expect(advancing).toHaveCount(0)
  // The restarted session runs on the switched model, in the session info and the header name.
  await expect(async () => {
    expect((await sessions(fixture)).find((s) => s.id === design.id)!.model).toContain("fable-5-2")
  }).toPass({ timeout: 15_000 })
  await expect(page.getByTestId("model-name-button")).toContainText("Fable")
  // Story 29: the switch changed the session only, not Settings.
  expect((await fixture.cli("config", "get", "agents.claude.model")).trim()).toBe("fable")

  // Story 44: a design session already on the newest model still has the footer button, and it opens the switcher.
  await go(page, `#/agents/${design.id}`)
  await expect(footer).toContainText("Fable")
  await openFromFooter()
  await page.keyboard.press("Escape")
  await go(page, "#/d/demo:switch-design")

  // The same with the auto-queue countdown: the session is on the newest model now, so no
  // footer popover or chord offers a switch, and the route does it.
  const menu = await openComposerMenu(page)
  await menu.getByRole("menuitemcheckbox", { name: /^Auto-queue/, checked: false }).click()
  await closeComposerMenu(page)
  await fixture.cli("tickets", "set", "demo:switch-design", "--design-step", "branch")
  const queuing = page.getByText(/Queuing switch-design in \d+s/)
  await expect(queuing).toBeVisible()
  await expect(async () => {
    const idle = (await sessions(fixture)).find((s) => s.id === design.id)!
    expect(idle.status.state).toBe("idle")
    const res = await postSwitch({
      id: idle.id,
      state: stateToken(idle),
      model: "opus",
      effort: "medium",
    })
    expect(res.refused).toBeFalsy()
  }).toPass({ timeout: 15_000 })
  await go(page, "#/d/demo:switch-design")
  await expect(queuing).toHaveCount(0)

  // Story 19: with the model query failing, the server keeps its last good list, so the picker still lists
  // it. (A page that never got a list shows only the current model while it loads; that state is transient,
  // so a flow cannot wait on it.)
  await editFakes(fixture, (cfg) => {
    cfg.modelsFail = true
  })
  dialog = await openPicker(page, claudeFresh, 1)
  await expect(dialog.getByRole("radio", { name: /mystery-model/ })).toContainText("mystery-model")
  await page.keyboard.press("Escape")
  await editFakes(fixture, (cfg) => {
    cfg.modelsFail = false
  })

  // Story 44: on a phone with the keyboard up (the visual viewport shrunk to 508, as probe 06 did) the picker fits
  // inside it, and the stepper and the buttons are reachable.
  await page.setViewportSize({ width: 390, height: 844 })
  // A Codex chat has effort levels, so the stepper exists.
  await go(page, `#/agents/${codex.id}`)
  await page.evaluate(() => {
    Object.defineProperty(window.visualViewport, "height", { get: () => 508, configurable: true })
    window.visualViewport!.dispatchEvent(new Event("resize"))
  })
  await openFromFooter()
  const sheet = page.getByRole("dialog", nav("Choose model"))
  await expect(sheet).toBeVisible()
  await expect(async () => {
    const box = (await sheet.boundingBox())!
    expect(box.y).toBeGreaterThanOrEqual(0)
    expect(box.y + box.height).toBeLessThanOrEqual(508)
  }).toPass({ timeout: 5_000 })
  const reachable = async (name: string) => {
    const button = sheet.getByRole("button", nav(name))
    await button.scrollIntoViewIfNeeded()
    const box = (await button.boundingBox())!
    expect(box.y + box.height).toBeLessThanOrEqual(508)
    await expect(button).toBeVisible()
  }
  await reachable("Higher effort")
  await reachable("Cancel")
  await reachable("Switch")
})
