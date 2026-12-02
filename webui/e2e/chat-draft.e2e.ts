import type { Page } from "@playwright/test"
import {
  addInput,
  chatOf,
  commandMenu,
  commandNames,
  commandRows,
  png,
  sessions,
  steerUploads,
} from "./agentsKit"
import { editedAt, history, startReason } from "./draftKit"
import {
  expectMenuAt,
  lineMenu,
  menuTop,
  savedBrief,
  savedDraft,
  scrollLineTo,
  scrollViLineTo,
  switchBrief,
  typeOnLine,
  viBrief,
  viewLines,
} from "./draftMenuKit"
import { expect, flag, holdRoute, nav, test, touch, type Fixture } from "./fixture"
import { goto, sidebarKit, stillMotion } from "./sidebarKit"

const removedNote = "This draft was removed."

const draftPage = (page: Page) => ({
  brief: page.getByRole("textbox", nav("Brief")),
  start: page.getByRole("button", nav("Start chat")),
  remove: page.getByRole("button", nav("Remove draft")),
  saveStatus: page.locator("[data-save-shown]"),
  error: page.getByRole("alert"),
})

const drafts = async (fx: Fixture) =>
  (JSON.parse(await fx.cli("server", "snapshot", "--json")).chat_drafts ?? []) as {
    id: string
    label: string
  }[]

const draftId = async (fx: Fixture, label: string) =>
  (await drafts(fx)).find((d) => d.label === label)!.id

/** The id of the chat the page went to: the last segment of `#/agents/<id>`. */
const chatIdOf = async (page: Page) => {
  await expect(page).toHaveURL(/#\/agents\/[^/]+$/)
  return page.url().split("/agents/")[1]!
}

// One journey over the `chat-draft` scenario: the draft page edits a brief, Start launches the chat
// on the draft's model and effort, and a failed Start keeps the draft and removes its unchanged worktree.
test("209. Chat draft page", async ({ page, start }) => {
  test.setTimeout(120_000)
  const fx = await start("chat-draft", { reloads: 1 })
  await stillMotion(page)
  const { sidebar, closeMenus } = sidebarKit(page)
  // A draft row is found by its link: the chat it becomes keeps the draft's name.
  const draftRow = (id: string) => sidebar.locator(`a[href$="/chat-drafts/${id}"]`)
  const d = draftPage(page)
  const before = (await sessions(fx)).length

  // The Claude draft: edit the brief, wait for the save, then Start.
  const claudeId = await draftId(fx, "claude-draft")
  await goto(page, `#/chat-drafts/${claudeId}`)
  await expect(d.brief).toHaveValue("Brief of the Claude draft")
  await expect(d.start).toBeVisible()
  await expect(d.remove).toBeVisible()
  // The ⋯ is the far-right control of the title row, right of the Title field, and lists Rename, Move to workspace, Remove.
  // The sidebar rows have their own ⋯ buttons; the page's comes last in the document.
  const more = page.getByRole("button", nav("More actions")).last()
  const titleBox = (await page.getByRole("textbox", nav("Title")).boundingBox())!
  const moreBox = (await more.boundingBox())!
  expect(moreBox.x).toBeGreaterThan(titleBox.x + titleBox.width - 1)
  await more.click()
  await expect(page.getByRole("menuitem")).toHaveText([/^Rename/, /^Move to workspace/, /^Remove/])
  await closeMenus()
  // Type a new last sentence and press Start at once: Start carries the latest text without waiting for a save.
  const lastSentence = "The last sentence, typed just before Start."
  await d.brief.fill(`Edited brief of the Claude draft. ${lastSentence}`)
  // A held snapshot keeps the new chat out of the list, so the page shows the loader and never "Session not found".
  const releaseSnapshot = await holdRoute(page, "**/v1/snapshot*")
  await d.start.click()
  const claudeChat = await chatIdOf(page)
  await expect(page.getByText("Starting chat…")).toBeVisible()
  await expect(page.getByText("Session not found")).toHaveCount(0)
  releaseSnapshot()
  await expect
    .poll(async () => (await sessions(fx)).find((s) => s.id === claudeChat)?.model)
    .toBe("opus")
  expect((await sessions(fx)).find((s) => s.id === claudeChat)!.effort).toBe("max")
  await expect.poll(async () => (await fx.launches()).length).toBeGreaterThan(0)
  const args = (await fx.launches()).at(-1)!
  expect(flag(args, "model")).toBe("opus")
  expect(flag(args, "effort")).toBe("max")
  const conversation = (await chatOf(fx, claudeChat)).conversation_id
  await expect.poll(() => fx.input(conversation)).toContain(lastSentence)
  await expect(draftRow(claudeId)).toHaveCount(0)
  await expect(page.getByText("Starting chat…")).toHaveCount(0)
  expect((await drafts(fx)).map((x) => x.id)).not.toContain(claudeId)

  // The old draft link lands on the new chat.
  await goto(page, "#/epics")
  await goto(page, `#/chat-drafts/${claudeId}`)
  await expect(page).toHaveURL(new RegExp(`#/agents/${claudeChat}$`))

  // A Start that fails after the new worktree exists keeps the draft and removes the unchanged worktree; Start again makes a new one.
  const worktreeId = await draftId(fx, "worktree-draft")
  await fx.forkHook("start-fail", true)
  await goto(page, `#/chat-drafts/${worktreeId}`)
  // The started Claude draft is the one entry so far: the newest History row on a new draft page.
  const popup = history(page, "Chat drafts")
  await popup.open()
  await expect(popup.rows).toHaveCount(1)
  await expect(popup.rows.first()).toContainText("Edited brief of the Claude draft")
  await popup.close()
  await d.start.click()
  await expect(d.error).toContainText("test hook")
  await expect(d.error).not.toContainText("was kept")
  await expect(page).toHaveURL(new RegExp(`#/chat-drafts/${worktreeId}$`))
  await expect(draftRow(worktreeId)).toBeVisible()
  await fx.forkHook("start-fail", false)
  await d.start.click()
  const worktreeChat = await chatIdOf(page)
  expect((await sessions(fx)).find((s) => s.id === worktreeChat)!.dir).toMatch(
    /\/\.worktrees\/worktree-draft-[^/]+$/,
  )
  await expect(draftRow(worktreeId)).toHaveCount(0)

  // Remove deletes the draft and starts no chat.
  const removeMe = (
    await fx.cliInput(
      "Brief of a draft to remove",
      "agents",
      "drafts",
      "create",
      "--project",
      "demo",
      "--name",
      "remove-me",
      "--brief",
      "-",
    )
  ).trim()
  const count = (await sessions(fx)).length
  await goto(page, `#/chat-drafts/${removeMe}`)
  await expect(d.brief).toHaveValue("Brief of a draft to remove")
  await d.remove.click()
  // The footer's Remove opens a popover with its own Remove; it is the one inside the dialog.
  await page
    .getByRole("alertdialog")
    .getByRole("button", { name: /^Remove/ })
    .click()
  await expect(page).toHaveURL(/#\/epics/)
  await expect(page.getByText(removedNote)).toBeVisible()
  await expect(draftRow(removeMe)).toHaveCount(0)
  expect((await drafts(fx)).map((x) => x.id)).not.toContain(removeMe)
  expect((await sessions(fx)).length).toBe(count)
  expect(count).toBe(before + 2)

  // An empty draft removes at once, with no popover.
  const emptyId = (
    await fx.cliInput(
      "x",
      "agents",
      "drafts",
      "create",
      "--project",
      "demo",
      "--name",
      "empty-me",
      "--brief",
      "-",
    )
  ).trim()
  await goto(page, `#/chat-drafts/${emptyId}`)
  const emptyWas = await editedAt(fx, emptyId)
  await d.brief.fill("")
  await expect.poll(() => editedAt(fx, emptyId)).not.toBe(emptyWas)
  await d.remove.click()
  await expect(page).toHaveURL(/#\/epics/)
  await expect(page.getByText(removedNote)).toBeVisible()
  await expect(page.getByRole("alertdialog")).toHaveCount(0)
  expect((await drafts(fx)).map((x) => x.id)).not.toContain(emptyId)

  // Leader then x is the same Remove: an empty draft goes at once, with no dialog.
  const chordId = (
    await fx.cliInput(
      "x",
      "agents",
      "drafts",
      "create",
      "--project",
      "demo",
      "--name",
      "chord-me",
      "--brief",
      "-",
    )
  ).trim()
  await goto(page, `#/chat-drafts/${chordId}`)
  const chordWas = await editedAt(fx, chordId)
  await d.brief.fill("")
  await expect.poll(() => editedAt(fx, chordId)).not.toBe(chordWas)
  await page.keyboard.press("ControlOrMeta+e")
  await expect(page.getByRole("menuitem", { name: /^x\s*Remove$/ })).toBeVisible()
  await page.keyboard.press("x")
  await expect(page).toHaveURL(/#\/epics/)
  await expect(page.getByText(removedNote)).toBeVisible()
  await expect(page.getByRole("dialog")).toHaveCount(0)
  expect((await drafts(fx)).map((x) => x.id)).not.toContain(chordId)

  // Codex: the same Start journey launches codex on the draft's model and effort.
  const codexId = await draftId(fx, "codex-draft")
  await goto(page, `#/chat-drafts/${codexId}`)
  await expect(page).toHaveURL(new RegExp(`#/chat-drafts/${codexId}$`))
  await expect(d.brief).toBeVisible()
  // The Remove above added one row with its brief, newest first; the failed Start added none.
  await popup.open()
  await expect(popup.rows).toHaveCount(3)
  await expect(popup.rows.first()).toContainText("Brief of a draft to remove")
  await popup.close()
  const codexWas = await editedAt(fx, codexId)
  await d.brief.fill("Edited brief of the Codex draft")
  await expect.poll(() => editedAt(fx, codexId)).not.toBe(codexWas)
  await d.start.click()
  const codexChat = await chatIdOf(page)
  // The chat holds a placeholder conversation id until gx learns Codex's real one.
  let codexArgs: string[] = []
  await expect
    .poll(async () => {
      const launches = await fx.codexLaunches((await chatOf(fx, codexChat)).conversation_id)
      codexArgs = launches[0] ?? []
      return launches.length
    })
    .toBe(1)
  expect(flag(codexArgs, "model")).toBe("gpt-5.5-codex")
  expect(codexArgs).toContain('model_reasoning_effort="high"')
  await expect(draftRow(codexId)).toHaveCount(0)

  const makeDraft = async (name: string, brief: string, ...flags: string[]) =>
    (
      await fx.cliInput(
        brief,
        "agents",
        "drafts",
        "create",
        "--project",
        "demo",
        "--name",
        name,
        "--brief",
        "-",
        ...flags,
      )
    ).trim()

  // A blocked Start has no hint text: its reason is a tooltip that opens on focus.
  const tipId = await makeDraft("tip-me", "Brief of the tip draft")
  await goto(page, `#/chat-drafts/${tipId}`)
  await expect(d.brief).toHaveValue("Brief of the tip draft")
  await expect(d.start).not.toHaveAttribute("aria-disabled", "true")
  const uploads = await steerUploads(page)
  uploads.set("hold")
  await addInput(page).setInputFiles([png(1)])
  await expect(d.start).toHaveAttribute("aria-disabled", "true")
  await expect(await startReason(page, d.start)).toHaveText("Uploading images...")
  await uploads.release("fail")
  const failed = page.locator('[data-state="failed"]')
  await expect(failed).toBeVisible()
  await expect(await startReason(page, d.start)).toHaveText("Remove or retry the failed images.")
  await failed.getByRole("button", nav("Remove image")).click()
  await expect(failed).toHaveCount(0)
  await expect(d.start).not.toHaveAttribute("aria-disabled", "true")

  // A refused edit (a worktree name outside the project) stops Start: the draft stays and the reason shows.
  const refusedId = await makeDraft("refuse-me", "Brief of the refused draft")
  const chats = (await sessions(fx)).length
  await goto(page, `#/chat-drafts/${refusedId}`)
  await expect(d.brief).toHaveValue("Brief of the refused draft")
  const folder = page.getByRole("combobox", nav("Folder"))
  await folder.fill("../out")
  await folder.press("Enter")
  await d.start.click()
  await expect(d.error).toBeVisible()
  await expect(page).toHaveURL(new RegExp(`#/chat-drafts/${refusedId}$`))
  await expect(draftRow(refusedId)).toBeVisible()
  expect((await drafts(fx)).map((x) => x.id)).toContain(refusedId)
  expect((await sessions(fx)).length).toBe(chats)

  // With save-fail armed, the failed-save floppy shows until the hook is removed, then the draft recovers.
  const failId = await makeDraft("fail-me", "Brief of the fail draft")
  await goto(page, `#/chat-drafts/${failId}`)
  await expect(d.brief).toHaveValue("Brief of the fail draft")
  const failWas = await editedAt(fx, failId)
  await fx.forkHook("save-fail", true)
  await d.brief.fill("Brief typed while saves fail")
  await expect(d.saveStatus).toHaveAttribute("data-save-shown", "unsaved")
  await expect(d.saveStatus).toHaveText("Not saved, retrying")
  expect(await editedAt(fx, failId)).toBe(failWas)
  await fx.forkHook("save-fail", false)
  await expect.poll(() => editedAt(fx, failId), { timeout: 15_000 }).not.toBe(failWas)
  await expect(d.saveStatus).not.toHaveAttribute("data-save-shown", "unsaved")

  // The command menu, on three drafts of its own.
  const claudeMenu = await makeDraft("menu-claude", "Claude menu", "--harness", "claude")
  const codexMenu = await makeDraft("menu-codex", "Codex menu", "--harness", "codex")
  const treeMenu = await makeDraft(
    "menu-worktree",
    "Worktree menu",
    "--harness",
    "claude",
    "--folder",
    "worktree",
  )
  const openDraft = async (id: string, brief: string) => {
    await goto(page, `#/chat-drafts/${id}`)
    await expect(d.brief).toHaveValue(brief)
  }
  const menu = commandMenu(page)
  // `$` on the fourth line, in the middle of the brief.
  const dollarLines = ["Codex menu", "second line", "third line", "Use ", "fifth line"]

  // Codex: `$` in a later line lists the skills, under the line; the CLI serves the same list.
  await openDraft(codexMenu, "Codex menu")
  await typeOnLine(d.brief, dollarLines, 3, "$")
  await expect.poll(() => commandNames(page)).toContain("$review-skill")
  await expectMenuAt(d.brief, 3, "below")
  const projects: { name: string; repo: string }[] = JSON.parse(
    await fx.cli("project", "list", "--json"),
  )
  const root = projects.find((p) => p.name === "demo")!.repo
  const listed: { degraded: boolean; entries: { name: string }[] } = JSON.parse(
    await fx.cli(
      "agents",
      "commands",
      "--project",
      "demo",
      "--dir",
      root,
      "--harness",
      "codex",
      "--kind",
      "$",
      "--json",
    ),
  )
  expect(listed.degraded).toBe(false)
  expect(listed.entries.map((e) => e.name)).toContain("review-skill")

  // The new-worktree draft: under the first line.
  await openDraft(treeMenu, "Worktree menu")
  await typeOnLine(d.brief, [""], 0, "/co")
  await expect(commandRows(page).first()).toBeVisible()
  await expectMenuAt(d.brief, 0, "below")

  // Near the bottom of the brief the menu goes above the line.
  await openDraft(codexMenu, `${dollarLines.slice(0, 3).join("\n")}\nUse $\nfifth line`)
  const low = [...Array.from({ length: 20 }, (_, i) => `line ${i + 1}`), "Use "]
  await typeOnLine(d.brief, low, 20, "$")
  await expectMenuAt(d.brief, 20, "above")

  // A short window: the list scrolls inside the menu and follows the selection.
  await page.setViewportSize({ width: 1280, height: 440 })
  await openDraft(claudeMenu, "Claude menu")
  await typeOnLine(d.brief, [""], 0, "/")
  await expect(commandRows(page).filter({ hasText: "/review-skill" }).first()).toBeVisible()
  await expectMenuAt(d.brief, 0, "below")
  await expect(menu).toBeVisible()
  expect(await menu.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true)
  const last = commandRows(page).last()
  for (let i = (await commandRows(page).count()) - 1; i > 0; i--) await d.brief.press("ArrowDown")
  await expect(last).toHaveAttribute("aria-selected", "true")
  await expect(last).toBeInViewport({ ratio: 1 })
  await expect
    .poll(async () => {
      const [row, box] = [(await last.boundingBox())!, (await lineMenu(d.brief).boundingBox())!]
      return row.y >= box.y && row.y + row.height <= box.y + box.height
    })
    .toBe(true)
  await page.setViewportSize({ width: 1280, height: 800 })

  // The menu follows the typed line while the brief scrolls, and changes side when the room does.
  const typedAt = 30
  const long = Array.from({ length: 60 }, (_, i) => `a longer line number ${i + 1}`)
  long[typedAt] = "Use "
  await openDraft(codexMenu, `${low.join("\n")}$`)
  await typeOnLine(d.brief, long, typedAt, "$")
  const typed = await d.brief.inputValue()
  await scrollLineTo(d.brief, typedAt, 1)
  await expectMenuAt(d.brief, typedAt, "below")
  const wasTop = await menuTop(d.brief)
  const lineHeight = await d.brief.evaluate((el) => parseFloat(getComputedStyle(el).lineHeight))
  await scrollLineTo(d.brief, typedAt, 4)
  await expectMenuAt(d.brief, typedAt, "below")
  await expect
    .poll(async () => Math.abs((await menuTop(d.brief)) - wasTop - 3 * lineHeight))
    .toBeLessThan(1.5)
  await scrollLineTo(d.brief, typedAt, (await viewLines(d.brief)) - 1)
  await expectMenuAt(d.brief, typedAt, "above")

  // Out of view the menu hides, and back in view it returns.
  await d.brief.evaluate((el) => (el.scrollTop = 0))
  await expect(lineMenu(d.brief)).toHaveCount(0)
  await scrollLineTo(d.brief, typedAt, 1)
  await expectMenuAt(d.brief, typedAt, "below")
  // A hidden menu takes no Enter: the textarea gets its new line and no command is filled.
  await d.brief.evaluate((el) => (el.scrollTop = 0))
  await expect(lineMenu(d.brief)).toHaveCount(0)
  const cursor = long.slice(0, typedAt + 1).join("\n").length + 1
  await d.brief.press("Enter")
  const entered = `${typed.slice(0, cursor)}\n${typed.slice(cursor)}`
  await expect(d.brief).toHaveValue(entered)

  // Phone. The wide page leaves the draft first, so its copy cannot conflict with the phone's.
  await expect.poll(() => savedBrief(page, codexMenu)).toBe(entered)
  await goto(page, "#/epics")
  await expect(d.brief).toHaveCount(0)
  const phone = await page
    .context()
    .browser()!
    .newContext({
      ...touch,
      viewport: { width: 390, height: 844 },
      storageState: await page.context().storageState(),
    })
  const small = await phone.newPage()
  const sd = draftPage(small)
  await small.goto(`${new URL(page.url()).origin}/#/chat-drafts/${codexMenu}`)
  await expect(sd.brief).toHaveValue(entered)
  await sd.brief.tap()
  await typeOnLine(sd.brief, dollarLines, 3, "$re")
  await expectMenuAt(sd.brief, 3, "below")
  await commandRows(small).filter({ hasText: "$review-skill" }).first().tap()
  const filled = [...dollarLines]
  filled[3] = "Use $review-skill "
  await expect(sd.brief).toHaveValue(filled.join("\n"))
  await expect(sd.brief).toBeFocused()

  // A phone with the keyboard open: about one row is the accepted limit.
  await small.setViewportSize({ width: 390, height: 440 })
  await typeOnLine(sd.brief, dollarLines, 3, "$")
  await expect(commandRows(small).first()).toBeVisible()
  const side = await lineMenu(sd.brief).getAttribute("data-placement")
  await expectMenuAt(sd.brief, 3, side as "above" | "below")
  const short = [...dollarLines]
  short[3] = "Use $"
  await expect.poll(() => savedBrief(small, codexMenu)).toBe(short.join("\n"))
  await phone.close()

  // Vi mode: switched both ways with the draft open, `/` opens the menu after each switch.
  const mode = page.getByTestId("vi-mode-text")
  const viLines = d.brief.locator(".cm-line")
  await goto(page, `#/chat-drafts/${claudeMenu}`)
  await viBrief(d.brief, "")
  await expect(mode).toHaveText("INSERT")
  await d.brief.pressSequentially("/")
  const first = (await commandNames(page))[0]!
  await expectMenuAt(d.brief, "/", "below")
  // Enter fills the command in the vi editor.
  await d.brief.press("Enter")
  await expect(viLines).toHaveText([first])
  await switchBrief(d.brief, false)
  await expect(d.brief).toHaveValue(`${first} `)
  await d.brief.fill("")
  await d.brief.pressSequentially("/")
  await expect(commandRows(page).first()).toBeVisible()

  // The first Escape only hides the menu, the second leaves INSERT; back on the command none opens.
  await viBrief(d.brief, "")
  await d.brief.pressSequentially("/co")
  await expect(commandRows(page).first()).toBeVisible()
  await d.brief.press("Escape")
  await expect(lineMenu(d.brief)).toHaveCount(0)
  await expect(mode).toHaveText("INSERT")
  await d.brief.press("Escape")
  await expect(mode).toHaveText("NORMAL")
  await d.brief.press("0")
  await d.brief.press("l")
  await expect(lineMenu(d.brief)).toHaveCount(0)
  // The delete shows the cursor stood inside the command.
  await d.brief.press("x")
  await expect(viLines).toHaveText(["/o"])
  await expect(mode).toHaveText("NORMAL")
  await expect(lineMenu(d.brief)).toHaveCount(0)

  // The vi editor: the menu moves with the scrolled line and changes side.
  await goto(page, `#/chat-drafts/${codexMenu}`)
  await viBrief(d.brief, long.join("\n"))
  await d.brief.press("Escape")
  await d.brief.pressSequentially(`${typedAt + 1}GA$`)
  const typedLine = "Use $"
  const high = await scrollViLineTo(d.brief, typedLine, 1)
  await expectMenuAt(d.brief, typedLine, "below")
  const highTop = await menuTop(d.brief)
  const lower = await scrollViLineTo(d.brief, typedLine, 4)
  const moved = high.scrollTop - lower.scrollTop
  expect(Math.abs(moved - 3 * high.height)).toBeLessThan(1.5)
  await expectMenuAt(d.brief, typedLine, "below")
  await expect
    .poll(async () => Math.abs((await menuTop(d.brief)) - highTop - moved))
    .toBeLessThan(1.5)
  await scrollViLineTo(d.brief, typedLine, -1)
  await expectMenuAt(d.brief, typedLine, "above")

  // A `$` word near the bottom of the vi editor: the menu opens above it.
  await viBrief(d.brief, low.join("\n"))
  await d.brief.pressSequentially("$")
  await expect(mode).toHaveText("INSERT")
  await expectMenuAt(d.brief, typedLine, "above")
  await switchBrief(d.brief, false)
  await expect(d.brief).toHaveValue(`${low.join("\n")}$`)

  // Folders: a worktree not yet made lists the project root's commands.
  const skill = (name: string) => commandRows(page).filter({ hasText: name })
  const slash = async () => {
    await d.brief.fill("")
    await d.brief.pressSequentially("/")
  }
  await goto(page, `#/chat-drafts/${treeMenu}`)
  await slash()
  await expect(skill("/html-skill")).toBeVisible()
  await expect(skill("/feature-only-skill")).toHaveCount(0)

  // A picked folder lists its own commands once saved, and the old ones come back with the source.
  const feature = `${root}/.worktrees/feature`
  const pickFolder = async (name: RegExp) => {
    await page.getByRole("combobox", nav("Folder")).click()
    await page.getByRole("listbox", nav("Folders")).getByRole("option", { name }).click()
  }
  await goto(page, `#/chat-drafts/${claudeMenu}`)
  await pickFolder(/^feature/)
  await expect
    .poll(async () => (await savedDraft(page, claudeMenu))?.dir)
    .toMatch(/\.worktrees\/feature$/)
  await slash()
  await expect(skill("/feature-only-skill")).toBeVisible()
  const listIn = async (dir: string): Promise<string[]> => {
    const out = await fx.cli("agents", "commands", "--project", "demo", "--dir", dir, "--json")
    return (JSON.parse(out) as { entries: { name: string }[] }).entries.map((e) => e.name)
  }
  expect(await listIn(feature)).toContain("feature-only-skill")
  expect(await listIn(root)).not.toContain("feature-only-skill")
  await pickFolder(/^Source folder/)
  await expect.poll(async () => (await savedDraft(page, claudeMenu))?.folder).toBe("source")
  await slash()
  await expect(skill("/html-skill")).toBeVisible()
  await expect(skill("/feature-only-skill")).toHaveCount(0)

  // The harness switch: `$` is plain text for Claude, and Codex lists it at once, before the save.
  const mixed = "/html-skill run $rev"
  await d.brief.fill("")
  await d.brief.pressSequentially(mixed)
  await expect.poll(() => savedBrief(page, claudeMenu)).toBe(mixed)
  await expect(lineMenu(d.brief)).toHaveCount(0)
  await page.getByRole("button", nav("Chat settings")).click()
  const releaseSave = await holdRoute(page, "**/v1/agents/drafts/save")
  await page.getByRole("combobox", nav("Harness")).selectOption("codex")
  await expect(skill("$review-skill").first()).toBeVisible()
  releaseSave()
  // The switch leaves the brief alone, over a reload too.
  await expect.poll(async () => (await savedDraft(page, claudeMenu))?.harness).toBe("codex")
  await page.reload()
  await expect(d.brief).toHaveValue(mixed)
  await slash()
  await expect.poll(() => commandNames(page)).toContain("/status")
  await expect(skill("/html-skill")).toHaveCount(0)
})
