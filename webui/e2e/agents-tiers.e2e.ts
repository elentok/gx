import type { Page } from "@playwright/test"
// Flow 96 moved to AgentsPage.sessionView.test.tsx; flow 98 merged into flow 85 (agents-create.e2e.ts).
import {
  created,
  createButton,
  go,
  newForm,
  openNewAgent,
  projectSelect,
  promptBox,
  sessions,
} from "./agentsKit"
import { expect, flag, test } from "./fixture"

// The picker's dialog renders outside the form.
const openPicker = async (page: Page) => {
  await newForm(page)
    .getByRole("button", { name: /^Open model picker: / })
    .click()
  return page.getByRole("dialog", { name: "Choose model" })
}

const newSession = async (page: Page) => {
  await openNewAgent(page)
  await expect(projectSelect(page)).toHaveValue("demo")
}

test("95. New Agents tab session tiers", async ({ page, start }) => {
  const fixture = await start("design-model-tiers")
  const before = await sessions(fixture)
  const launched = (await fixture.launches()).length
  await page.setViewportSize({ width: 1280, height: 800 })
  await go(page, "#/agents")
  await newSession(page)

  // Three tiers, each with the model it runs under; Worker is the default.
  const picker = await openPicker(page)
  await expect(picker.getByRole("radio", { name: /^Default/ })).toBeChecked()
  await expect(picker.getByRole("radio", { name: /^Light \(/ })).toBeVisible()
  await expect(picker.getByRole("radio", { name: /^Strongest \(/ })).toBeVisible()
  await picker.getByRole("radio", { name: /^Default/ }).click()
  await expect(picker).toHaveCount(0)
  await promptBox(page).fill("worker words")
  await createButton(page).click()
  const worker = await created(fixture, before)
  await expect.poll(async () => (await fixture.launches()).length).toBe(launched + 1)
  let args = (await fixture.launches()).at(-1)!
  expect(flag(args, "model")).toBe("claude-sonnet-5-5")
  expect(flag(args, "effort")).toBe("medium")

  // Strongest launches with the strongest model and effort.
  await newSession(page)
  await (await openPicker(page)).getByRole("radio", { name: /^Strongest \(/ }).click()
  await expect(page.getByRole("dialog", { name: "Choose model" })).toHaveCount(0)
  await promptBox(page).fill("strongest words")
  await createButton(page).click()
  const strongest = await created(fixture, [...before, worker])
  expect(strongest.tier).toBe("strongest")
  await expect.poll(async () => (await fixture.launches()).length).toBe(launched + 2)
  args = (await fixture.launches()).at(-1)!
  expect(flag(args, "model")).toBe("opus")
  expect(flag(args, "effort")).toBe("max")

  // Resume keeps the tier.
  await fixture.cli("agents", "stop", strongest.id)
  await expect
    .poll(async () => (await sessions(fixture)).find((s) => s.id === strongest.id)?.status.state)
    .toBe("exited")
  const resumed = (await fixture.cli("agents", "resume", strongest.id)).trim()
  await expect
    .poll(async () => (await sessions(fixture)).find((s) => s.id === resumed)?.tier)
    .toBe("strongest")
  await go(page, `#/agents/${resumed}`)
  // The footer shows the short model name only; the picker holds the effort stepper "‹ Max ›".
  const modelButton = page
    .getByRole("form", { name: "Composer" })
    .getByRole("button", { name: /Opus/ })
  await expect(modelButton).toBeVisible()
  await modelButton.click()
  const resumedPicker = page.getByRole("dialog", { name: "Choose model" })
  await expect(resumedPicker.getByRole("radio", { name: /^Opus/ })).toBeChecked()
  // This fixture's model catalog lists no effort levels, so the stepper is not rendered; the resumed
  // session's effort is read from the session instead.
  expect((await sessions(fixture)).find((s) => s.id === resumed)?.effort).toBe("max")
})
