// Shared steps of the limits panel flows.
import { rename, writeFile } from "node:fs/promises"
import { expect, type Locator, type Page } from "@playwright/test"
import { nav, type LimitsTimedFiles } from "./fixture"

export async function openLimitsPanel(page: Page) {
  const show = page.getByRole("button", nav("Show sidebar"))
  const tray = page.getByRole("button", nav("Usage limits"))
  const aside = page.locator('aside[aria-label="Sidebar"]')
  // A viewport resize can collapse the sidebar between the check and the click, so the whole step retries.
  await expect(async () => {
    await tray.or(show).first().waitFor({ timeout: 5_000 })
    await expect(aside).toHaveAttribute("data-open", /true|false/, { timeout: 5_000 })
    // Not the show button: on a phone it stays "visible" behind an open sidebar.
    if ((await aside.getAttribute("data-open")) === "false") {
      // A sidebar still sliding shut covers the show button with its logo until it is gone.
      await show.click({ timeout: 5_000 })
    }
    await tray.click({ timeout: 5_000 })
  }).toPass({ timeout: 30_000 })
  const popover = page.getByRole("dialog", nav("Usage limits"))
  await expect(popover).toBeVisible()
  return popover
}

/** The two providers' title rows of an open panel. */
export function titleRows(panel: Locator) {
  const row = (provider: "Claude" | "Codex") => {
    const part = provider.toLowerCase()
    const refresh = panel.getByRole("button", nav(`Refresh ${provider} usage`))
    return {
      title: panel.getByText(`${provider} limits`, { exact: true }),
      readTime: panel.locator(`[data-mock-part=${part}-read-time]`),
      refresh,
      spinner: refresh.locator("[data-spinning]"),
    }
  }
  return { claude: row("Claude"), codex: row("Codex") }
}

export const limitRow = (panel: Locator, name: string) =>
  panel.getByRole("group", { name, exact: true })

/** The used percent of both providers' rows: Claude 5h and weekly, then Codex 5h and weekly. */
export async function expectNumbers(panel: Locator, numbers: string[]) {
  const rows = ["5h limit", "Weekly limit", "Codex 5h limit", "Codex Weekly limit"]
  for (const [i, name] of rows.entries()) {
    await expect(limitRow(panel, name).getByText(numbers[i], { exact: true })).toBeVisible()
  }
}

// The reading fakes are held for less than the fixture's reading timeout, so keep this short.
export async function expectReading(panel: Locator) {
  const { claude, codex } = titleRows(panel)
  for (const row of [claude, codex]) {
    await expect(row.readTime).toHaveText("reading…")
    await expect(row.refresh).toBeDisabled()
    await expect(row.spinner).toBeAttached()
  }
}

/** The panel of a seeded shape, before any reading. */
export async function openSeeded(page: Page) {
  const panel = await openLimitsPanel(page)
  const { claude, codex } = titleRows(panel)
  for (const row of [claude, codex]) {
    await expect(row.title).toBeVisible()
    await expect(row.readTime).toHaveText("2m ago")
    await expect(row.refresh).toBeEnabled()
  }
  await expectNumbers(panel, seededNumbers)
  await expect(panel).not.toContainText("TUI")
  return panel
}

interface ReadProvider {
  mode?: "hold" | "hang" | "logged-out" | "gateway"
  five_hour?: number
  weekly?: number
  /** The gateway's result text, printed in mode `gateway` (the `spend-limit` scenario). */
  text?: string
}

/** What the next reading of each fake program does (`testutil/readfake.Control`). */
export interface ReadControl {
  claude: ReadProvider
  codex: ReadProvider
}

// The seed is Claude 34/81 and Codex 20/40; these are lower, so a new reading shows.
export const lower: ReadControl = {
  claude: { five_hour: 12, weekly: 50 },
  codex: { five_hour: 8, weekly: 25 },
}
export const seededNumbers = ["34%", "81%", "20%", "40%"]
export const lowerNumbers = ["12%", "50%", "8%", "25%"]

/** Both programs wait until the control changes; the fixture's reading timeout still runs. */
export const held: ReadControl = { claude: { mode: "hold" }, codex: { mode: "hold" } }

// A rename keeps a polling fake from reading a half-written file.
export async function setReading(files: LimitsTimedFiles, control: ReadControl) {
  const tmp = `${files.control_file}.e2e-tmp`
  await writeFile(tmp, JSON.stringify(control))
  await rename(tmp, files.control_file)
}
