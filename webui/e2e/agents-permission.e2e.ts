import { mkdtempSync, readFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import type { Page } from "@playwright/test"
import type { SessionInfo } from "../src/generated/server"
import { expect, nav, test, type Fixture } from "./fixture"
import {
  cardSession,
  chatOf,
  claudeIdle,
  endsInChat,
  go,
  moreActions,
  pickView,
  row,
  sessions,
  sidebar,
  viewSwitch,
} from "./agentsKit"

/** The Dismiss of a question sheet or card. A session notice (role status) has its own Dismiss, so it is left out. */
const sheetDismiss = (page: Page) =>
  page.locator('*:not([role="status"]) > button').filter({ hasText: /^Dismiss$/ })

const conversationOf = async (fixture: Fixture, id: string) =>
  (await chatOf(fixture, id)).conversation_id
const stateOf = async (fixture: Fixture, id: string) =>
  (await sessions(fixture)).find((s) => s.id === id)!.status.state
// An answer waits up to the prompt grace for the session to move on, and a loaded machine slows that.
test.describe.configure({ timeout: 180_000 })
const SLOW = { timeout: 45_000 }
const leavesBlocked = (fixture: Fixture, id: string) =>
  expect.poll(() => stateOf(fixture, id), SLOW).not.toBe("blocked")

/** What the fake read after `before`, the input log it had then. */
const readSince = async (fixture: Fixture, conv: string, before: string) =>
  (await fixture.input(conv)).slice(before.length)

const failure = (page: Page) => page.getByRole("region", { name: "Session failure" })
const noticeButton = (page: Page, name: string) =>
  failure(page).getByRole("button", { name, exact: true })
const submit = (page: Page) => page.getByRole("button", { name: "Submit", exact: true })

/**
 * Picks `option` on the open permission card and submits. The card sends the option's digit; the fake
 * leaves Blocked only on Enter, so the dialog is then finished from the fixture.
 */
async function answerCard(
  page: Page,
  fixture: Fixture,
  blocked: { s: SessionInfo; conv: string },
  before: string,
  option: string,
  digit: string,
) {
  await page
    .getByRole("group", { name: "Questions" })
    .getByRole("button", { name: option, exact: true })
    .click()
  await submit(page).click()
  await expect.poll(() => readSince(fixture, blocked.conv, before)).toBe(digit)
  await fixture.controlClaude(blocked.conv, { action: "finish" })
  await leavesBlocked(fixture, blocked.s.id)
}
const screenDialog = (page: Page) => page.getByRole("dialog", { name: "Screen" })

const switchButtons = (page: Page) => viewSwitch(page).getByRole("button")
async function opensOnQuestions(page: Page, total: number) {
  await expect(switchButtons(page)).toHaveText([`Questions (0 of ${total})`, "Chat"])
  await expect(switchButtons(page).first()).toHaveAttribute("aria-pressed", "true")
}

const BASH_DIALOG = (command: string) => [
  "────────────────────",
  "Bash command",
  `  ${command}`,
  "Do you want to proceed?",
  "❯ 1. Yes",
  "  2. No",
  "Esc to cancel",
]
const WRAPPED_DIALOG = (command: string) => [
  "────────────────────",
  "Bash command",
  `  ${command}`,
  "Do you want to proceed?",
  "❯ 1. Yes",
  "  2. Yes, and don't ask again for this command in",
  "     /some/long/project/path",
  "  3. No",
  "Esc to cancel",
]
/** A full screen with `dialog` at the bottom beside Claude's diff side panel, as agentfake.PanelDialog draws it. */
const besidePanel = (dialog: string[]) => {
  const beside = [`${" ".repeat(40)}✕`, "1 file changed", "", "hello.txt"]
  const rows = [...Array<string>(50 - dialog.length).fill(""), ...dialog]
  return rows.map((r, i) => `${r.padEnd(110)}│${beside[i] ?? ""}`)
}
const UNREADABLE = ["▒▒▒▒ nothing gx can read ▒▒▒▒"]
const QUESTION = ["Select a thing", "❯ 1. One", "  2. Two", "Esc to cancel"]

/** Claude's AskUserQuestion dialog as the screen shows it, as agentfake.AskDialogRows draws it. */
const askDialog = (question: string, ...options: string[]) => [
  "←  ☐ Q  ✔ Submit  →",
  "",
  question,
  ...options.flatMap((o, i) => [`${i === 0 ? "❯ " : "  "}${i + 1}. ${o}`, `     about ${o}`]),
  `  ${options.length + 1}. Type something.`,
  "────────────",
  `  ${options.length + 2}. Chat about this`,
  "",
  "Enter to select · Tab/Arrow keys to navigate · Esc to cancel",
]

/** The preview layout of the same dialog, as the fake's askscreen draws it. */
const previewAskDialog = (question: string) => [
  " ☐ Q",
  "",
  question,
  "",
  "❯ 1. x    ┌──────┐",
  "  2. y    │ box  │",
  "          └──────┘",
  "",
  "          Notes: press n to add notes",
  "",
  "────────────",
  "  Chat about this",
  "",
  "Enter to select · ↑/↓ to navigate · n to add notes · Esc to cancel",
]

const plainBlocked = (s: SessionInfo) => !s.design && !s.queue && s.failure?.kind === "blocked"

/** The seeded Blocked session whose permission prompt ends in `text`; "" is a prompt gx cannot read. */
async function blockedAt(fixture: Fixture, harness: string, text: string) {
  let found: SessionInfo | undefined
  await expect
    .poll(
      async () => {
        found = undefined
        for (const s of (await sessions(fixture)).filter(
          (x) =>
            plainBlocked(x) &&
            x.status.state === "blocked" &&
            x.failure?.why === "permission" &&
            (x.harness || "claude") === harness,
        )) {
          let out: string
          try {
            out = await fixture.cli("agents", "permission", s.id, "--json")
          } catch (e) {
            // A candidate may leave Blocked between the list and the read; try the next list.
            const err = e as { message?: string; stderr?: string }
            if (`${err.stderr ?? ""}${err.message ?? ""}`.includes("not-blocked")) continue
            throw e
          }
          if ((JSON.parse(out) as { text: string }).text.split("\n").at(-1) === text) {
            found = s
            return true
          }
        }
        return false
      },
      { ...SLOW, message: `no ${harness} session blocked at ${JSON.stringify(text)}` },
    )
    .toBe(true)
  return found!
}

/** Blocks the first idle Claude session at a dialog. */
async function blockIdle(fixture: Fixture, dialog: string[], waitingFor = "permission prompt") {
  const s = (await claudeIdle(fixture))!
  const conv = await conversationOf(fixture, s.id)
  await fixture.controlClaude(conv, { action: "block", waiting_for: waitingFor, dialog })
  await expect.poll(() => stateOf(fixture, s.id)).toBe("blocked")
  return { s, conv }
}

const open = async (page: Page, hash: string) => {
  await go(page, hash)
  await expect(failure(page)).toBeVisible()
}

/** Opens a prompt gx cannot read. The notice shows Show screen only before the read too, so wait for the read. */
async function openUnreadable(page: Page, hash: string) {
  const read = page.waitForResponse("**/v1/sessions/permission*")
  await open(page, hash)
  await (await read).finished()
  await expect(failure(page).getByRole("button")).toHaveText(["Show screen"])
}

const screenKey = (page: Page, name: string) =>
  screenDialog(page).getByRole("group", { name: "Keys" }).getByRole("button", { name, exact: true })

/** Releases the open hook card to the screen, which opens with its key bar, then closes it. */
async function answerOnScreen(page: Page, shows: string) {
  await page.getByRole("button", { name: "Answer on screen" }).click()
  await expect(screenDialog(page)).toContainText(shows)
  await expect(screenKey(page, "Esc")).toBeVisible()
}

const closeScreen = async (page: Page) => {
  await screenDialog(page).getByRole("button", { name: "Close", exact: true }).click()
  await expect(screenDialog(page)).toHaveCount(0)
}

/** Stops the page from learning anything new, so its notice outlives the Blocked state. */
const freeze = (page: Page) => page.route("**/v1/snapshot*", () => new Promise(() => {}))

async function closeDialogTwice(
  page: Page,
  fixture: Fixture,
  hash: string,
  s: SessionInfo,
  conv: string,
) {
  const before = await fixture.input(conv)
  await open(page, hash)
  await freeze(page)
  await noticeButton(page, "Close dialog").click()
  await expect.poll(() => stateOf(fixture, s.id)).toBe("idle")
  await expect
    .poll(async () => JSON.stringify(await readSince(fixture, conv, before)))
    .toBe('"\\u001b"')

  // The notice still shows, so the button is there; the guard refuses it.
  await noticeButton(page, "Close dialog").click()
  await expect(failure(page).getByRole("alert")).toBeVisible()
  expect(await readSince(fixture, conv, before)).toBe("\x1b")
  await page.unrouteAll({ behavior: "ignoreErrors" })
}

// Hosts: 157 (Close dialog, Agents page; also covers 157 design page and 158 design page) and 158 (readable Claude prompt;
// also covers 158 Allow once refused, Ignored Allow key, Codex hook and screen). Both run on agents-blocked.
test("157. Close dialog, Agents page and design page; 158. design permission notices", async ({
  page,
  start,
}) => {
  const fixture = await start("agents-blocked", { autoAdvanceDelay: "1h" })
  await page.setViewportSize({ width: 1280, height: 800 })
  const { s, conv } = await blockIdle(fixture, QUESTION, "input needed")
  await closeDialogTwice(page, fixture, `#/agents/${s.id}`, s, conv)

  // 157 design page.
  const design = (await sessions(fixture)).find((x) => x.ticket === "demo:design-auto")!
  const designConv = await conversationOf(fixture, design.id)
  await fixture.controlClaude(designConv, {
    action: "block",
    waiting_for: "input needed",
    dialog: QUESTION,
  })
  await expect.poll(() => stateOf(fixture, design.id)).toBe("blocked")
  await closeDialogTwice(page, fixture, "#/d/demo:design-auto", design, designConv)

  // 158 design page.
  const block = async (dialog: string[]) => {
    await fixture.controlClaude(designConv, {
      action: "block",
      waiting_for: "permission prompt",
      dialog,
    })
    await expect.poll(() => stateOf(fixture, design.id)).toBe("blocked")
  }
  await go(page, "#/epics")
  await block(BASH_DIALOG("rg design-allow"))
  let before = await fixture.input(designConv)
  await open(page, "#/d/demo:design-auto")
  await expect(failure(page)).toContainText("rg design-allow")
  await noticeButton(page, "Allow once").click()
  await leavesBlocked(fixture, design.id)
  await expect.poll(() => readSince(fixture, designConv, before)).toBe("\r")

  // A prompt gx cannot read: only the screen, where Esc leaves Blocked.
  await block(UNREADABLE)
  before = await fixture.input(designConv)
  // A fresh visit: the notice of the first prompt is still being replaced.
  await go(page, "#/epics")
  await openUnreadable(page, "#/d/demo:design-auto")
  await expect(failure(page)).not.toContainText("rg design-allow")
  await noticeButton(page, "Show screen").click()
  await screenKey(page, "Esc").click()
  await leavesBlocked(fixture, design.id)
  await expect.poll(() => readSince(fixture, designConv, before)).toBe("\x1b")
})

test("158. Allow once and Deny, readable Claude prompt; refused; Ignored Allow key; Codex screen", async ({
  page,
  start,
}) => {
  const fixture = await start("agents-blocked", { autoAdvanceDelay: "1h" })
  await page.setViewportSize({ width: 1280, height: 800 })

  // The Agents-page question sheet: hook dialog card, then the keystroke-fallback card.
  const sheet = page.getByRole("group", { name: "Questions" })
  const cardOf = (source: string, text: string) => cardSession(page, fixture, source, text)
  const hookCard = await cardOf("claude-dialog", "Which store?")
  await go(page, `#/agents/${hookCard.id}`)
  await expect(sheet).toBeVisible()
  await expect(sheet).toContainText("0 of 3 answered")
  await opensOnQuestions(page, 3)
  // Submit, Dismiss and the screen button sit beside the group, not in it.
  await expect(page.getByRole("button", { name: "Submit", exact: true })).toBeDisabled()
  await expect(page.getByRole("button", { name: "Huh?" })).toHaveCount(0)
  await expect(page.getByRole("button", { name: "Answer on screen" })).toBeVisible()
  await sheet.getByRole("button", { name: "Other", exact: true }).first().click()
  // The pick has already moved the sheet on, so the picked row's slide is aria-hidden.
  await sheet
    .getByRole("textbox", { name: /^Answer to question/, includeHidden: true })
    .first()
    .fill("Postgres")
  await expect(sheet).toContainText("1 of 3 answered")
  await expect(switchButtons(page)).toHaveText(["Questions (1 of 3)", "Chat"])
  // Picking an answer moves to the next question.
  await sheet.getByRole("button", { name: "Note on question 2" }).click()
  await sheet.getByPlaceholder("Note on this question").fill("small")
  await expect(switchButtons(page)).toHaveText(["Questions (1 of 3)", "Chat"])
  await pickView(page, "Chat")
  await expect(sheet).toHaveCount(0)
  await pickView(page, "Questions")
  await expect(switchButtons(page)).toHaveText(["Questions (1 of 3)", "Chat"])
  await expect(sheet.getByPlaceholder("Note on this question")).toHaveValue("small")
  await expect(
    sheet.getByRole("textbox", { name: /^Answer to question/, includeHidden: true }).first(),
  ).toHaveValue("Postgres")

  const fallback = await cardOf("claude-dialog", "Which color?")
  await go(page, `#/agents/${fallback.id}`)
  await expect(sheet).toContainText("Which color?")
  await opensOnQuestions(page, 1)
  await expect(sheet.getByRole("button", { name: /^Note on question/ })).toHaveCount(0)
  await expect(sheetDismiss(page)).toBeVisible()
  await expect(page.getByRole("button", { name: "Huh?" })).toHaveCount(0)
  await expect(page.getByRole("button", { name: "Answer on screen" })).toHaveCount(0)
  // The question sheet has its own Dismiss and screen buttons, so it covers
  // the blocked notice (sheetCoversBlock in AgentChat).
  await expect(failure(page)).toHaveCount(0)

  // Permission and plan cards: exact labels, nothing preselected, no Huh?.
  const wrapped = await cardOf("permission", "ask again for this command")
  await go(page, `#/agents/${wrapped.id}`)
  await expect(sheet).toContainText("ask again for this command")
  await opensOnQuestions(page, 1)
  await expect(sheet.getByRole("button", { pressed: true })).toHaveCount(0)
  await expect(page.getByRole("button", { name: "Huh?" })).toHaveCount(0)
  await expect(sheetDismiss(page)).toBeVisible()
  const plan = await cardOf("permission", "auto-accept edits")
  await go(page, `#/agents/${plan.id}`)
  // Story 24: the card shows the text of the plan file the dialog names.
  await expect(page.getByText("second step")).toBeVisible()
  await expect(sheet.getByRole("button", { name: /Yes, and auto-accept edits/ })).toBeVisible()
  await expect(sheet.getByRole("button", { name: /Yes, and manually approve edits/ })).toBeVisible()
  await opensOnQuestions(page, 1)
  await expect(page.getByRole("button", { name: "Submit", exact: true })).toBeDisabled()
  await sheet.getByRole("button", { name: /Tell Claude what to change/ }).click()
  await expect(page.getByRole("button", { name: "Submit", exact: true })).toBeDisabled()
  await sheet.getByRole("textbox", { name: /^Answer to question/ }).fill("fewer steps")
  await expect(page.getByRole("button", { name: "Submit", exact: true })).toBeEnabled()

  // Codex question card: Note, no Huh?; the Queue agent's ticket ask: Submit only; the printed round: Huh? and nothing else.
  const codexCard = await cardOf("codex-question", "Which store?")
  await go(page, `#/agents/${codexCard.id}`)
  await expect(sheet).toContainText("0 of 3 answered")
  await expect(sheet.getByRole("button", { name: "Note on question 1" })).toBeVisible()
  await opensOnQuestions(page, 3)
  await expect(page.getByRole("button", { name: "Huh?" })).toHaveCount(0)
  const ticketAsk = await cardOf("ticket-ask", "")
  await go(page, `#/agents/${ticketAsk.id}`)
  await opensOnQuestions(page, 1)
  await expect(page.getByRole("button", { name: "Submit", exact: true })).toBeDisabled()
  await expect(page.getByRole("button", { name: "Huh?" })).toHaveCount(0)
  await expect(sheetDismiss(page)).toHaveCount(0)
  await expect(page.getByRole("button", { name: "Answer on screen" })).toHaveCount(0)
  await sheet.getByRole("textbox", { name: /^Answer to question/ }).fill("the first one")
  await submit(page).click()
  await endsInChat(page)
  const round = await cardOf("round", "Which store?")
  await go(page, `#/agents/${round.id}`)
  await expect(sheet).toContainText("Which store?")
  await expect(sheet.getByRole("button", { name: "Huh?" }).first()).toBeVisible()
  await opensOnQuestions(page, 2)
  await expect(sheetDismiss(page)).toHaveCount(0)

  // On a phone the sheet fits the width.
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(sheet).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  )
  await page.setViewportSize({ width: 1280, height: 800 })

  // Story 8: Answer on screen makes the hook print nothing and exit 0, opens the screen, and the released dialog lists no fallback card. A question with Option previews draws another layout, so it is released too.
  const termSession = (await claudeIdle(fixture, 1))!
  const termConv = await conversationOf(fixture, termSession.id)
  for (const { id, question, preview, dialog } of [
    {
      id: "toolu_terminal",
      question: "Which term?",
      preview: undefined,
      dialog: askDialog("Which term?", "x", "y"),
    },
    {
      id: "toolu_preview",
      question: "Which shape of term?",
      preview: "box",
      dialog: previewAskDialog("Which shape of term?"),
    },
  ]) {
    const termOut = join(mkdtempSync(join(tmpdir(), "ask-term-")), "hook.json")
    await fixture.controlClaude(termConv, {
      action: "askquestion",
      ask: {
        tool_use_id: id,
        out_file: termOut,
        dialog,
        questions: [
          {
            header: "Term",
            question,
            multiSelect: false,
            options: [
              { label: "x", description: "x", preview },
              { label: "y", description: "y", preview },
            ],
          },
        ],
      },
    })
    await go(page, `#/agents/${termSession.id}`)
    await expect(sheet).toContainText(question)
    await answerOnScreen(page, question)
    await expect(sheet).toHaveCount(0)
    await expect.poll(() => readFileSync(`${termOut}.exit`, "utf8"), SLOW).toBe("0")
    expect(readFileSync(termOut, "utf8")).toBe("")
    await expect.poll(() => stateOf(fixture, termSession.id), SLOW).toBe("blocked")
    const termChat = await page.evaluate(
      (session) =>
        fetch(`/v1/sessions/chat?session=${encodeURIComponent(session)}`).then((r) => r.text()),
      termSession.id,
    )
    expect(termChat).not.toContain(id)
    expect(termChat).not.toContain(question)
    await expect(sheet).toHaveCount(0)
    await closeScreen(page)
    await fixture.controlClaude(termConv, { action: "finish" })
    // Without this wait the finish can repaint the screen over the next dialog.
    await expect.poll(() => stateOf(fixture, termSession.id), SLOW).not.toBe("blocked")
    await leavesBlocked(fixture, termSession.id)
  }

  // Dismiss on a hook card: a second ask on an idle session, so the first hook card can still move to the terminal below.
  const asked = (await claudeIdle(fixture))!
  const askedConv = await conversationOf(fixture, asked.id)
  const outFile = join(mkdtempSync(join(tmpdir(), "ask-out-")), "hook.json")
  // The page is open before the question starts, so the card shows and clears with no reload.
  await go(page, `#/agents/${asked.id}`)
  await expect(sheet).toHaveCount(0)
  await fixture.controlClaude(askedConv, {
    action: "askquestion",
    ask: {
      tool_use_id: "toolu_dismiss",
      out_file: outFile,
      questions: [
        {
          header: "Pick",
          question: "Which pick?",
          multiSelect: false,
          options: [
            { label: "A", description: "a" },
            { label: "B", description: "b" },
          ],
        },
      ],
    },
  })
  await expect(sheet).toContainText("Which pick?")
  await sheetDismiss(page).click()
  await expect(sheet).toHaveCount(0)
  await expect
    .poll(() => readFileSync(outFile, "utf8"), SLOW)
    .toContain("The user doesn't want to proceed with this question")
  expect(JSON.parse(readFileSync(outFile, "utf8")).hookSpecificOutput.permissionDecision).toBe(
    "deny",
  )

  // A new dialog id after a retype drops the draft: the same session blocks again on another dialog.
  await fixture.controlClaude(askedConv, {
    action: "block",
    waiting_for: "input needed",
    dialog: askDialog("Which size?", "small", "large"),
  })
  await expect(sheet).toContainText("Which size?", SLOW)
  await sheet.getByRole("button", { name: "Other", exact: true }).first().click()
  await sheet
    .getByRole("textbox", { name: /^Answer to question/ })
    .first()
    .fill("draft text")
  await fixture.controlClaude(askedConv, {
    action: "block",
    waiting_for: "input needed",
    dialog: askDialog("Which shape?", "round", "square"),
  })
  await expect(sheet).toContainText("Which shape?", SLOW)
  await sheet.getByRole("button", { name: "Other", exact: true }).first().click()
  await expect(sheet.getByRole("textbox", { name: /^Answer to question/ }).first()).toHaveValue("")
  await sheetDismiss(page).click()
  await leavesBlocked(fixture, asked.id)

  // Last, since each answer clears its card: Dismiss on the fallback card, and the hook card moving to the screen.
  await go(page, `#/agents/${fallback.id}`)
  await expect(sheet).toBeVisible()
  await sheetDismiss(page).click()
  await leavesBlocked(fixture, fallback.id)
  await endsInChat(page)
  await go(page, `#/agents/${hookCard.id}`)
  await expect(sheet).toBeVisible()
  await page.getByRole("button", { name: "Answer on screen" }).click()
  await expect(sheet).toHaveCount(0)
  await closeScreen(page)
  await endsInChat(page)

  // Answered at the terminal: the permission card clears with no click in the page.
  await go(page, `#/agents/${wrapped.id}`)
  await expect(sheet).toBeVisible()
  await fixture.controlClaude(await conversationOf(fixture, wrapped.id), { action: "finish" })
  await leavesBlocked(fixture, wrapped.id)
  await expect(sheet).toHaveCount(0)

  const allow = await blockIdle(fixture, BASH_DIALOG("rg allow-me"))
  let before = await fixture.input(allow.conv)
  await go(page, `#/agents/${allow.s.id}`)
  // A readable prompt is a card, and the card covers the blocked notice.
  await expect(sheet).toContainText("rg allow-me")
  await expect(failure(page)).toHaveCount(0)
  await answerCard(page, fixture, allow, before, "Yes", "1")
  await endsInChat(page)

  const deny = await blockIdle(fixture, BASH_DIALOG("rg deny-me"))
  before = await fixture.input(deny.conv)
  await go(page, `#/agents/${deny.s.id}`)
  await expect(sheet).toContainText("rg deny-me")
  await answerCard(page, fixture, deny, before, "No", "2")

  // Beside the diff side panel the card still lists each option whole, with no panel text.
  const panel = await blockIdle(fixture, besidePanel(WRAPPED_DIALOG("rg beside-panel")))
  before = await fixture.input(panel.conv)
  await go(page, `#/agents/${panel.s.id}`)
  await expect(sheet).toContainText("rg beside-panel")
  await expect(
    sheet.getByRole("button", {
      name: "Yes, and don't ask again for this command in /some/long/project/path",
      exact: true,
    }),
  ).toBeVisible()
  await expect(sheet).not.toContainText(/│|hello\.txt/)
  await answerCard(page, fixture, panel, before, "No", "3")

  // A rename of a Blocked chat is held: the name shows at once, /rename reaches the input only after the answer.
  const held = await blockIdle(fixture, BASH_DIALOG("rg hold-rename"))
  expect(held.s.ticket).toBeFalsy()
  before = await fixture.input(held.conv)
  await go(page, `#/agents/${held.s.id}`)
  await expect(sheet).toContainText("rg hold-rename")
  await moreActions(page).click()
  await page.getByRole("menu", nav("More actions")).getByRole("menuitem", nav("Rename")).click()
  const renameDialog = page.getByRole("dialog", nav("Rename chat"))
  await renameDialog.getByRole("textbox", nav("Title")).fill("held-name")
  await page.keyboard.press("Enter")
  await expect(renameDialog).toHaveCount(0)
  await expect(row(page, held.s)).toContainText("held-name")
  await expect.poll(() => fixture.cli("agents", "list")).toContain("held-name")
  await expect(sheet).toContainText("rg hold-rename")
  await expect(sidebar(page).getByText(/held for|pending|rename.*waiting/i)).toHaveCount(0)
  await expect(sheet.getByText(/held for|pending|rename.*waiting/i)).toHaveCount(0)
  await expect.poll(() => readSince(fixture, held.conv, before)).toBe("")
  await answerCard(page, fixture, held, before, "Yes", "1")
  await expect.poll(() => readSince(fixture, held.conv, before)).toContain("/rename held-name")
  const sent = await readSince(fixture, held.conv, before)
  expect(sent.startsWith("1")).toBe(true)
  expect(sent.split("held-name")).toHaveLength(2)

  // Unreadable screen: no card, so the notice stays with the screen only, and its key bar reaches the fake.
  const unreadable = await blockedAt(fixture, "claude", "")
  const unreadableConv = await conversationOf(fixture, unreadable.id)
  const unreadableBefore = await fixture.input(unreadableConv)
  await openUnreadable(page, `#/agents/${unreadable.id}`)
  // Any key leaves the session Blocked, and the notice (with the Screen dialog it owns) goes with it unless the page stops learning.
  await freeze(page)
  await noticeButton(page, "Show screen").click()
  await screenKey(page, "Down").click()
  await expect.poll(() => readSince(fixture, unreadableConv, unreadableBefore)).toBe("\x1b[B")
  await screenDialog(page).getByRole("button", { name: "Close", exact: true }).click()
  await page.unrouteAll({ behavior: "ignoreErrors" })

  // A first option that is not a plain Yes is a standing permission: the card lists it as its own option and sends nothing until picked.
  const standing = await blockedAt(fixture, "claude", "rg --files")
  const standingConv = await conversationOf(fixture, standing.id)
  const standingBefore = await fixture.input(standingConv)
  await go(page, `#/agents/${standing.id}`)
  await expect(sheet).toContainText("rg --files")
  await expect(
    sheet.getByRole("button", { name: "Yes, and don't ask again for rg commands" }),
  ).toBeVisible()
  await expect(failure(page)).toHaveCount(0)
  expect(await readSince(fixture, standingConv, standingBefore)).toBe("")

  // Codex, readable or not: no card, and the notice offers only Show screen. Esc from the command line declines.
  for (const text of ["Environment: local $ rg codex-screen", ""]) {
    const codex = await blockedAt(fixture, "codex", text)
    await open(page, `#/agents/${codex.id}`)
    await expect(failure(page)).toContainText("The session asks for permission.")
    await expect(failure(page).getByRole("button")).toHaveText(["Show screen"])
    await expect(sheet).toHaveCount(0)
    await fixture.cli("agents", "keys", codex.id, "--key", "Esc", "--only-blocked")
    await leavesBlocked(fixture, codex.id)
  }

  // Ignored Allow key shows the not-delivered text. Last: the server waits its whole prompt grace (8s in this scenario).
  const ignored = await blockedAt(fixture, "claude", "rg ignores-allow")
  const ignoredConv = await conversationOf(fixture, ignored.id)
  const ignoredBefore = await fixture.input(ignoredConv)
  await go(page, `#/agents/${ignored.id}`)
  await expect(sheet).toContainText("rg ignores-allow")
  await sheet.getByRole("button", { name: "Yes", exact: true }).click()
  await submit(page).click()
  await expect(page.getByRole("alert")).toHaveText(`session ${ignored.id} is still blocked`, {
    timeout: 30_000,
  })
  // The digit went out; the fake ignored it and no other option was picked.
  await expect.poll(() => readSince(fixture, ignoredConv, ignoredBefore)).toBe("1")
  expect(await stateOf(fixture, ignored.id)).toBe("blocked")
})
