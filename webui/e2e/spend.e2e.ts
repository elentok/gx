import type { Locator, Page } from "@playwright/test"
import { expect, type Fixture, test } from "./fixture"

// The spend fill runs at server start and the page does not refresh itself, so a page opened
// before the migration ends shows empty windows.
const settled = async (fx: Fixture) => {
  await expect
    .poll(async () => Boolean(JSON.parse(await fx.cli("server", "status", "--json")).migrating))
    .toBe(false)
}

// The Spend page over a real server and browser: the real read, the URL and reload, and the layout at 390 px.
// What each component renders for given props lives in the vitest tests of webui/src/stats.

const MONEY = /\$[\d,]+\.\d{2}/
const LIMIT_LINE = /Limit at \d+% · resets in .+ · (at least )?\$[\d,]+\.\d{2} per limit point/
const NO_CODEX_5H = "Codex has no 5-hour limit on this account, so only the weekly window shows."

const toSpend = async (page: Page, query = "") => {
  await page.evaluate((h) => (window.location.hash = h), `#/stats/spend${query}`)
  await expect(page.getByRole("heading", { name: "Spend", exact: true })).toBeVisible()
}

const card = (page: Page, title: string) =>
  page.locator("[data-mock-part$=-card]").filter({ hasText: title })
const legend = (c: Locator) => c.getByTestId("spend-legend")
const pickerButton = (page: Page) =>
  page.locator("[data-mock-part=group-filter]").getByRole("button")

const noSideways = (page: Page) =>
  expect
    .poll(() =>
      page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      ),
    )
    .toBeLessThanOrEqual(0)

test("254. Spend page: cards, bars, limit line, group picker and phone", async ({
  page,
  start,
}) => {
  await settled(await start("spend-page", { shape: "desktop", reloads: 1 }))

  await test.step("Stats section switcher opens Spend", async () => {
    await page.evaluate(() => (window.location.hash = "#/stats"))
    await page
      .getByRole("navigation", { name: "Sections", exact: true })
      .getByRole("link", { name: "Spend", exact: true })
      .click()
    await expect(page.getByRole("heading", { name: "Spend", exact: true })).toBeVisible()
  })

  const header = page.locator("[data-mock-part=header]")
  await expect(header).toContainText("Estimated dollars · all projects · times on your local clock")
  await expect(
    page
      .getByRole("navigation", { name: "Sections", exact: true })
      .getByRole("link", { name: "Spend", exact: true }),
  ).toHaveAttribute("aria-current", "page")

  const claude5h = card(page, "Claude · 5-hour window")
  const claudeWeek = card(page, "Claude · weekly window")
  const codexWeek = card(page, "Codex · weekly window")
  await test.step("cards, bars and totals", async () => {
    await expect(claude5h).toContainText("15-minute bars")
    await expect(claudeWeek).toContainText("Hourly bars")
    await expect(codexWeek).toContainText("Hourly bars")
    for (const c of [claude5h, claudeWeek, codexWeek]) {
      await expect(c).toContainText(MONEY)
      await expect(c).toContainText("estimated spend in this window")
    }
    // The 5-hour window ends at 0% after the early reset, so it has no per-point figure.
    await expect(claude5h).toContainText("Limit at 0%")
    await expect(claudeWeek).toContainText(LIMIT_LINE)
    await expect(codexWeek).toContainText(LIMIT_LINE)
    await expect(page.getByText(NO_CODEX_5H, { exact: true })).toBeVisible()
    await expect(card(page, "Codex · 5-hour window")).toHaveCount(0)
  })

  await test.step("legend groups", async () => {
    const l = legend(claudeWeek)
    await expect(l).toContainText("Design")
    await expect(l).toContainText("Judge")
    await expect(l).not.toContainText("Interactive")
    await expect(l).not.toContainText("Triage")
    await expect(legend(codexWeek)).toContainText("Outside gx")
  })

  await test.step("limit line, marks and tooltip", async () => {
    await expect(claude5h.getByTestId("spend-limit-line").first()).toBeVisible()
    await expect(claude5h.getByTestId("spend-reset-early").first()).toBeVisible()
    await expect(claude5h).toContainText("Reset early")
    await expect(claudeWeek.getByTestId("spend-gap-mark").first()).toBeAttached()
    await expect(claudeWeek).toContainText("No limit reading")
    // The shading and limit labels drawn over the bars take the pointer, and which bars they cover moves
    // with the clock, so open the tooltip from the keyboard.
    await claudeWeek.getByTestId("spend-bar-slot").and(page.getByRole("button")).first().focus()
    const tip = claudeWeek.getByRole("tooltip")
    await expect(tip).toContainText("Total $")
    await expect(tip).toContainText("Limit ")
  })

  await test.step("bar dialog", async () => {
    await toSpend(page, "?group=Design")
    const mark = claudeWeek.locator("[data-part=spend-spike]").first()
    await expect(mark).toBeAttached()
    // The slots are 2px wide, so click where the spike mark sits: the slot under it is that bar's.
    const box = await mark.boundingBox()
    if (!box) throw new Error("no spike mark box")
    const centre = box.x + box.width / 2
    const slots = claudeWeek.getByTestId("spend-bar-slot").and(page.getByRole("button"))
    await expect(slots.first()).toBeVisible()
    const index = await slots.evaluateAll((els, x) => {
      const dist = els.map((e) =>
        Math.abs(e.getBoundingClientRect().x + e.getBoundingClientRect().width / 2 - x),
      )
      return dist.indexOf(Math.min(...dist))
    }, centre)
    // The no-data overlay can sit over the slot, so open it with the keyboard.
    await slots.nth(index).focus()
    await page.keyboard.press("Enter")
    const dialog = page.getByRole("dialog", { name: "Sessions behind this bar" })
    await expect(dialog).toBeVisible()
    await expect(dialog.getByTestId("spend-filter-chip")).toContainText("Design")
    await expect(dialog.getByTestId("spend-spike-chip")).toContainText(
      /Spike · about .+× the usual \$/,
    )
    await expect(dialog.getByTestId("spend-session-row").first()).toContainText(MONEY)
    await page.keyboard.press("Escape")
    await expect(dialog).toHaveCount(0)
    await expect(claudeWeek.getByTestId("spend-bar-slot").and(page.locator(":focus"))).toHaveCount(
      1,
    )
    await toSpend(page, "")
  })

  await test.step("group picker", async () => {
    const button = pickerButton(page)
    await expect(button).toContainText("All")
    await button.click()
    const menu = page.getByRole("menu")
    await expect(menu.getByRole("menuitem", { name: "Judge", exact: true })).toHaveCount(1)
    // Escape reaches the menu only once it holds focus. Pressed earlier it is lost, the menu stays open and the
    // click that reopens the picker later closes it.
    await expect(menu).toBeFocused()
    await page.keyboard.press("Escape")
    await expect(menu).toHaveCount(0)

    await toSpend(page, "?group=Judge")
    await expect(pickerButton(page)).toContainText("Judge")
    await expect(claudeWeek).toContainText(
      "Showing Judge only. The limit line still counts every group.",
    )

    await pickerButton(page).click()
    await page.getByRole("menuitem", { name: "Design", exact: true }).click()
    await expect(page).toHaveURL(/#\/stats\/spend\?group=Design$/)
    await expect(codexWeek).toContainText("No Design spend in this window")

    await page.reload()
    await expect(pickerButton(page)).toContainText("Design")

    await pickerButton(page).click()
    await page.getByRole("menuitem", { name: "Judge", exact: true }).click()
    await expect(page).toHaveURL(/group=Judge$/)

    await pickerButton(page).click()
    await page.getByRole("menuitem", { name: "All", exact: true }).click()
    await expect(page).not.toHaveURL(/group=/)
    await expect(pickerButton(page)).toContainText("All")
  })

  await test.step("phone at 390 px", async () => {
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(claude5h).toBeVisible()
    await expect(header).toContainText(
      "Estimated dollars · all projects · times on your local clock",
    )
    await expect(claude5h).toContainText("Reset early")
    // The phone drops "No reading" when the outage band is narrower than the text.
    await expect(claudeWeek).toBeVisible()
    await noSideways(page)
    await claudeWeek.getByTestId("spend-bar-slot").and(page.getByRole("button")).first().focus()
    await page.keyboard.press("Enter")
    const phoneDialog = page.getByRole("dialog", { name: "Sessions behind this bar" })
    await expect(phoneDialog).toBeVisible()
    const box = await phoneDialog.boundingBox()
    expect(box).toMatchObject({ x: 0, y: 0, width: 390, height: 844 })
    await noSideways(page)
    await page.keyboard.press("Escape")
    await expect(phoneDialog).toHaveCount(0)
    await expect
      .poll(async () => {
        const label = await page.locator("[data-mock-part=group-filter] > p").boundingBox()
        const button = await pickerButton(page).boundingBox()
        return !!label && !!button && Math.abs(label.y - button.y) < button.height
      })
      .toBe(true)
  })
})

const stepButton = (page: Page) => page.locator("[data-mock-part=step-filter]").getByRole("button")
const splitButton = (page: Page) => page.locator("[data-mock-part=split-by]").getByRole("button")
const pickItem = async (button: Locator, page: Page, name: string) => {
  await button.click()
  await page.getByRole("menuitem", { name, exact: true }).click()
  await expect(page.getByRole("menuitem")).toHaveCount(0)
}

test("265. Spend by step: split, filter and URL", async ({ page, start }) => {
  await settled(await start("spend-page", { shape: "by-step", reloads: 1 }))
  await toSpend(page)
  const week = card(page, "Claude · weekly window")

  await test.step("split by Step shows step names", async () => {
    await expect(splitButton(page)).toContainText("Agent group")
    await pickItem(splitButton(page), page, "Step")
    await expect(page).toHaveURL(/split=step/)
    await expect(legend(week)).toContainText("Implementation")
    await expect(legend(week)).toContainText("Code review")
    await expect(legend(week)).toContainText("Charting")
  })

  await test.step("step pick: note and fixed key in the URL", async () => {
    await pickItem(stepButton(page), page, "Implementation")
    await expect(page).toHaveURL(/step_key=implementation(&|$)/)
    await expect(stepButton(page)).toContainText("Implementation")
    await expect(week).toContainText("Showing Implementation only.")
  })

  await test.step("a group pick adds its own note", async () => {
    await pickItem(pickerButton(page), page, "Judge")
    await expect(page).toHaveURL(/group=Judge/)
    await expect(week).toContainText("Showing Implementation only.")
    await expect(week).toContainText("Showing Judge only.")
  })

  await test.step("reload keeps the split and the pick", async () => {
    await page.reload()
    await expect(page).toHaveURL(/split=step/)
    await expect(page).toHaveURL(/step_key=implementation(&|$)/)
    await expect(splitButton(page)).toContainText("Step")
    await expect(stepButton(page)).toContainText("Implementation")
    await expect(week).toContainText("Showing Implementation only.")
    await expect(week).toContainText("Showing Judge only.")
  })

  await test.step("Merge, no step is apart from the Merge step", async () => {
    await pickItem(pickerButton(page), page, "All")
    await stepButton(page).click()
    const menu = page.getByRole("menu")
    await expect(menu.getByRole("menuitem", { name: "Merge", exact: true })).toHaveCount(1)
    await expect(menu.getByRole("menuitem", { name: "Merge, no step", exact: true })).toHaveCount(1)
    await menu.getByRole("menuitem", { name: "Merge, no step", exact: true }).click()
    await expect(page).toHaveURL(/step_key=group(:|%3A)Merge(&|$)/)
    await expect(week).toContainText("Showing Merge, no step only.")
    await expect(stepButton(page)).toHaveText(/^Merge, no step/)

    await pickItem(stepButton(page), page, "Merge")
    await expect(page).toHaveURL(/step_key=merge(&|$)/)
    await expect(week).toContainText("Showing Merge only.")
    await expect(week).not.toContainText("Merge, no step")
  })

  await test.step("one row at 1100 px, a wrap at 390 px", async () => {
    const rows = async () => {
      const split = await page.getByTestId("spend-split").boundingBox()
      const step = await page.locator("[data-mock-part=step-filter]").boundingBox()
      const group = await page.locator("[data-mock-part=group-filter]").boundingBox()
      return !!split && !!step && !!group && { splitY: split.y, stepY: step.y, groupY: group.y }
    }
    await page.setViewportSize({ width: 1100, height: 900 })
    await expect
      .poll(async () => {
        const r = await rows()
        return !!r && Math.abs(r.splitY - r.groupY) < 4 && Math.abs(r.stepY - r.groupY) < 4
      })
      .toBe(true)

    await page.setViewportSize({ width: 390, height: 844 })
    await expect(week).toBeVisible()
    await noSideways(page)
    await expect
      .poll(async () => {
        const r = await rows()
        return !!r && r.splitY > r.groupY
      })
      .toBe(true)
  })

  await test.step("gateway head and share stay under a step pick", async () => {
    await page.setViewportSize({ width: 1100, height: 900 })
    await settled(await start("spend-limit", { shape: "gateway-monthly" }))
    await toSpend(page)
    const gw = card(page, "Claude · monthly gateway period")
    const head = /\$[\d,]+\.\d{2} of \$[\d,]+\.\d{2}/
    const share = /gx counted (at least )?\$[\d,]+\.\d{2} · (at least |about )?\d+%/
    await expect(gw).toContainText(head)
    await expect(gw).toContainText(share)
    const read = async () => {
      const text = (await gw.textContent()) ?? ""
      return [text.match(head)?.[0], text.match(share)?.[0]]
    }
    const before = await read()
    await toSpend(page, "?split=step&step_key=implementation")
    await expect(gw).toContainText("The head numbers still count every step.")
    await expect.poll(read).toEqual(before)
  })
})

test("285. Spend page: average cost per session", async ({ page, start }) => {
  await settled(await start("cost-per-session", { shape: "desktop", reloads: 1 }))
  await toSpend(page)
  const claude = page.locator("[data-mock-part=claude-cost-per-session]")
  const codex = page.locator("[data-mock-part=codex-cost-per-session]")
  const panels = claude.locator("[data-mock-part^=claude-panel-]")
  await expect(panels).not.toHaveCount(0)
  // The tops and lefts of the first three small charts, read in one frame.
  const firstThree = () =>
    panels.evaluateAll((els) => {
      const boxes = els.slice(0, 3).map((e) => e.getBoundingClientRect())
      return {
        tops: new Set(boxes.map((b) => Math.round(b.top))).size,
        lefts: new Set(boxes.map((b) => Math.round(b.left))).size,
      }
    })

  await test.step("both cost cards show the seeded amounts", async () => {
    // The session-weighted average of each group's last two seeded days.
    await expect(claude.locator("[data-mock-part=claude-panel-evolve]")).toContainText("$3.00")
    await expect(codex.locator("[data-mock-part=codex-panel-chat]")).toContainText("$1.35")
  })

  // The middle days of each half are where a narrow plot has the least room.
  const tooltipsStayInCard = async () => {
    for (const panel of await panels.all()) {
      const days = panel.locator("[data-testid=cost-day]")
      const count = await days.count()
      for (const i of [Math.floor((count - 1) / 2), Math.ceil(count / 2)]) {
        await days.nth(i).hover()
        const tip = panel.getByRole("tooltip")
        await expect(tip).toBeVisible()
        await expect
          .poll(
            async () => {
              const card = (await claude.boundingBox())!
              const box = (await tip.boundingBox())!
              return Math.max(card.x - box.x, box.x + box.width - (card.x + card.width), 0)
            },
            `day ${i} of ${await panel.getAttribute("data-mock-part")}`,
          )
          .toBe(0)
        await noSideways(page)
      }
    }
  }

  await test.step("three charts in a row on desktop, tooltips inside the card", async () => {
    await expect.poll(firstThree).toEqual({ tops: 1, lefts: 3 })
    await page.setViewportSize({ width: 1280, height: 844 })
    await tooltipsStayInCard()
  })

  await test.step("one chart per row at 390 px, tooltips inside the card", async () => {
    await page.setViewportSize({ width: 390, height: 844 })
    await expect.poll(firstThree).toEqual({ tops: 3, lefts: 1 })
    await noSideways(page)
    await tooltipsStayInCard()
  })

  await test.step("the warning's link scrolls its Harness card into view", async () => {
    // Short, as this shape's page is: the Codex card must start below the fold.
    await page.setViewportSize({ width: 1280, height: 400 })
    const live = await start("cost-per-session", { shape: "live" })
    await settled(live)
    let link: string | undefined
    await expect
      .poll(async () => {
        const sent = (await live.chatPosts("slack")).join("\n")
        link = sent.match(/http[^\s|>]+\/stats\/spend\?jump=codex:Queue\+verify/)?.[0]
        return link
      })
      .toBeDefined()
    await toSpend(page)
    // The Claude section, with its limit window cards, pushes the Codex card below the fold.
    await expect(codex).toContainText("jumped")
    await expect(codex).not.toBeInViewport()
    await page.goto(link!)
    await expect(codex).toBeInViewport()
  })

  await test.step("the jumped date in a narrow panel header stays on one line", async () => {
    const mark = codex.locator("[data-mock-part=codex-panel-queue-verify]").getByText(/jumped/)
    await expect(mark).toBeVisible()
    // The mark's height in lines. Its client rects also split by text run, so don't count them.
    const lines = () =>
      mark.evaluate((el) =>
        Math.round(el.getBoundingClientRect().height / el.getClientRects()[0].height),
      )
    await expect.poll(lines).toBe(1)
  })

  // The warning day is the last one, and it has the most tooltip lines.
  await test.step("the warning day's tooltip stays inside the bottom of a one-row card", async () => {
    await page.setViewportSize({ width: 1280, height: 844 })
    for (const [card, part] of [
      [claude, "claude-panel-evolve"],
      [codex, "codex-panel-queue-verify"],
    ] as const) {
      const panel = card.locator(`[data-mock-part=${part}]`)
      await panel.locator("[data-testid=cost-day]").last().hover()
      const tip = panel.getByRole("tooltip")
      await expect(tip).toContainText("Jumped")
      await expect
        .poll(async () => {
          const outer = (await card.boundingBox())!
          const box = (await tip.boundingBox())!
          return Math.max(box.y + box.height - (outer.y + outer.height), 0)
        }, part)
        .toBe(0)
    }
  })
})
