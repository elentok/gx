import { appendFileSync } from "node:fs"
import type { Locator, Page, Route } from "@playwright/test"
import type { SessionInfo } from "../src/generated/server"
import { expect, nav, type Fixture } from "./fixture"

export const composerMenuButton = (page: Page) => page.getByRole("button", nav("Composer menu"))

export const openComposerMenu = async (page: Page) => {
  await composerMenuButton(page).click()
  const menu = page.getByRole("menu")
  await expect(menu).toBeVisible()
  return menu
}

export const closeComposerMenu = (page: Page) =>
  expect(async () => {
    await page.keyboard.press("Escape")
    await expect(page.getByRole("menu")).toHaveCount(0, { timeout: 1_000 })
  }).toPass({ timeout: 10_000 })

type AutoSwitch = "Auto-advance" | "Auto-queue"

/** The composer menu's switches are checkbox items whose name is the label and then its description. */
const autoSwitch = (menu: Locator, name: AutoSwitch, checked?: boolean) =>
  menu.getByRole("menuitemcheckbox", { name: new RegExp(`^${name}`), checked })

/** Sets the switch to `state`; a switch already there is left alone, so a retry is safe. */
export const setAuto = async (page: Page, name: AutoSwitch, state: "on" | "off") => {
  const menu = await openComposerMenu(page)
  // A failure must not leave the menu open: the next press on the button would shut it.
  try {
    const item = autoSwitch(menu, name)
    await expect(item).toBeVisible()
    if ((await item.isChecked()) !== (state === "on")) await item.click()
  } finally {
    await closeComposerMenu(page)
  }
}

export const expectAuto = async (
  page: Page,
  name: AutoSwitch,
  state: "on" | "off",
  { timeout }: { timeout?: number } = {},
) => {
  const menu = await openComposerMenu(page)
  try {
    await expect(autoSwitch(menu, name, state === "on")).toBeVisible({ timeout })
  } finally {
    await closeComposerMenu(page)
  }
}

export const sessions = async (fixture: Fixture) =>
  JSON.parse(await fixture.cli("agents", "list", "--json")) as SessionInfo[]

/** The nth idle Claude session; a sent slash command keeps its session busy, so a later step takes another. */
export const claudeIdle = async (fixture: Fixture, n = 0) =>
  (await sessions(fixture)).filter(
    (s) => s.status.state === "idle" && s.harness !== "codex" && !s.design && !s.queue,
  )[n]

export const codexIdle = async (fixture: Fixture) =>
  (await sessions(fixture)).find(
    (s) => s.status.state === "idle" && s.harness === "codex" && !s.design && !s.queue,
  )!

export const row = (page: Page, s: SessionInfo) => page.locator(`a[href$="/agents/${s.id}"]`)

/** Appends an open Bash call to a Claude subagent's file: the newest call with no result is its current call. */
export const appendSubagentCall = (file: string, command: string) =>
  appendFileSync(
    file,
    `${JSON.stringify({
      type: "assistant",
      isSidechain: true,
      timestamp: new Date().toISOString(),
      message: {
        id: `msg_${command}`,
        role: "assistant",
        content: [{ type: "tool_use", id: `toolu_${command}`, name: "Bash", input: { command } }],
      },
    })}\n`,
  )

/** The shell sidebar every page shares; the Agents page has no list of its own. */
export const sidebar = (page: Page) =>
  page.getByRole("complementary", { name: "Sidebar", exact: true })

/** Opens the New chat form from the footer "+ New" menu ("New chat"), sliding the sidebar open first on a phone. */
export async function openNewAgent(page: Page, project?: string) {
  const show = page.getByRole("button", { name: "Show sidebar", exact: true })
  const add = sidebar(page).getByRole("button", { name: "+ New", exact: true })
  await add.or(show).first().waitFor()
  if (await show.isVisible()) await show.click()
  await add.click()
  await page.getByRole("menuitem", { name: "New chat", exact: true }).click()
  await expect(newForm(page)).toBeVisible()
  if (project) await pickProject(page, project)
}

/** The Project field is a searchable combobox: focusing opens its list, and the option click picks. */
export async function pickProject(page: Page, project: string) {
  await projectSelect(page).click()
  await newForm(page)
    .getByRole("listbox", { name: "Projects" })
    .getByRole("option", { name: project, exact: true })
    .click()
}

// A hash change keeps the page, since the fixture fails a test whose page reloaded.
export const go = (page: Page, hash: string) => page.evaluate((h) => (location.hash = h), hash)

/** A second visit is a fresh page on the same server and context, since a reload would fail the test. */
export async function freshVisit(page: Page, hash: string) {
  const other = await page.context().newPage()
  await other.goto(new URL(page.url()).origin + hash)
  return other
}

export const REPLY = "Sure, here is a short answer."

export const chatOf = async (fixture: Fixture, id: string) =>
  JSON.parse(await fixture.cli("agents", "chat", id, "--json")) as {
    messages: unknown[]
    conversation_id: string
  }

/**
 * The session that shows a question card of this source whose JSON contains `text`, polled until one does.
 * The page reads the chats side by side: a CLI call per session takes seconds each.
 */
export async function cardSession(page: Page, fixture: Fixture, source: string, text: string) {
  let found: SessionInfo | undefined
  await expect
    .poll(
      async () => {
        const all = await sessions(fixture)
        const chats = await page.evaluate(
          (ids) =>
            Promise.all(
              ids.map((id) =>
                fetch(`/v1/sessions/chat?session=${encodeURIComponent(id)}`).then((r) => r.json()),
              ),
            ),
          all.map((s) => s.id),
        )
        found = all.find((_, i) =>
          ((chats[i].questions ?? []) as unknown[]).some(
            (c) =>
              JSON.stringify(c).includes(`"source":"${source}"`) &&
              JSON.stringify(c).includes(text),
          ),
        )
        return !!found
      },
      { message: `a session with a ${source} card with ${text}` },
    )
    .toBe(true)
  return found!
}

/** Prompts a session and waits for the reply. A prompt is refused until the last turn ends, so it retries. */
export async function ask(fixture: Fixture, id: string, text: string) {
  const before = (await chatOf(fixture, id)).messages.length
  await expect
    .poll(() =>
      fixture.cli("agents", "prompt", id, text).then(
        () => true,
        () => false,
      ),
    )
    .toBe(true)
  await expect.poll(async () => (await chatOf(fixture, id)).messages.length).toBe(before + 2)
  // The fake ends its turn a moment after the reply, and the server follows later still.
  const conversation = (await chatOf(fixture, id)).conversation_id
  await expect.poll(() => fixture.turnEnded(conversation)).toBe(true)
  await expect
    .poll(async () => (await sessions(fixture)).find((s) => s.id === id)!.status.state)
    .toBe("idle")
}

/** Unlocks the composer of a gx-driven session: the card's button, then the confirm in its dialog. */
export async function turnOnComposer(page: Page) {
  await page.getByRole("button", { name: "Turn on composer" }).click()
  await page
    .getByRole("dialog", { name: /^Turn on composer for/ })
    .getByRole("button", { name: "Turn on composer" })
    .click()
}

/** The Working card. */
export const WORKING_CARD = "[data-mock-part='working-card']"

/** Open the card with its chevron (it starts as one line), the way a person reaches every row. */
export async function expandCard(scope: Page | Locator) {
  const chevron = scope.getByRole("button", { name: /^(Expand|Collapse) tasks$/ })
  await expect(chevron).toBeVisible()
  if ((await chevron.getAttribute("aria-expanded")) !== "true") await chevron.click()
  await expect(chevron).toHaveAccessibleName("Collapse tasks")
  await expect(chevron).toHaveAttribute("aria-expanded", "true")
}

/** The Questions and Chat switch a chat with an open card shows. */
export const viewSwitch = (page: Page) => page.getByRole("group", { name: "View" })
export const pickView = (page: Page, name: "Questions" | "Chat") =>
  viewSwitch(page)
    .getByRole("button", { name: new RegExp(`^${name}`) })
    .click()

export const composer = (page: Page) => page.getByRole("form", { name: "Composer" })
/** Where an accepted answer leaves the chat: no sheet, no switch, the composer showing. */
export async function endsInChat(page: Page) {
  await expect(page.getByRole("group", { name: "Questions" })).toHaveCount(0)
  await expect(viewSwitch(page)).toHaveCount(0)
  await expect(composer(page)).toBeVisible()
}
export const messageBox = (page: Page) => composer(page).getByRole("textbox", { name: "Message" })
export const sendButton = (page: Page) =>
  composer(page).getByRole("button", { name: "Send", exact: true })

export const PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
  "base64",
)
export const file = (name: string, mimeType: string, buffer: Buffer) => ({ name, mimeType, buffer })
export const png = (n: number) => file(`pic-${n}.png`, "image/png", PNG)

/** The live composer's one thumbnail with its count badge; read the count as its text. */
export const thumbs = (page: Page) => page.getByRole("button", { name: /Review images$/ })
export const addInput = (page: Page) => page.getByTestId("image-input")

type UploadMode = "pass" | "fail" | "hold"

/** Steers every image upload the page makes, session or New Design draft: let it through, refuse it, or hold it until `release`. */
export async function steerUploads(page: Page) {
  let mode: UploadMode = "pass"
  const held: Route[] = []
  await page.route(/\/images\?id=/, async (route) => {
    if (route.request().method() !== "POST" || mode === "pass") return route.fallback()
    if (mode === "fail")
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ refused: true }),
      })
    held.push(route)
  })
  return {
    set: (m: UploadMode) => {
      mode = m
    },
    /** Lets held uploads through, or refuses them when `as` is "fail". */
    release: async (as: "pass" | "fail" = "pass") => {
      for (const route of held.splice(0)) {
        if (as === "pass") await route.continue()
        else
          await route.fulfill({
            status: 200,
            contentType: "application/json",
            body: JSON.stringify({ refused: true }),
          })
      }
    },
  }
}

/** Opens the first idle plain session at desktop width with its composer showing. */
export async function idleSession(page: Page, fixture: Fixture) {
  const idle = (await sessions(fixture)).find(
    (s) => s.status.state === "idle" && !s.design && !s.queue,
  )!
  await page.setViewportSize({ width: 1280, height: 800 })
  await go(page, `#/agents/${idle.id}`)
  await expect(composer(page)).toBeVisible()
  return idle
}

/** The completion menu under the composer and its rows. */
export const commandMenu = (page: Page) => page.getByRole("listbox", { name: "Commands" })
export const commandRows = (page: Page) => commandMenu(page).getByRole("option")
/** Row names in menu order, without the argument hint. */
export const commandNames = async (page: Page) => {
  const rows = commandRows(page)
  await expect(rows.first()).toBeVisible()
  return rows.evaluateAll((els) =>
    els.map((r) => {
      const name = r.firstElementChild!.cloneNode(true) as HTMLElement
      name.querySelector("i")?.remove()
      return name.textContent!.trim()
    }),
  )
}

/** The session header's "..." button; the sidebar rows carry their own "More actions" buttons. */
export const moreActions = (page: Page) =>
  page.locator("header").getByRole("button", { name: "More actions", exact: true })

export const titleHeading = (page: Page) => page.getByRole("heading", { level: 1 })

export const newForm = (page: Page) => page.getByRole("dialog", { name: "New chat" })
export const projectSelect = (page: Page) =>
  newForm(page).getByRole("combobox", { name: "Project" })
export const worktreeBox = (page: Page) => newForm(page).getByRole("combobox", { name: "Worktree" })
export const promptBox = (page: Page) =>
  newForm(page).getByRole("textbox", { name: "First prompt" })
export const createButton = (page: Page) =>
  newForm(page).getByRole("button", { name: "Start chat" })

export const created = async (fixture: Fixture, before: SessionInfo[]) => {
  const known = new Set(before.map((s) => s.id))
  await expect
    .poll(async () => (await sessions(fixture)).filter((s) => !known.has(s.id)).length)
    .toBe(1)
  return (await sessions(fixture)).find((s) => !known.has(s.id))!
}
