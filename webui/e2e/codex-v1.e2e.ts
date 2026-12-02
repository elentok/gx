import type { Locator } from "@playwright/test"
import { expect, nav, test, type Fixture } from "./fixture"
import { go, sessions } from "./agentsKit"

const V1 = "gpt-5.6-codex"

const designOn = async (fixture: Fixture, map: string) =>
  (await sessions(fixture)).find((s) => s.ticket === `demo:${map}`)

/** The picker opened by a refused start or resume: it names the v1 model, and another pick goes through. */
async function pickAnother(dialog: Locator) {
  await expect(dialog.getByRole("alert")).toContainText(V1)
  await dialog.getByRole("radio", { name: /GPT-6-Mini/ }).click()
  await dialog.getByRole("button", nav("Use model")).click()
  await expect(dialog).toBeHidden()
}

// The `codex-v1` scenario: the Codex model list marks one model v1, which a Design cannot run on.
test("240. Codex v1 model refusal", async ({ page, start }) => {
  const fixture = await start("codex-v1")
  await page.setViewportSize({ width: 1280, height: 800 })
  const picker = page.getByRole("dialog", nav("Pick another model"))
  const modelOn = async (map: string) => (await designOn(fixture, map))?.model

  // Resume: the exited Design runs on the v1 model.
  await go(page, "#/d/demo:v1-exited")
  await page.getByRole("button", nav("Restore")).click()
  await pickAnother(picker)
  await expect.poll(() => modelOn("v1-exited")).toBe("gpt-6-mini")
  await expect.poll(async () => (await designOn(fixture, "v1-exited"))?.status.state).toBe("idle")

  // Start: a charting Design runs on the strongest tier, which is the v1 model.
  await go(page, "#/d/demo:v1-ready")
  await page.getByRole("button", nav("Start design session")).click()
  await expect(picker.getByRole("alert")).toBeVisible()
  expect(await designOn(fixture, "v1-ready")).toBeUndefined()
  await pickAnother(picker)
  await expect.poll(() => modelOn("v1-ready")).toBe("gpt-6-mini")

  // Switch: the one-click switch to the latest model is refused, then so is the same pick in the picker.
  await go(page, "#/d/demo:v1-live")
  await page.getByTestId("outdated-model").click()
  await page.getByRole("button", nav("Switch to Codex GPT-5.6-Codex")).click()
  const dialog = page.getByRole("dialog", nav("Switch model"))
  const alert = dialog.getByRole("alert")
  await expect(alert).toContainText(V1)
  await dialog.getByRole("radio", { name: /GPT-5\.6-Codex/ }).click()
  const answer = page.waitForResponse((r) => r.url().endsWith("/v1/sessions/switch"))
  await dialog.getByRole("button", nav("Switch")).click()
  expect(await (await answer).json()).toMatchObject({ refused: true, model: V1 })
  await expect(alert).toContainText(V1)
  expect(await modelOn("v1-live")).toBe("gpt-5.5-codex")
  await dialog.getByRole("radio", { name: /GPT-6-Mini/ }).click()
  await dialog.getByRole("button", nav("Switch")).click()
  await expect(dialog).toBeHidden()
  await expect.poll(() => modelOn("v1-live")).toBe("gpt-6-mini")
})
