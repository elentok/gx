import { access } from "node:fs/promises"
import type { Page } from "@playwright/test"
import { chatOf, png } from "./agentsKit"
import { designDraftHolds, draftPage } from "./draftKit"
import {
  clickPastToasts,
  expect,
  nav,
  openEpics,
  section,
  sessionRows,
  test,
  toasts,
} from "./fixture"
import { sidebarKit } from "./sidebarKit"

const exists = (path: string) =>
  access(path).then(
    () => true,
    () => false,
  )

const newDesign = (page: Page) => page.getByRole("button", nav("New design")).click()

// Unique facts: the lease sweep spares an open empty draft (two contexts), Start moves the image files into
// the store and writes the map ticket, the launch prompt is the bare skill command, and Remove deletes the folder.
// The form itself (fields, Start reasons, banners, rename, menus) is held by the draft page vitest tests.
test("26. New Design form", async ({ page, start }) => {
  const fixture = await start("ready", { reloads: 2 })
  const d = draftPage(page)
  const { row, sidebar } = sidebarKit(page)
  const draftIds = async () =>
    (await fixture.cli("designs", "drafts", "list"))
      .split("\n")
      .filter((l) => l.includes("\t"))
      .map((l) => l.split("\t")[0]!.trim())
  const idOf = (p: Page) => p.url().split("/drafts/")[1]!
  // The draft page keeps the thumbnail strip (no badge): its first button opens the viewer.
  const badge = page.getByRole("button", { name: /Review images/ })

  await page.setViewportSize({ width: 1280, height: 800 })
  await newDesign(page)
  await expect(page).toHaveURL(/#\/drafts\/[^/]+$/)
  const first = idOf(page)
  // The Design draft's picker shows the harness tabs, on the project's harness.
  await page.getByRole("button", { name: /^Open model picker: / }).click()
  await expect(
    page.getByRole("dialog", nav("Choose model")).getByRole("tab", { name: "Claude" }),
  ).toHaveAttribute("aria-selected", "true")
  await page.getByRole("button", { name: /^Open model picker: / }).click()
  await expect(page.getByRole("dialog", nav("Choose model"))).toHaveCount(0)
  await expect.poll(draftIds).toEqual([first])
  expect(await fixture.cli("server", "epics")).not.toContain(first)

  // A second context opens the Epics page and presses New design: its sweep leaves this open, leased empty draft alone.
  const other = await page
    .context()
    .browser()!
    .newContext({ ignoreHTTPSErrors: true, storageState: await page.context().storageState() })
  try {
    const page2 = await other.newPage()
    const side2 = sidebarKit(page2)
    await page2.goto(`${page.url().split("#")[0]!}#/epics`)
    await newDesign(page2)
    await expect(page2).toHaveURL(/#\/drafts\/[^/]+$/)
    expect(idOf(page2)).not.toBe(first)
    await expect.poll(draftIds).toHaveLength(2)
    await expect(page).toHaveURL(new RegExp(`#/drafts/${first}$`))
    // Leaving an empty draft inside the app removes it, and the first context's sidebar follows.
    await openEpics(page2)
    await expect.poll(draftIds).toEqual([first])
    await expect(row("Untitled design")).toHaveCount(1)

    // Two images, a file, a prompt and a slug.
    await d.prompt.fill("Ready to type now")
    const notes = { name: "notes.log", mimeType: "text/plain", buffer: Buffer.from("a line\n") }
    await page.getByTestId("image-input").setInputFiles([png(0), png(1), notes])
    await expect(badge).toHaveAccessibleName(/^2 images\b/)
    await expect(page.getByText("notes.log")).toBeVisible()
    await d.slug.fill("pictured")
    await designDraftHolds(fixture, first, "Ready to type now")
    await expect.poll(() => fixture.cli("designs", "drafts", "list")).toContain("pictured")

    // Looking at an image starts no design.
    const starts: string[] = []
    page.on("request", (r) => r.url().includes("/v1/designs/open") && starts.push(r.url()))
    await badge.click()
    await page.getByRole("button", { name: "Close viewer" }).click()
    await expect(page.getByRole("button", { name: "Close viewer" })).toBeHidden()
    expect(starts).toEqual([])

    // A good Start moves the files into the store, writes the map and removes the draft.
    const before = (await fixture.launches()).length
    await d.start.click()
    await expect(page).toHaveURL(/#\/d\/demo:pictured$/)
    await expect(side2.sidebar.getByRole("link", { name: /^Design draft/ })).toHaveCount(0)
    const shown = await fixture.cli("tickets", "show", "demo:pictured")
    expect(shown).toContain("kind: map")
    expect(shown).toContain("design_step: chart")
    const lines = shown.slice(shown.indexOf("## Initial prompt")).trimEnd().split("\n")
    const after = lines.slice(lines.lastIndexOf("Images:") + 1)
    const listed = after.slice(0, after.includes("") ? after.indexOf("") : undefined)
    expect(lines.lastIndexOf("Images:")).toBeGreaterThan(0)
    expect(listed).toHaveLength(2)
    for (const path of listed) {
      // `gx tickets root` needs a git repo, which the fixture's cwd is not; the store is under the fixture's data dir.
      expect(path).toMatch(/^\/.*\/gx\/tickets\/demo\/pictured\/images\/[^/]+$/)
      await expect(access(path)).resolves.toBeUndefined()
    }
    const attached = lines[lines.lastIndexOf("Files:") + 1]!
    expect(lines.lastIndexOf("Files:")).toBeGreaterThan(0)
    expect(attached).toMatch(/^\/.*\/gx\/tickets\/demo\/pictured\/.*notes\.log$/)
    await expect(access(attached)).resolves.toBeUndefined()
    // The Map page shows the file as a chip, in place of the `Files:` block.
    await page.evaluate(() => (window.location.hash = "#/map/demo:pictured"))
    await expect(page.getByRole("button", { name: /^notes\.log/ })).toBeVisible()
    await expect(page.getByText("Files:")).toHaveCount(0)
    await expect.poll(() => exists(fixture.draftDir(first))).toBe(false)
    expect(await draftIds()).toEqual([])
    await expect.poll(async () => (await fixture.launches()).length).toBe(before + 1)
    expect((await fixture.launches()).at(-1)!).not.toContain("Images:")
    await expect
      .poll(async () => (await sessionRows(fixture, "pictured")).length)
      .toBeGreaterThan(0)
    const conv = (
      await chatOf(fixture, (await sessionRows(fixture, "pictured"))[0]!.split("\t")[0]!)
    ).conversation_id
    await expect.poll(() => fixture.input(conv)).toContain("/gx-design demo:pictured")
    expect(await fixture.input(conv)).not.toContain("Images:")

    // Remove on a draft with a prompt and an image asks first, then deletes the draft and its image folder.
    await openEpics(page)
    await newDesign(page)
    await d.prompt.fill("To be removed")
    await page.getByTestId("image-input").setInputFiles([png(3)])
    await expect(badge).toHaveAccessibleName(/^1 image\b/)
    const second = idOf(page)
    await expect.poll(() => exists(fixture.draftDir(second))).toBe(true)
    await designDraftHolds(fixture, second, "To be removed")
    // The started Design's "waiting for your answers" toast has a Dismiss button, not the close trigger.
    await toasts(page).getByRole("button", { name: "Dismiss" }).click()
    await clickPastToasts(page, d.more, d.remove)
    await d.remove.click()
    await page
      .getByRole("alertdialog", { name: /^Remove / })
      .getByRole("button", { name: /^Remove/ })
      .click()
    await expect(page).toHaveURL(/#\/epics$/)
    await expect.poll(draftIds).toEqual([])
    await expect.poll(() => exists(fixture.draftDir(second))).toBe(false)
    await expect(sidebar.getByRole("link", { name: /^Design draft/ })).toHaveCount(0)
  } finally {
    await other.close()
  }

  // The Design chat shows no image strip: the map's images live on the Map page.
  await page.evaluate(() => (window.location.hash = "#/d/demo:pictured"))
  const chatTab = page.getByRole("button", { name: "Chat", exact: true })
  await chatTab.click()
  await expect(chatTab).toHaveAttribute("aria-pressed", "true")
  // A strip would load the list by itself, so ask for the same list and wait for it first.
  await page.evaluate(async () => {
    await (await fetch("/v1/designs/images?epic=demo%3Apictured")).text()
  })
  await expect(page.getByLabel("Images", { exact: true })).toHaveCount(0)
})

test("27. Design a not-started Design", async ({ page, start }) => {
  const fixture = await start("united")
  const ready = await section(page, "Ready to design")
  await ready
    .locator("[data-kind]")
    .filter({ has: page.getByRole("link", nav("design-new")) })
    .getByRole("button", nav("Design"))
    .click()

  await expect(page).toHaveURL(/#\/d\/demo:design-new$/)
  await expect.poll(() => fixture.cli("agents", "list")).toContain("design-new")
})
