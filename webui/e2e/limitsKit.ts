// Shared steps of the limits panel flows.
import { rename, writeFile } from "node:fs/promises"
import { expect, type Locator, type Page } from "@playwright/test"
import { nav, type LimitsTimedFiles } from "./fixture"

export async function openLimitsPanel(page: Page) {
  const show = page.getByRole("button", nav("Show sidebar"))
  const tray = page.getByRole("button", nav("Usage limits"))
  // A viewport resize can collapse the sidebar between the check and the click, so the whole step retries.
  await expect(async () => {
    await tray.or(show).first().waitFor({ timeout: 5_000 })
    if (await show.isVisible()) await show.click({ timeout: 5_000 })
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

/** What the next reading of each fake program does (`testutil/readfake.Control`). */
export interface ReadControl {
  claude: { mode?: "hold"; five_hour?: number; weekly?: number }
  codex: { mode?: "hold"; five_hour?: number; weekly?: number }
}

/** Both programs wait until the control changes; the fixture's reading timeout still runs. */
export const held: ReadControl = { claude: { mode: "hold" }, codex: { mode: "hold" } }

// A rename keeps a polling fake from reading a half-written file.
export async function setReading(files: LimitsTimedFiles, control: ReadControl) {
  const tmp = `${files.control_file}.e2e-tmp`
  await writeFile(tmp, JSON.stringify(control))
  await rename(tmp, files.control_file)
}
