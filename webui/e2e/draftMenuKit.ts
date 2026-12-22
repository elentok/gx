import type { Locator, Page } from "@playwright/test"
import { expect, flipViMode } from "./fixture"

/** The draft the server holds: the snapshot does not carry its brief. */
export const savedDraft = (page: Page, id: string) =>
  page.evaluate(async (id) => {
    const res = await fetch("/v1/agents/drafts/read", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id }),
    })
    type Draft = {
      brief: string
      folder: string
      dir: string
      harness: string
      model?: string
      effort?: string
    }
    return ((await res.json()) as { draft?: Draft }).draft
  }, id)

export const savedBrief = async (page: Page, id: string) => (await savedDraft(page, id))?.brief

/** Switches vi mode and waits for the Brief to be the editor, focused, or the textarea again. */
export const switchBrief = async (brief: Locator, vi: boolean) => {
  await flipViMode(brief.page(), vi)
  if (!vi) return expect(brief).toHaveJSProperty("tagName", "TEXTAREA")
  await expect(brief).toHaveClass(/cm-content/)
  await expect(brief).toBeFocused()
}

/** Sets the brief in the textarea, then opens it in the vi editor: INSERT, cursor at the end. */
export const viBrief = async (brief: Locator, text: string) => {
  await switchBrief(brief, false)
  await brief.fill(text)
  await switchBrief(brief, true)
}

/** The whole completion menu next to a typed line, with its notes and footer. */
export const lineMenu = (brief: Locator) => brief.page().locator('[data-mock-part="command-menu"]')

/** Moves the textarea's cursor back to `offset` with real keys, so the page sees the selection. */
export const cursorTo = async (brief: Locator, offset: number) => {
  await expect(brief).toBeVisible()
  const from = await brief.evaluate((el: HTMLTextAreaElement) => el.selectionStart)
  for (let i = from; i > offset; i--) await brief.press("ArrowLeft")
  await expect(brief).toHaveJSProperty("selectionStart", offset)
}

/** Fills the brief with `lines`, then types `typed` at the end of line `index` (from 0). */
export const typeOnLine = async (brief: Locator, lines: string[], index: number, typed: string) => {
  await brief.fill(lines.join("\n"))
  await cursorTo(brief, lines.slice(0, index + 1).join("\n").length)
  await brief.pressSequentially(typed)
}

// Sub-pixel rounding of the measured line and the boxes.
const SLACK = 1.5
const GAP = 6

/**
 * A line of the brief: its index (from 0) in the textarea, where it must not wrap, or its whole text
 * in the vi editor, which draws only the lines near the view.
 */
type Line = number | string

/**
 * What is wrong with the menu's place next to `line`: its side, its gap to the line, whether it stays
 * in the brief card, and whether a whole row shows.
 */
const faults = async (brief: Locator, line: Line, side: "above" | "below") => {
  await expect(brief).toBeVisible()
  return brief.evaluate(
    (area: HTMLElement, { line, side, gap, slack }) => {
      const card = area.closest("[data-brief-card]")!
      const menu = card.querySelector('[data-mock-part="command-menu"]')
      if (!menu) return ["no menu"]
      let top: number
      let height: number
      if (typeof line === "number") {
        const style = getComputedStyle(area)
        height = parseFloat(style.lineHeight)
        top =
          area.getBoundingClientRect().top +
          parseFloat(style.borderTopWidth) +
          parseFloat(style.paddingTop) +
          line * height -
          area.scrollTop
      } else {
        const drawn = [...area.querySelectorAll(".cm-line")].find((l) => l.textContent === line)
        if (!drawn) return ["line not drawn"]
        ;({ top, height } = drawn.getBoundingClientRect())
      }
      const m = menu.getBoundingClientRect()
      const c = card.getBoundingClientRect()
      const found: string[] = []
      const got = menu.getAttribute("data-placement")
      if (got !== side) found.push(`side ${got}`)
      const space = side === "below" ? m.top - (top + height) : top - m.bottom
      if (Math.abs(space - gap) > slack) found.push(`gap to the line ${space}`)
      if (m.top < top + height && m.bottom > top) found.push("menu over the line")
      const inside = (inner: DOMRect, outer: DOMRect) =>
        inner.top >= outer.top - slack &&
        inner.bottom <= outer.bottom + slack &&
        inner.left >= outer.left - slack &&
        inner.right <= outer.right + slack
      if (!inside(m, c)) found.push(`menu ${m.top}-${m.bottom} outside card ${c.top}-${c.bottom}`)
      const list = menu.querySelector('[role="listbox"]')?.getBoundingClientRect()
      const rows = [...menu.querySelectorAll('[role="option"]')]
      const whole = (row: Element) => {
        const r = row.getBoundingClientRect()
        return !!list && inside(r, list) && inside(r, m)
      }
      if (!rows.some(whole)) found.push("no whole row")
      return found
    },
    { line, side, gap: GAP, slack: SLACK },
  )
}

/** The menu sits on `side` of `line`, next to it, inside the brief card and off the line. */
export const expectMenuAt = async (brief: Locator, line: Line, side: "above" | "below") => {
  await expect(lineMenu(brief)).toBeVisible()
  await expect.poll(() => faults(brief, line, side)).toEqual([])
}

/**
 * Scrolls the vi editor so the line reading `text` is `rows` lines under the top of its view, or
 * that many lines above its bottom when `rows` is negative. Returns the new scroll position and the
 * line height.
 */
export const scrollViLineTo = async (brief: Locator, text: string, rows: number) => {
  await expect(brief).toBeVisible()
  return brief.evaluate(
    (content, { text, rows }) => {
      const scroller = content.closest(".cm-scroller")!
      const line = [...content.querySelectorAll(".cm-line")].find((l) => l.textContent === text)!
      const { top, height } = line.getBoundingClientRect()
      const under = rows < 0 ? Math.floor(scroller.clientHeight / height) + rows : rows
      scroller.scrollTop += top - scroller.getBoundingClientRect().top - under * height
      return { scrollTop: scroller.scrollTop, height }
    },
    { text, rows },
  )
}

/** Scrolls the textarea so line `index` is `rows` lines under the top of its view. */
export const scrollLineTo = async (brief: Locator, index: number, rows: number) => {
  await expect(brief).toBeVisible()
  await brief.evaluate((area: HTMLTextAreaElement, lines) => {
    area.scrollTop = lines * parseFloat(getComputedStyle(area).lineHeight)
  }, index - rows)
}

/** The whole lines the textarea's view holds. */
export const viewLines = async (brief: Locator) => {
  await expect(brief).toBeVisible()
  return brief.evaluate((area: HTMLTextAreaElement) =>
    Math.floor(area.clientHeight / parseFloat(getComputedStyle(area).lineHeight)),
  )
}

export const menuTop = async (brief: Locator) => (await lineMenu(brief).boundingBox())!.y
