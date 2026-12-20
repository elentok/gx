import { appendFile } from "node:fs/promises"
import { basename } from "node:path"
import type { Page } from "@playwright/test"
import type { SessionInfo } from "../src/generated/server"
import { ask, chatOf, go, sessions } from "./agentsKit"
import { expect, type Fixture } from "./fixture"

const footer = (page: Page) => page.getByTestId("footer-line")
const figure = (page: Page) => footer(page).getByRole("button", { name: "Cost details" })
const dialog = (page: Page) => page.getByRole("dialog", { name: "Cost details" })
const notes = (page: Page) => dialog(page).getByTestId("cost-notes")
const disclosure = (page: Page) => dialog(page).locator("button[aria-expanded]")
const contextBadge = (page: Page) => footer(page).locator("[data-tone][aria-label='Context']")
const contextDialog = (page: Page) => page.getByRole("dialog", { name: "Context usage" })

const dollars = (n: number) => `$${n.toFixed(2)}`

/** An assistant line with a large output count, so the total moves visibly. */
const usageLine = (output: number) =>
  `${JSON.stringify({
    type: "assistant",
    timestamp: new Date().toISOString(),
    message: { model: "claude-opus-5-5", usage: { input_tokens: 10, output_tokens: output } },
  })}\n`

/**
 * Cost popover steps (stories 1 to 37) of the context-window flow: its scenario
 * also seeds the cost-popover sessions. The sessions are told apart by what the
 * wire says about them.
 */
export async function costPopoverSteps(page: Page, fixture: Fixture) {
  await page.setViewportSize({ width: 1280, height: 900 })
  const plain = (await sessions(fixture)).filter((s) => !s.queue && !s.flow)
  const key = basename(fixture.transcripts["claude-one-model"], ".jsonl")
  let found: SessionInfo | undefined
  for (const s of plain.filter((x) => x.harness === "claude")) {
    if ((await chatOf(fixture, s.id)).conversation_id === key) found = s
  }
  if (!found) throw new Error("no one-model session")
  const oneModel = found
  const multi = plain.find((s) => (s.usage?.cost?.models.length ?? 0) > 1)!
  const codex = plain.find((s) => (s.usage?.cost?.reasoning_tokens ?? 0) > 0)!
  const nochat = plain.find((s) => s.harness === "nochat")!
  const codexBare = plain.find((s) => s.harness === "codex" && s.usage?.estimated_cost == null)!

  const open = async (s: SessionInfo) => {
    await go(page, `#/agents/${s.id}`)
    await expect(footer(page)).toBeVisible()
  }
  const total = (s: SessionInfo) => `≈${dollars(s.usage!.estimated_cost!)}`
  const openPopover = async () => {
    await figure(page).click()
    await expect(dialog(page)).toBeVisible()
  }
  const closePopover = async () => {
    await figure(page).click()
    await expect(dialog(page)).toHaveCount(0)
  }

  // Stories 1 to 6, 7: each priced session has a plain-looking button; click and Tab then Enter open it.
  for (const s of [oneModel, multi, codex]) {
    await open(s)
    await expect(figure(page)).toHaveText(total(s))
    await expect(figure(page)).toHaveAttribute("data-tone", "regular")
    await expect(figure(page)).toHaveCSS("text-decoration-style", "dotted")
    await openPopover()
    await expect(dialog(page).getByText(total(s), { exact: true })).toBeVisible()
    await closePopover()
    await page.getByRole("textbox", { name: "Message" }).focus()
    for (let i = 0; i < 10; i++) {
      if (await figure(page).evaluate((el) => el === document.activeElement)) break
      // The band sits above the box, so the figure is reached backwards.
      await page.keyboard.press("Shift+Tab")
    }
    await expect(figure(page)).toBeFocused()
    await page.keyboard.press("Enter")
    await expect(dialog(page)).toBeVisible()
    await closePopover()
  }

  // The unpriced sessions (a harness that is neither, a Codex thread with no priced request) show no figure.
  for (const s of [nochat, codexBare]) {
    await open(s)
    await expect(figure(page)).toHaveCount(0)
  }

  // Stories 8 to 16, 20, 35, 36, 17 to 19: head, rows and sub-lines on the one-model session.
  await open(oneModel)
  await openPopover()
  await expect(dialog(page)).toContainText("Conversation, including subagents")
  for (const label of ["Uncached input", "Cache reads", "Cache writes", "Output"]) {
    await expect(dialog(page)).toContainText(label)
  }
  expect((await dialog(page).textContent())?.match(/\$[\d.]+\/M/g)).toHaveLength(4)
  await expect(dialog(page)).not.toContainText("one-hour writes")
  await expect(dialog(page)).not.toContainText("reasoning tokens")
  await expect(dialog(page)).not.toContainText("By model")
  await closePopover()

  // Codex: the thread scope, the reasoning line, a footer note about child threads.
  await open(codex)
  await openPopover()
  await expect(dialog(page)).toContainText("This thread only")
  await expect(dialog(page)).toContainText("reasoning tokens")
  await expect(dialog(page)).not.toContainText("one-hour writes")
  await expect(disclosure(page)).toContainText("child threads not counted")
  await disclosure(page).click()
  await expect(notes(page)).toContainText("Child threads are not counted.")
  await closePopover()

  // Stories 17, 21 to 32: the multi-model session, in the order of the wire.
  await open(multi)
  await openPopover()
  const cost = multi.usage!.cost!
  await expect(dialog(page)).toContainText("one-hour writes")
  await expect(dialog(page)).not.toContainText("reasoning tokens")
  const rows = dialog(page).getByTestId("model-row")
  await expect(rows).toHaveCount(cost.models.length)
  for (const [i, m] of cost.models.entries()) {
    const row = rows.nth(i)
    await expect(row).toContainText(dollars(m.dollars))
    await expect(row).toContainText(m.role === "subagent" ? "subagent" : "main")
    if (m.fallback_row) await expect(row).toContainText("Priced as")
    else await expect(row).not.toContainText("Priced as")
  }
  expect(cost.models.filter((m) => m.fallback_row)).toHaveLength(1)
  await expect(dialog(page)).toContainText(`Main ${dollars(cost.main_dollars)}`)
  await expect(dialog(page)).toContainText(`Subagents ${dollars(cost.subagent_dollars)}`)
  await expect(disclosure(page)).toContainText("API list prices")
  await expect(disclosure(page)).toContainText(cost.prices_read)
  await expect(disclosure(page)).toContainText("· 1 fallback")
  await expect(disclosure(page)).not.toContainText("child threads not counted")
  await expect(notes(page)).toHaveCount(0)
  await disclosure(page).click()
  await expect(notes(page)).toContainText("A subscription is not billed this way.")
  await expect(notes(page)).toContainText("has no price of its own")
  await expect(notes(page)).not.toContainText("Child threads are not counted.")
  await closePopover()
  await openPopover()
  await expect(notes(page)).toHaveCount(0)
  await closePopover()

  // The fallback count shows on no other session.
  await open(oneModel)
  await openPopover()
  await expect(disclosure(page)).not.toContainText("fallback")
  await closePopover()

  // Story 33: at 360px the popover stays inside the screen, scrolls in itself and the line wraps.
  await page.setViewportSize({ width: 360, height: 420 })
  await open(multi)
  await openPopover()
  await expect
    .poll(async () => {
      const b = (await dialog(page).boundingBox())!
      return b.y + b.height
    })
    .toBeLessThanOrEqual(420 + 1)
  const box = (await dialog(page).boundingBox())!
  expect(box.x).toBeGreaterThanOrEqual(8 - 1)
  expect(box.y).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(360 - 8 + 1)
  expect(box.y + box.height).toBeLessThanOrEqual(420 + 1)
  const scroll = await dialog(page).evaluate((el) => {
    el.scrollTop = el.scrollHeight
    return { tall: el.scrollHeight > el.clientHeight, moved: el.scrollTop > 0 }
  })
  expect(scroll).toEqual({ tall: true, moved: true })
  const line = await disclosure(page).evaluate((el) => ({
    clipped: el.scrollWidth > el.clientWidth,
    lines: el.getBoundingClientRect().height / parseFloat(getComputedStyle(el).lineHeight || "16"),
  }))
  expect(line.clipped).toBe(false)
  expect(line.lines).toBeGreaterThan(1.5)
  await closePopover()
  await page.setViewportSize({ width: 1280, height: 900 })

  // Story 34: the context popover keeps its own split and holds no token-total block.
  await open(oneModel)
  await contextBadge(page).click()
  const ctx = contextDialog(page)
  await expect(ctx).toBeVisible()
  await expect(ctx).toContainText("First request")
  await expect(ctx).toContainText("Peak request")
  await expect(ctx).toContainText("Remaining to smart zone")
  await expect(ctx).toContainText("Reused cache")
  for (const gone of ["total tokens", "Uncached input", "Main agent"]) {
    await expect(ctx).not.toContainText(gone, { ignoreCase: true })
  }
  await contextBadge(page).click()
  await expect(ctx).toHaveCount(0)

  // Story 37: a usage line appended to the keyed transcript moves the open popover and the figure.
  await openPopover()
  await expect(dialog(page).getByText(total(oneModel), { exact: true })).toBeVisible()
  await appendFile(fixture.transcripts["claude-one-model"], usageLine(2_000_000))
  // The server announces transcript growth only while a session works, so the line lands as part of a turn.
  await ask(fixture, oneModel.id, "and again")
  let grown = ""
  await expect
    .poll(async () => {
      const s = (await sessions(fixture)).find((x) => x.id === oneModel.id)!
      grown = total(s)
      return s.usage!.estimated_cost! > oneModel.usage!.estimated_cost!
    })
    .toBe(true)
  await expect(figure(page)).toHaveText(grown)
  await expect(dialog(page).getByText(grown, { exact: true })).toBeVisible()
}
