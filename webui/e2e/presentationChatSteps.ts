import { createHash } from "node:crypto"
import { writeFile } from "node:fs/promises"
import type { Page } from "@playwright/test"
import { sessions } from "./agentsKit"
import { expect, nav, type Fixture } from "./fixture"
import { goto } from "./sidebarKit"

interface Deck {
  slides: { title: string; columns: { items?: string[] }[][] }[]
}

/**
 * Presentation chat steps of flow 230, on the `presentations-chat` scenario. Unique facts: a real CLI save reaching the open
 * page, and the two real widths.
 */
export async function presentationChatSteps(page: Page, fixture: Fixture, deckFile: string) {
  const button = (name: string) => page.getByRole("button", nav(name))
  const column = page.locator('[data-mock-part="chat-column"]')
  const message = column.getByRole("textbox", { name: "Message" })
  const counter = page.getByTestId("slide-counter")
  const slide = (n: number) => page.locator(`[data-mock-part="slide-${n}"]`)
  const open = async (title: string) => {
    await goto(page, "#/presentations")
    await page.getByRole("link", { name: title }).click()
    // The opening slide has an h1 of its own with the same title.
    await expect(page.locator("[data-main-heading]")).toHaveText(title)
  }
  const send = async (text: string, from: string) => {
    await message.fill(text)
    await column.getByRole("button", { name: /^Send/ }).click()
    const bubble = column.getByText(text, { exact: true }).locator("xpath=..")
    await expect(bubble.getByText(from)).toHaveCount(1)
  }
  /** Saves over the presentation as an Agent does: `show`, edit, `save` with the shown revision. */
  const save = async (change: (slides: Deck["slides"]) => void) => {
    const shown = await fixture.cli("presentations", "show", "gx:epic")
    const deck = JSON.parse(shown) as Deck
    change(deck.slides)
    await writeFile(deckFile, JSON.stringify(deck))
    // The revision is the hash of the bytes `show` prints; it goes to stderr, which `cli` drops.
    const base = createHash("sha256").update(shown).digest("hex")
    await fixture.cli("presentations", "save", "gx:epic", deckFile, "--base", base)
  }

  await page.setViewportSize({ width: 1280, height: 800 })
  await open("How gx builds an epic")
  await expect(counter).toHaveText("1 / 11")
  await button("Next slide (right or l)").click()
  await button("Next slide (right or l)").click()
  await expect(counter).toHaveText("3 / 11")
  await send("Shorten this heading.", "Slide 3")

  await save((slides) => {
    slides[2].title = "Saved from the shell"
    slides[4].title = "Also saved from the shell"
  })
  await expect(slide(3).getByRole("heading", { level: 2 })).toHaveText("Saved from the shell")
  await expect(button("Slide 5 changed →")).toBeVisible()
  await expect(counter).toHaveText("3 / 11")

  await button("Hide chat").click()
  await expect(column).toHaveCount(0)
  await button("Chat").click()
  await expect(message).toBeVisible()

  // A button, as a text box keeps its keys on any page.
  await button("Hide chat").focus()
  for (const key of ["l", "ArrowRight", "h", "ArrowLeft"]) {
    await page.keyboard.press(key)
    // A key that paged shows only after a render, which an immediate check would be ahead of.
    await page.evaluate(
      () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))),
    )
    await expect(counter).toHaveText("3 / 11")
  }

  await page.setViewportSize({ width: 390, height: 844 })
  // A new visit, as the tab a person picks lasts as long as the page.
  await open("How gx builds an epic")
  await expect(button("Slides")).toHaveAttribute("aria-pressed", "true")
  await expect(button("Chat")).toHaveAttribute("aria-pressed", "false")
  await button("Next slide (right or l)").click()
  await button("Next slide (right or l)").click()
  await expect(counter).toHaveText("3 / 11")

  await button("Chat").click()
  await expect(message).toBeVisible()
  await expect(slide(3)).toHaveCount(0)
  const points = Array.from({ length: 9 }, (_, i) => `Point ${i + 1}: review the changes first`)
  const refetched = page.waitForResponse((res) => res.url().includes("/v1/presentations/show"))
  await save((slides) => {
    slides[2].columns.flat().find((c) => c.items)!.items = points
  })
  await refetched
  await button("Slides").click()
  const items = slide(3).locator("li")
  await expect(items).toHaveCount(points.length)
  await expect
    .poll(async () => {
      const [frame, last, footer] = await Promise.all(
        [slide(3), items.last(), slide(3).locator("footer")].map((l) => l.boundingBox()),
      )
      if (!frame || !last || !footer) return null
      return {
        aboveFooter: last.y + last.height <= footer.y,
        inSlide: footer.y + footer.height <= frame.y + frame.height,
      }
    })
    .toEqual({ aboveFooter: true, inSlide: true })

  // Its project is the built-in scratch one: the fixture configures no repo for the others with no chat.
  await open("Planning a balcony garden")
  const newChat = page.locator('[data-mock-part="new-chat"]')
  await button("Chat").click()
  await expect(newChat).toBeVisible()
  await message.fill("Add a closing slide.")
  await button("Send").click()
  await expect(newChat).toHaveCount(0)
  // The fake writes no launch prompt to the transcript, so the new chat shows no message to look for.
  await expect(column.getByRole("button", nav("Stop"))).toBeVisible()
  expect(await sessions(fixture)).toHaveLength(2)
  await expect(page).toHaveURL(/#\/presentations\/scratch(:|%3A)garden/)
}
