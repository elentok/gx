import type { Locator } from "@playwright/test"
import { cardSession, chatOf, go } from "./agentsKit"
import { expect, test } from "./fixture"

/** The sheet's height limit as a share of the screen; it sits on the box around the sheet. */
const heightLimit = async (sheet: Locator) => {
  await expect(sheet).toBeVisible()
  return sheet
    .locator("..")
    .evaluate((el) => parseFloat(getComputedStyle(el).maxHeight) / innerHeight)
}

const boxesOf = async (options: Locator, pane: Locator) => ({
  options: (await options.boundingBox())!,
  pane: (await pane.boundingBox())!,
})

test("223. Option preview card: previews per pick, 390px layout, note and answer", async ({
  page,
  start,
}) => {
  const fixture = await start("option-preview", { shape: "all" })
  await page.setViewportSize({ width: 390, height: 844 })
  const { id } = await cardSession(page, fixture, "claude-dialog", "Which layout?")
  await go(page, `#/agents/${id}`)

  const sheet = page.getByRole("group", { name: "Questions" })
  const pane = sheet.getByRole("region", { name: "Option preview" })
  const options = sheet.locator('[data-mock-part="options"]')
  await expect(pane).toContainText("┌──────┬")
  for (const [option, drawing] of [
    ["Stacked", "├─────────────────────────────────┤"],
    ["Grid", "┌──────────┬──────────┬"],
    ["Sidebar", "┌──────┬"],
  ]) {
    await sheet.getByRole("button", { name: option, exact: true }).click()
    await expect(pane).toContainText(drawing)
  }

  await expect.poll(() => heightLimit(sheet)).toBeCloseTo(0.7, 2)
  await expect
    .poll(() =>
      page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      ),
    )
    .toBe(0)
  await expect
    .poll(async () => {
      const b = await boxesOf(options, pane)
      return b.pane.y >= b.options.y + b.options.height
    })
    .toBe(true)
  await page.setViewportSize({ width: 1280, height: 800 })
  await expect
    .poll(async () => {
      const b = await boxesOf(options, pane)
      return b.pane.x >= b.options.x + b.options.width
    })
    .toBe(true)

  await sheet.getByRole("button", { name: "Stacked", exact: true }).click()
  await sheet.getByRole("button", { name: "Note on question 1" }).click()
  await sheet.getByPlaceholder("Note on this question").fill("keep the nav short")
  await page.getByRole("button", { name: "Submit", exact: true }).click()
  await expect(sheet).toHaveCount(0)
  await expect
    .poll(() => fixture.cli("agents", "chat", id))
    .toMatch(/Which layout\?: Stacked[\s\S]*Note: keep the nav short/)

  // A card with no previews keeps the smaller limit.
  await fixture.controlClaude((await chatOf(fixture, id)).conversation_id, {
    action: "askquestion",
    ask: {
      tool_use_id: "toolu_flow_plain",
      questions: [
        {
          header: "",
          question: "Which color?",
          multiSelect: false,
          options: [
            { label: "Red", description: "warm" },
            { label: "Blue", description: "cool" },
          ],
        },
      ],
    },
  })
  await expect(sheet).toContainText("Which color?")
  await expect.poll(() => heightLimit(sheet)).toBeCloseTo(0.5, 2)
  await expect(sheet.getByRole("button", { name: "Chat about this" })).toHaveCount(0)

  // Several questions: a pick stays on its question until Submit.
  const multi = await start("option-preview", { shape: "multi" })
  const second = await cardSession(page, multi, "claude-dialog", "Which layout?")
  await go(page, `#/agents/${second.id}`)
  const submit = page.getByRole("button", { name: "Submit", exact: true })
  const dot = (n: number) => sheet.getByRole("button", { name: new RegExp(`^Question ${n}`) })
  const pick = (name: string) => sheet.getByRole("button", { name, exact: true }).click()
  const next = () => sheet.getByRole("button", { name: "Next →" }).click()

  await pick("Sidebar")
  await pick("Grid")
  await expect(dot(1)).toHaveAttribute("aria-current", "step")
  await expect(submit).toBeDisabled()
  await next()
  await pick("Tall")
  await expect(dot(2)).toHaveAttribute("aria-current", "step")
  await expect(submit).toBeDisabled()
  await next()
  await pick("Blue")
  await expect(dot(3)).toHaveAttribute("aria-current", "step")
  await expect(sheet.getByText("3 of 3 answered")).toBeVisible()
  await submit.click()
  await expect(sheet).toHaveCount(0)
  await expect
    .poll(() => multi.cli("agents", "chat", second.id))
    .toMatch(/Which layout\?: Grid[\s\S]*Which header\?: Tall[\s\S]*Which color\?: Blue/)

  // A wide, long preview scrolls inside the pane and opens full screen.
  const wide = await start("option-preview", { shape: "wide-long" })
  await page.setViewportSize({ width: 390, height: 844 })
  const third = await cardSession(page, wide, "claude-dialog", "How should the handler be split?")
  await go(page, `#/agents/${third.id}`)
  const drawing = pane.locator("pre")
  await expect(drawing).toContainText("registerClaudeQuestion")
  await pick("One function")
  await drawing.hover()
  await page.mouse.wheel(5000, 0)
  await expect
    .poll(() => drawing.evaluate((el) => el.scrollWidth - el.clientWidth - el.scrollLeft))
    .toBeLessThan(1)
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    .toBe(true)
  await expect(drawing).toHaveCSS("overscroll-behavior-x", "contain")
  await expect(dot(1)).toHaveAttribute("aria-current", "step")

  await sheet.getByRole("button", { name: "Show the preview full screen" }).click()
  const view = page.getByRole("dialog", { name: "A One function" })
  const body = view.locator("pre")
  await expect(body).toContainText("step22")
  await body.hover()
  await page.mouse.wheel(5000, 5000)
  await expect.poll(() => body.evaluate((el) => el.scrollLeft > 0 && el.scrollTop > 0)).toBe(true)
  await view.getByRole("button", { name: "Close" }).click()
  await expect(view).toHaveCount(0)
  await expect(sheet.getByRole("button", { name: "One function", exact: true })).toHaveAttribute(
    "aria-pressed",
    "true",
  )

  // A question no hook holds, read off the screen: only the highlighted option has a preview.
  const screen = await start("option-preview", { shape: "screen" })
  const fourth = await cardSession(page, screen, "claude-dialog", "Which layout?")
  await go(page, `#/agents/${fourth.id}`)
  const fullScreen = sheet.getByRole("button", { name: "Show the preview full screen" })
  await expect(pane).toContainText("┌──────┬")
  await expect(fullScreen).toBeVisible()
  await pick("Stacked")
  await expect(pane).toContainText("This preview is on the terminal screen.")
  await expect(fullScreen).toHaveCount(0)

  await sheet.getByRole("button", { name: "Note on question 1" }).click()
  await sheet.getByPlaceholder("Note on this question").fill("keep the nav short")
  await submit.click()
  await expect(sheet).toHaveCount(0)
  await expect
    .poll(() => screen.cli("agents", "chat", fourth.id))
    .toMatch(/Which layout\?: Stacked[\s\S]*Note: keep the nav short/)
})
